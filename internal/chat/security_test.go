package chat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestWebSocket_NonUpgradeAndCrossSiteRejectedWithoutPresence(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	aConn := e.connect(t, a)

	apitest.RequireError(t, e.do(t, b, http.MethodGet, "/ws", nil), http.StatusBadRequest, "validation_error")

	req := apitest.NewRequest(t, http.MethodGet, "/ws", nil, e.cookies[b.ID])
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	apitest.RequireError(t, apitest.Serve(t, e.router, req), http.StatusForbidden, "forbidden")

	e.hub.ToUsers(t.Context(), []uuid.UUID{a.ID}, "task.updated", map[string]string{"task_id": "penanda"})
	requireNoEvent(t, aConn.until(t, ofType("task.updated")), func(ev wsEvent) bool {
		return ev.Type == chat.EventPresence
	}, "presence from a rejected websocket request")
}

func requireFiles(t *testing.T, label string, raw []byte, want, hidden []uuid.UUID, withdrawn uuid.UUID) {
	t.Helper()
	var msg struct {
		Files []map[string]any `json:"files"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("%s: decode message: %v", label, err)
	}
	ids := make([]uuid.UUID, 0, len(msg.Files))
	for _, f := range msg.Files {
		text, ok := f["id"].(string)
		if !ok {
			t.Fatalf("%s: file without id: %v", label, f)
		}
		id, err := uuid.Parse(text)
		if err != nil {
			t.Fatalf("%s: file id: %v", label, err)
		}
		ids = append(ids, id)
		revokedAt, present := f["revoked_at"]
		if !present {
			t.Fatalf("%s: file %s has no revoked_at field", label, id)
		}
		if id != withdrawn {
			if revokedAt != nil {
				t.Fatalf("%s: file %s revoked_at = %v, want null", label, id, revokedAt)
			}
			continue
		}
		stamp, ok := revokedAt.(string)
		if !ok {
			t.Fatalf("%s: withdrawn file revoked_at = %v, want a timestamp", label, revokedAt)
		}
		if _, err := time.Parse(time.RFC3339, stamp); err != nil {
			t.Fatalf("%s: withdrawn file revoked_at: %v", label, err)
		}
	}
	if !sameSet(ids, want) {
		t.Fatalf("%s has files %v, want %v", label, ids, want)
	}
	for _, id := range hidden {
		if bytes.Contains(raw, []byte(id.String())) {
			t.Fatalf("%s leaked hidden file %s: %s", label, id, raw)
		}
	}
	requireRevokedFiles(t, label, raw, len(hidden))
}

func requireRevokedFiles(t *testing.T, label string, raw []byte, want int) {
	t.Helper()
	var msg struct {
		RevokedFiles *int `json:"revoked_files"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatalf("%s: decode message: %v", label, err)
	}
	if msg.RevokedFiles == nil {
		t.Fatalf("%s: revoked_files is missing: %s", label, raw)
	}
	if *msg.RevokedFiles != want {
		t.Fatalf("%s: revoked_files = %d, want %d", label, *msg.RevokedFiles, want)
	}
}

