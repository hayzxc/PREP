package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestMessageOrder_ConcurrentSendsNeverSkipAfterCursor(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	reader := e.user(t, contract.RoleStaff, &div)
	senders := make([]contract.Actor, 4)
	for i := range senders {
		senders[i] = e.user(t, contract.RoleStaff, &div)
	}
	channel := e.defaultChannel(t, div)
	const perSender = 15

	ctx := t.Context()
	errs := make(chan error, len(senders)*perSender)
	var wg sync.WaitGroup
	for _, s := range senders {
		wg.Go(func() {
			for i := range perSender {
				in := chat.SendMessageInput{ClientMsgID: uuid.New(), Body: "pesan " + strconv.Itoa(i)}
				if _, _, err := e.svc.SendMessage(ctx, s, channel, in); err != nil {
					errs <- err
				}
			}
		})
	}
	sendersDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(sendersDone)
	}()

	var seen []int64
	var cursor int64
	poll := func() error {
		for {
			page, err := e.svc.ListMessages(ctx, reader, channel, "", strconv.FormatInt(cursor, 10), "")
			if err != nil {
				return err
			}
			for _, m := range page.Items {
				seen = append(seen, m.ID)
				cursor = m.ID
			}
			if len(page.Items) < chat.MaxPageSize {
				return nil
			}
		}
	}
	for done := false; !done; {
		select {
		case <-sendersDone:
			done = true
		default:
		}
		if err := poll(); err != nil {
			t.Fatalf("poll: %v", err)
		}
	}
	close(errs)
	for err := range errs {
		t.Fatalf("send: %v", err)
	}

	rows, err := e.pool.Query(ctx, "select id from messages where conversation_id = $1 order by id", channel)
	if err != nil {
		t.Fatalf("query ids: %v", err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatalf("collect ids: %v", err)
	}
	if len(all) != len(senders)*perSender {
		t.Fatalf("stored %d messages, want %d", len(all), len(senders)*perSender)
	}
	if !slices.Equal(seen, all) {
		t.Fatalf("incremental after-polling saw %d ids, want all %d in order without gaps or duplicates", len(seen), len(all))
	}
}

func TestPostMessage_LocksConversationUntilCommit(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	channel := e.defaultChannel(t, div)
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
	firstID, created, err := e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: channel, SenderID: a.ID, ClientMsgID: uuid.New(), Body: "pertama"})
	if err != nil || !created {
		t.Fatalf("first post = %v, %v", created, err)
	}

	type result struct {
		id  int64
		err error
	}
	done := make(chan result, 1)
	go func() {
		var id int64
		err := pgx.BeginFunc(ctx, e.pool, func(tx2 pgx.Tx) error {
			var err error
			id, _, err = e.svc.PostMessage(ctx, tx2, contract.NewMessage{ConversationID: channel, SenderID: b.ID, ClientMsgID: uuid.New(), Body: "kedua"})
			return err
		})
		done <- result{id, err}
	}()

	select {
	case r := <-done:
		t.Fatalf("second post finished while the first transaction held the lock: %+v", r)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("second post: %v", r.err)
		}
		if r.id <= firstID {
			t.Fatalf("second id %d not after first %d", r.id, firstID)
		}
	case <-time.After(eventTimeout):
		t.Fatal("second post did not finish after commit")
	}
}

