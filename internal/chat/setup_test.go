package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const eventTimeout = 5 * time.Second

type notifyCall struct {
	userIDs []uuid.UUID
	kind    string
	payload map[string]any
	inTx    bool
}

type fakeNotifier struct {
	mu    sync.Mutex
	calls []notifyCall
}

func (n *fakeNotifier) record(userIDs []uuid.UUID, kind string, payload any, inTx bool) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, notifyCall{userIDs: append([]uuid.UUID(nil), userIDs...), kind: kind, payload: decoded, inTx: inTx})
	return raw, nil
}

func (n *fakeNotifier) Notify(_ context.Context, userIDs []uuid.UUID, kind string, payload any) error {
	_, err := n.record(userIDs, kind, payload, false)
	return err
}

func (n *fakeNotifier) NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error {
	raw, err := n.record(userIDs, kind, payload, tx != nil)
	if err != nil {
		return err
	}
	for _, id := range userIDs {
		if _, err := tx.Exec(ctx, "insert into notifications (id, user_id, type, payload) values ($1, $2, $3, $4)", uuid.New(), id, kind, raw); err != nil {
			return err
		}
	}
	return nil
}

func (n *fakeNotifier) snapshot() []notifyCall {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]notifyCall(nil), n.calls...)
}

type env struct {
	pool     *pgxpool.Pool
	hub      *chat.Hub
	svc      *chat.Service
	auth     *auth.Service
	notifier *fakeNotifier
	router   http.Handler
	server   *httptest.Server
	cookies  map[uuid.UUID]*http.Cookie
}

func setup(t *testing.T, opts ...chat.HandlerOption) *env {
	t.Helper()
	return setupWith(t, nil, opts...)
}

func setupWith(t *testing.T, afterSession func(http.Handler) http.Handler, opts ...chat.HandlerOption) *env {
	t.Helper()
	pool := testdb.New(t)
	auditSvc := audit.NewService(pool)
	e := &env{pool: pool, hub: chat.NewHub(), notifier: &fakeNotifier{}, cookies: map[uuid.UUID]*http.Cookie{}}
	e.auth = auth.NewService(pool, auditSvc)
	e.svc = chat.NewService(pool, e.hub, e.notifier, auditSvc)

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(e.auth.ResolveSession))
	if afterSession != nil {
		r.Use(afterSession)
	}
	chat.NewHandler(e.svc, e.hub, apitest.Origin, opts...).Routes(r)
	e.router = r
	e.server = httptest.NewServer(r)
	t.Cleanup(e.server.Close)
	return e
}

func (e *env) inTx(t *testing.T, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), e.pool, fn); err != nil {
		t.Fatalf("transaction: %v", err)
	}
}

func (e *env) ensureChannel(t *testing.T, divisionID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		id, err = e.svc.EnsureChannel(t.Context(), tx, divisionID, name)
		return err
	})
	return id
}

func (e *env) syncMember(t *testing.T, userID uuid.UUID, divisionID *uuid.UUID) []uuid.UUID {
	t.Helper()
	var changed []uuid.UUID
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		changed, err = e.svc.SyncMember(t.Context(), tx, userID, divisionID)
		return err
	})
	return changed
}

func (e *env) division(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id := testdb.CreateDivision(t, e.pool, name)
	e.ensureChannel(t, id, name)
	return id
}

func (e *env) user(t *testing.T, role string, divisionID *uuid.UUID) contract.Actor {
	t.Helper()
	u := testdb.CreateUser(t, e.pool, role, divisionID)
	e.syncMember(t, u.ID, divisionID)
	e.cookies[u.ID] = testdb.SessionCookie(t, e.pool, u.ID)
	return u
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, e.cookies[actor.ID])
}

func (e *env) defaultChannel(t *testing.T, divisionID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := e.pool.QueryRow(t.Context(), "select id from conversations where division_id = $1 and is_default", divisionID).Scan(&id)
	if err != nil {
		t.Fatalf("default channel of %s: %v", divisionID, err)
	}
	return id
}