func TestMessage_RevokedFilesIsZeroWithoutFiles(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	bConn := e.connect(t, b)
	path := "/conversations/" + conv.ID.String() + "/messages"

	sent := e.do(t, a, http.MethodPost, path, map[string]any{"client_msg_id": uuid.New(), "body": "halo"})
	apitest.RequireStatus(t, sent, http.StatusCreated)
	requireRevokedFiles(t, "send response", sent.Body.Bytes(), 0)
	id := apitest.Decode[chat.Message](t, sent).ID
	requireRevokedFiles(t, "message.new", bConn.next(t, messageNew(id)).Data, 0)

	rec := e.do(t, b, http.MethodGet, path, nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	page := apitest.Decode[struct {
		Items []json.RawMessage `json:"items"`
	}](t, rec)
	if len(page.Items) != 1 {
		t.Fatalf("history has %d messages, want 1", len(page.Items))
	}
	requireRevokedFiles(t, "history", page.Items[0], 0)
}

func TestHistory_HidesFilesRevokedForReader(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	owner := e.user(t, contract.RoleStaff, &div)
	revoked := e.user(t, contract.RoleStaff, &div)
	kept := e.user(t, contract.RoleStaff, &div)
	channel := e.defaultChannel(t, div)
	ctx := t.Context()

	revokedConn := e.connect(t, revoked)
	keptConn := e.connect(t, kept)
	ownerConn := e.connect(t, owner)

	direct, shared, withdrawn := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{direct, shared, withdrawn} {
		_, err := e.pool.Exec(ctx,
			"insert into files (id, owner_id, original_name, storage_key, size_bytes, mime_type) values ($1, $2, $3, $4, 10, 'text/plain')",
			id, owner.ID, id.String()+".txt", "key-"+id.String())
		if err != nil {
			t.Fatalf("insert file: %v", err)
		}
	}
	if _, err := e.pool.Exec(ctx, "update files set revoked_at = now() where id = $1", withdrawn); err != nil {
		t.Fatalf("revoke file: %v", err)
	}
	for _, r := range []struct {
		user    uuid.UUID
		revoked bool
	}{{revoked.ID, true}, {kept.ID, false}} {
		var at *time.Time
		if r.revoked {
			now := time.Now()
			at = &now
		}
		if _, err := e.pool.Exec(ctx, "insert into file_recipients (file_id, user_id, revoked_at) values ($1, $2, $3)", direct, r.user, at); err != nil {
			t.Fatalf("insert recipient: %v", err)
		}
	}

	var id int64
	clientID := uuid.New()
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		id, _, err = e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: channel, SenderID: owner.ID, ClientMsgID: clientID, Body: "lampiran"})
		if err != nil {
			return err
		}
		for _, f := range []uuid.UUID{direct, shared, withdrawn} {
			if _, err := tx.Exec(ctx, "insert into message_files (message_id, file_id) values ($1, $2)", id, f); err != nil {
				return err
			}
		}
		return nil
	})
	if err := e.svc.Announce(ctx, id); err != nil {
		t.Fatalf("announce: %v", err)
	}

	cases := []struct {
		reader contract.Actor
		conn   *wsClient
		want   []uuid.UUID
		hidden []uuid.UUID
	}{
		{owner, ownerConn, []uuid.UUID{direct, shared, withdrawn}, nil},
		{revoked, revokedConn, []uuid.UUID{shared}, []uuid.UUID{direct, withdrawn}},
		{kept, keptConn, []uuid.UUID{direct, shared}, []uuid.UUID{withdrawn}},
	}
	path := "/conversations/" + channel.String() + "/messages"
	for _, tc := range cases {
		for _, query := range []string{"", "?after=0"} {
			rec := e.do(t, tc.reader, http.MethodGet, path+query, nil)
			apitest.RequireStatus(t, rec, http.StatusOK)
			page := apitest.Decode[struct {
				Items []json.RawMessage `json:"items"`
			}](t, rec)
			if len(page.Items) != 1 {
				t.Fatalf("history%s for %s has %d messages", query, tc.reader.ID, len(page.Items))
			}
			requireFiles(t, "history"+query+" for "+tc.reader.ID.String(), page.Items[0], tc.want, tc.hidden, withdrawn)
		}
		live := tc.conn.next(t, messageNew(id))
		requireFiles(t, "message.new for "+tc.reader.ID.String(), live.Data, tc.want, tc.hidden, withdrawn)
	}

	resent := e.do(t, owner, http.MethodPost, path, map[string]any{"client_msg_id": clientID, "body": "lampiran"})
	apitest.RequireStatus(t, resent, http.StatusOK)
	requireFiles(t, "resend response", resent.Body.Bytes(), cases[0].want, nil, withdrawn)
}