func TestMention_NotifiesOnlyOtherMembers(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	c := e.user(t, contract.RoleStaff, &div)
	outsider := e.user(t, contract.RoleStaff, &other)
	conv := e.dm(t, a, b)

	body := fmt.Sprintf("<@%s> <@%s> <@%s> <@%s> <@bukan-uuid> <@%s>", b.ID, b.ID, a.ID, outsider.ID, c.ID)
	m := e.send(t, a, conv.ID, body)
	e.send(t, a, conv.ID, "tanpa mention")

	calls := e.notifier.snapshot()
	if len(calls) != 1 {
		t.Fatalf("notify calls = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.kind != chat.NotificationMention || !slices.Equal(call.userIDs, []uuid.UUID{b.ID}) {
		t.Fatalf("notify = %s %v, want mention to %s", call.kind, call.userIDs, b.ID)
	}
	if !call.inTx {
		t.Fatal("mention must be stored with NotifyTx inside the message transaction")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where type = 'mention' and user_id = $1", b.ID); n != 1 {
		t.Fatalf("mention notifications for b = %d, want 1", n)
	}
	want := map[string]any{"conversation_id": conv.ID.String(), "message_id": float64(m.ID), "sender_id": a.ID.String()}
	for k, v := range want {
		if call.payload[k] != v {
			t.Fatalf("payload[%s] = %v, want %v", k, call.payload[k], v)
		}
	}
	if len(call.payload) != len(want) {
		t.Fatalf("payload = %v, want only %v", call.payload, want)
	}

	rec := e.do(t, a, http.MethodPost, "/conversations/"+conv.ID.String()+"/messages", map[string]any{"client_msg_id": m.ClientMsgID, "body": body})
	if rec.Code != http.StatusOK {
		t.Fatalf("resend status = %d", rec.Code)
	}
	if n := len(e.notifier.snapshot()); n != 1 {
		t.Fatalf("resend notified again: %d calls", n)
	}
}

func TestAnnounce_AfterCommitWithFilesExcludingRevoked(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	bConn := e.connect(t, b)
	ctx := t.Context()

	kept, revoked := uuid.New(), uuid.New()
	for _, f := range []struct {
		id      uuid.UUID
		name    string
		revoked bool
	}{{kept, "laporan.pdf", false}, {revoked, "lama.pdf", true}} {
		var revokedAt *time.Time
		if f.revoked {
			now := time.Now()
			revokedAt = &now
		}
		_, err := e.pool.Exec(ctx,
			"insert into files (id, owner_id, original_name, storage_key, size_bytes, mime_type, revoked_at) values ($1, $2, $3, $4, 12345, 'application/pdf', $5)",
			f.id, a.ID, f.name, "key-"+f.id.String(), revokedAt)
		if err != nil {
			t.Fatalf("insert file: %v", err)
		}
	}

	var conv uuid.UUID
	var id int64
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		if conv, err = e.svc.EnsureDM(ctx, tx, a.ID, b.ID); err != nil {
			return err
		}
		var created bool
		id, created, err = e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: conv, SenderID: a.ID, ClientMsgID: uuid.New()})
		if err != nil {
			return err
		}
		if !created {
			return errors.New("message not created")
		}
		for _, f := range []uuid.UUID{kept, revoked} {
			if _, err := tx.Exec(ctx, "insert into message_files (message_id, file_id) values ($1, $2)", id, f); err != nil {
				return err
			}
		}
		return nil
	})
	if err := e.svc.Announce(ctx, id); err != nil {
		t.Fatalf("announce: %v", err)
	}

	got := decodeData[chat.Message](t, bConn.next(t, messageNew(id)))
	wantFiles := []chat.FileRef{{ID: kept, OriginalName: "laporan.pdf", SizeBytes: 12345}}
	if got.Body != "" || !slices.Equal(got.Files, wantFiles) {
		t.Fatalf("announced message = %+v, want empty body and files %v", got, wantFiles)
	}
	page := e.messages(t, b, conv, "")
	if len(page.Items) != 1 || !slices.Equal(page.Items[0].Files, wantFiles) {
		t.Fatalf("history = %+v", page.Items)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from messages where id = $1 and body is null", id); n != 1 {
		t.Fatal("empty body should be stored as null")
	}
}

type presenceEvent struct {
	UserID uuid.UUID `json:"user_id"`
	Online bool      `json:"online"`
}

func isPresence(userID uuid.UUID, online bool) func(wsEvent) bool {
	return func(ev wsEvent) bool {
		if ev.Type != chat.EventPresence {
			return false
		}
		var p presenceEvent
		if err := json.Unmarshal(ev.Data, &p); err != nil {
			return false
		}
		return p.UserID == userID && p.Online == online
	}
}

func TestPresenceAndDisconnect(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)

	aConn := e.connect(t, a)
	b1 := e.connect(t, b)
	aConn.next(t, isPresence(b.ID, true))
	b1.next(t, isPresence(a.ID, true))

	b2 := e.connect(t, b)
	b2.next(t, isPresence(a.ID, true))

	e.hub.Disconnect(b.ID)
	for _, c := range []*wsClient{b1, b2} {
		if status := c.waitClosed(t); status != websocket.StatusPolicyViolation {
			t.Fatalf("close status = %d, want %d", status, websocket.StatusPolicyViolation)
		}
	}
	aConn.next(t, isPresence(b.ID, false))

	if _, err := e.pool.Exec(t.Context(), "update sessions set revoked_at = now() where user_id = $1", b.ID); err != nil {
		t.Fatalf("revoke sessions: %v", err)
	}
	conn, err := e.dial(t, e.cookies[b.ID], apitest.Origin)
	if err == nil {
		closeTestConn(t, conn)
		t.Fatal("websocket accepted a revoked session")
	}
}

func TestWebSocket_RejectsForeignOriginAndMissingSession(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)

	if conn, err := e.dial(t, e.cookies[a.ID], "https://evil.test"); err == nil {
		closeTestConn(t, conn)
		t.Fatal("websocket accepted a foreign origin")
	}
	if conn, err := e.dial(t, nil, apitest.Origin); err == nil {
		closeTestConn(t, conn)
		t.Fatal("websocket accepted a request without session")
	}
}

func TestToUsers_OnlyListedUsersReceiveOncePerConnection(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	aConn := e.connect(t, a)
	bConn := e.connect(t, b)

	ctx, cancel := context.WithTimeout(t.Context(), eventTimeout)
	defer cancel()
	e.hub.ToUsers(ctx, []uuid.UUID{a.ID, a.ID}, "task.assigned", map[string]string{"task_id": "untuk-a"})
	e.hub.ToUsers(ctx, []uuid.UUID{b.ID}, "task.assigned", map[string]string{"task_id": "untuk-b"})
	e.hub.ToUsers(ctx, []uuid.UUID{a.ID}, "task.updated", map[string]string{"task_id": "penanda"})

	count := 0
	for _, ev := range aConn.until(t, ofType("task.updated")) {
		if ev.Type == "task.assigned" {
			count++
			if string(ev.Data) != `{"task_id":"untuk-a"}` {
				t.Fatalf("a received %s", ev.Data)
			}
		}
	}
	if count != 1 {
		t.Fatalf("a received task.assigned %d times, want 1", count)
	}
	if got := bConn.next(t, ofType("task.assigned")); string(got.Data) != `{"task_id":"untuk-b"}` {
		t.Fatalf("b received %s", got.Data)
	}
}