func (e *env) isMember(t *testing.T, conversationID, userID uuid.UUID) bool {
	t.Helper()
	return testdb.Count(t, e.pool, "select count(*) from conversation_members where conversation_id = $1 and user_id = $2", conversationID, userID) == 1
}

func (e *env) createChannel(t *testing.T, actor contract.Actor, convType, name string, members ...uuid.UUID) chat.Conversation {
	t.Helper()
	return e.createChannelWith(t, actor, map[string]any{"type": convType, "name": name, "member_ids": nonNil(members)})
}

func (e *env) createDivisionChannel(t *testing.T, actor contract.Actor, divisionID uuid.UUID, name string, members ...uuid.UUID) chat.Conversation {
	t.Helper()
	return e.createChannelWith(t, actor, map[string]any{"type": chat.TypeDivision, "division_id": divisionID, "name": name, "member_ids": nonNil(members)})
}

func (e *env) createChannelWith(t *testing.T, actor contract.Actor, body map[string]any) chat.Conversation {
	t.Helper()
	rec := e.do(t, actor, http.MethodPost, "/conversations", body)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[chat.Conversation](t, rec)
}

func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func (e *env) dm(t *testing.T, a, b contract.Actor) chat.Conversation {
	t.Helper()
	rec := e.do(t, a, http.MethodPost, "/conversations", map[string]any{"type": "dm", "user_id": b.ID})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("create dm: status = %d; body = %s", rec.Code, rec.Body.String())
	}
	return apitest.Decode[chat.Conversation](t, rec)
}

func (e *env) send(t *testing.T, actor contract.Actor, conversationID uuid.UUID, body string) chat.Message {
	t.Helper()
	rec := e.do(t, actor, http.MethodPost, "/conversations/"+conversationID.String()+"/messages",
		map[string]any{"client_msg_id": uuid.New(), "body": body})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[chat.Message](t, rec)
}

func (e *env) messages(t *testing.T, actor contract.Actor, conversationID uuid.UUID, query string) chat.MessagePage {
	t.Helper()
	path := "/conversations/" + conversationID.String() + "/messages"
	if query != "" {
		path += "?" + query
	}
	rec := e.do(t, actor, http.MethodGet, path, nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.Decode[chat.MessagePage](t, rec)
}

func (e *env) conversations(t *testing.T, actor contract.Actor) map[uuid.UUID]chat.Conversation {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/conversations", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	body := apitest.Decode[struct {
		Items []chat.Conversation `json:"items"`
	}](t, rec)
	out := make(map[uuid.UUID]chat.Conversation, len(body.Items))
	for _, c := range body.Items {
		out[c.ID] = c
	}
	return out
}

type wsEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func (ev wsEvent) conversationID(t *testing.T) uuid.UUID {
	t.Helper()
	var data struct {
		ConversationID uuid.UUID `json:"conversation_id"`
	}
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		t.Fatalf("decode %s data %s: %v", ev.Type, ev.Data, err)
	}
	return data.ConversationID
}

func decodeData[T any](t *testing.T, ev wsEvent) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(ev.Data, &out); err != nil {
		t.Fatalf("decode %s data %s: %v", ev.Type, ev.Data, err)
	}
	return out
}

type wsClient struct {
	conn        *websocket.Conn
	closeStatus websocket.StatusCode
	events      chan wsEvent
}

func (e *env) connect(t *testing.T, actor contract.Actor) *wsClient {
	t.Helper()
	return e.connectWith(t, e.cookies[actor.ID])
}

func (e *env) connectWith(t *testing.T, cookie *http.Cookie) *wsClient {
	t.Helper()
	conn, err := e.dial(t, cookie, apitest.Origin)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	c := &wsClient{conn: conn, events: make(chan wsEvent, 256)}
	ctx := t.Context()
	go func() {
		defer close(c.events)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				c.closeStatus = websocket.CloseStatus(err)
				return
			}
			var ev wsEvent
			if err := json.Unmarshal(data, &ev); err != nil {
				ev = wsEvent{Type: "invalid", Data: data}
			}
			select {
			case c.events <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	t.Cleanup(func() { c.close(t) })
	return c
}

func (e *env) dial(t *testing.T, cookie *http.Cookie, origin string) (*websocket.Conn, error) {
	t.Helper()
	header := http.Header{}
	header.Set("Origin", origin)
	if cookie != nil {
		header.Set("Cookie", cookie.Name+"="+cookie.Value)
	}
	url := "ws" + strings.TrimPrefix(e.server.URL, "http") + "/ws"
	conn, resp, err := websocket.Dial(t.Context(), url, &websocket.DialOptions{HTTPHeader: header})
	if resp != nil && resp.Body != nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Errorf("close dial response: %v", cerr)
		}
	}
	return conn, err
}