func TestWebSocket_ClosedWhenSessionEndsWithoutDisconnect(t *testing.T) {
	e := setup(t, chat.WithSessionCheckInterval(100*time.Millisecond))
	div := e.division(t, "Operasional")

	cases := []struct {
		name          string
		otherSurvives bool
		end           func(t *testing.T, user contract.Actor)
	}{
		{"revoked", true, func(t *testing.T, user contract.Actor) {
			if _, err := e.pool.Exec(t.Context(), "update sessions set revoked_at = now() where id = $1", e.sessionID(t, e.cookies[user.ID])); err != nil {
				t.Fatalf("revoke: %v", err)
			}
		}},
		{"deactivated", false, func(t *testing.T, user contract.Actor) {
			if _, err := e.pool.Exec(t.Context(), "update users set is_active = false where id = $1", user.ID); err != nil {
				t.Fatalf("deactivate: %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			user := e.user(t, contract.RoleStaff, &div)
			conn := e.connect(t, user)
			second := e.connectWith(t, testdb.SessionCookie(t, e.pool, user.ID))
			tc.end(t, user)
			if status := conn.waitClosed(t); status != websocket.StatusPolicyViolation {
				t.Fatalf("close status = %d, want %d", status, websocket.StatusPolicyViolation)
			}
			if !tc.otherSurvives {
				if status := second.waitClosed(t); status != websocket.StatusPolicyViolation {
					t.Fatalf("second close status = %d, want %d", status, websocket.StatusPolicyViolation)
				}
				return
			}
			e.hub.ToUsers(t.Context(), []uuid.UUID{user.ID}, "task.updated", map[string]string{"task_id": "x"})
			second.next(t, ofType("task.updated"))
		})
	}
}

func TestWebSocket_ClosedWhenSessionExpires(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	user := e.user(t, contract.RoleStaff, &div)
	_, err := e.pool.Exec(t.Context(), "update sessions set expires_at = now() + interval '1500 milliseconds' where id = $1", e.sessionID(t, e.cookies[user.ID]))
	if err != nil {
		t.Fatalf("shorten session: %v", err)
	}
	conn := e.connect(t, user)
	if status := conn.waitClosed(t); status != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %d, want %d", status, websocket.StatusPolicyViolation)
	}
}

func TestWebSocket_RevokedBetweenLookupAndRegisterIsRejected(t *testing.T) {
	var e *env
	var target atomic.Pointer[uuid.UUID]
	revokeAfterLookup := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if actor, ok := platform.ActorFrom(r.Context()); ok && r.URL.Path == "/ws" && target.Load() != nil && *target.Load() == actor.ID {
				if _, err := e.pool.Exec(r.Context(), "update sessions set revoked_at = now() where id = $1", actor.SessionID); err != nil {
					t.Errorf("revoke session: %v", err)
				}
				e.hub.DisconnectSession(actor.SessionID)
			}
			next.ServeHTTP(w, r)
		})
	}
	e = setupWith(t, revokeAfterLookup)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	aConn := e.connect(t, a)
	target.Store(&b.ID)

	conn, err := e.dial(t, e.cookies[b.ID], apitest.Origin)
	if err == nil {
		closeTestConn(t, conn)
		t.Fatal("websocket accepted a session revoked before registration")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from sessions where user_id = $1 and revoked_at is not null", b.ID); n != 1 {
		t.Fatalf("revoked sessions = %d, want 1", n)
	}
	e.hub.ToUsers(t.Context(), []uuid.UUID{a.ID}, "task.updated", map[string]string{"task_id": "penanda"})
	seen := aConn.until(t, ofType("task.updated"))
	if slices.ContainsFunc(seen, isPresence(b.ID, true)) && !slices.ContainsFunc(seen, isPresence(b.ID, false)) {
		aConn.next(t, isPresence(b.ID, false))
	}
}

func TestCreateChannel_WaitsForMemberRowLock(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	ctx := t.Context()

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.WithoutCancel(ctx)); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	})
	if _, err := tx.Exec(ctx, "select 1 from users where id = $1 for update", staff.ID); err != nil {
		t.Fatalf("lock user: %v", err)
	}
	if _, err := tx.Exec(ctx, "update users set division_id = $2 where id = $1", staff.ID, other); err != nil {
		t.Fatalf("move user: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		name := "Proyek"
		_, _, err := e.svc.CreateConversation(ctx, head, chat.CreateConversationInput{Type: chat.TypeDivision, Name: &name, MemberIDs: []uuid.UUID{staff.ID}})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("channel creation did not wait for the member row lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	select {
	case err := <-done:
		var apiErr *platform.Error
		if !errors.As(err, &apiErr) || apiErr.Code != "validation_error" {
			t.Fatalf("create after move = %v, want validation_error", err)
		}
	case <-time.After(eventTimeout):
		t.Fatal("channel creation did not finish after commit")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where name = 'Proyek'"); n != 0 {
		t.Fatalf("channel created with a member from another division")
	}
}