func (c *wsClient) close(t *testing.T) {
	t.Helper()
	if err := c.conn.CloseNow(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("close websocket: %v", err)
	}
}

func (c *wsClient) next(t *testing.T, match func(wsEvent) bool) wsEvent {
	t.Helper()
	timer := time.NewTimer(eventTimeout)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-c.events:
			if !ok {
				t.Fatal("websocket closed while waiting for event")
			}
			if match(ev) {
				return ev
			}
		case <-timer.C:
			t.Fatal("timed out waiting for websocket event")
		}
	}
}

func (c *wsClient) until(t *testing.T, match func(wsEvent) bool) []wsEvent {
	t.Helper()
	var seen []wsEvent
	timer := time.NewTimer(eventTimeout)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-c.events:
			if !ok {
				t.Fatal("websocket closed while waiting for event")
			}
			if match(ev) {
				return seen
			}
			seen = append(seen, ev)
		case <-timer.C:
			t.Fatal("timed out waiting for websocket event")
		}
	}
}

func (c *wsClient) waitClosed(t *testing.T) websocket.StatusCode {
	t.Helper()
	timer := time.NewTimer(eventTimeout)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-c.events:
			if !ok {
				return c.closeStatus
			}
		case <-timer.C:
			t.Fatal("websocket was not closed by the server")
			return -1
		}
	}
}

func (c *wsClient) sendTyping(t *testing.T, conversationID uuid.UUID) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": chat.EventTyping, "data": map[string]any{"conversation_id": conversationID}})
	if err != nil {
		t.Fatalf("encode typing: %v", err)
	}
	if err := c.conn.Write(t.Context(), websocket.MessageText, raw); err != nil {
		t.Fatalf("write typing: %v", err)
	}
}

func messageNew(id int64) func(wsEvent) bool {
	return func(ev wsEvent) bool {
		if ev.Type != chat.EventMessageNew {
			return false
		}
		var m struct {
			ID int64 `json:"id"`
		}
		return json.Unmarshal(ev.Data, &m) == nil && m.ID == id
	}
}

func ofType(eventType string) func(wsEvent) bool {
	return func(ev wsEvent) bool { return ev.Type == eventType }
}

func closeTestConn(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if err := conn.CloseNow(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Errorf("close websocket: %v", err)
	}
}

func (e *env) place(t *testing.T, userID uuid.UUID, role string, divisionID *uuid.UUID) []uuid.UUID {
	t.Helper()
	var changed []uuid.UUID
	e.inTx(t, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "update users set role = $2, division_id = $3 where id = $1", userID, role, divisionID); err != nil {
			return err
		}
		var err error
		changed, err = e.svc.SyncMember(t.Context(), tx, userID, divisionID)
		return err
	})
	return changed
}

func (c *wsClient) poll(match func(wsEvent) bool, wait time.Duration) (wsEvent, bool) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-c.events:
			if !ok {
				return wsEvent{}, false
			}
			if match(ev) {
				return ev, true
			}
		case <-timer.C:
			return wsEvent{}, false
		}
	}
}

func (c *wsClient) typingUntilDelivered(t *testing.T, conversationID uuid.UUID, receiver *wsClient) wsEvent {
	t.Helper()
	deadline := time.Now().Add(eventTimeout)
	for time.Now().Before(deadline) {
		c.sendTyping(t, conversationID)
		if ev, ok := receiver.poll(ofType(chat.EventTyping), 250*time.Millisecond); ok {
			return ev
		}
	}
	t.Fatal("typing event was never delivered")
	return wsEvent{}
}
