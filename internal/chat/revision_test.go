package chat_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func (e *env) sessionID(t *testing.T, cookie *http.Cookie) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), "select id from sessions where token_hash = $1", platform.HashSessionToken(cookie.Value)).Scan(&id); err != nil {
		t.Fatalf("session id: %v", err)
	}
	return id
}

func conversationUpdated(conversationID uuid.UUID) func(wsEvent) bool {
	return func(ev wsEvent) bool {
		if ev.Type != chat.EventConversationUpdated {
			return false
		}
		var data struct {
			ConversationID uuid.UUID `json:"conversation_id"`
		}
		if err := json.Unmarshal(ev.Data, &data); err != nil {
			return false
		}
		return data.ConversationID == conversationID
	}
}

func requireNoEvent(t *testing.T, seen []wsEvent, match func(wsEvent) bool, what string) {
	t.Helper()
	for _, ev := range seen {
		if match(ev) {
			t.Fatalf("unexpected %s: %s %s", what, ev.Type, ev.Data)
		}
	}
}

func TestDisconnectSession_ClosesOnlyThatSession(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)

	laptopCookie := e.cookies[b.ID]
	phoneCookie := testdb.SessionCookie(t, e.pool, b.ID)
	laptopSession, phoneSession := e.sessionID(t, laptopCookie), e.sessionID(t, phoneCookie)

	aConn := e.connect(t, a)
	laptop := e.connectWith(t, laptopCookie)
	phone := e.connectWith(t, phoneCookie)
	aConn.next(t, isPresence(b.ID, true))

	e.hub.DisconnectSession(uuid.New())
	e.hub.DisconnectSession(laptopSession)
	if status := laptop.waitClosed(t); status != websocket.StatusPolicyViolation {
		t.Fatalf("laptop close status = %d, want %d", status, websocket.StatusPolicyViolation)
	}

	m := e.send(t, a, conv.ID, "masih tersambung?")
	phone.next(t, messageNew(m.ID))
	requireNoEvent(t, aConn.until(t, messageNew(m.ID)), isPresence(b.ID, false), "offline presence while another session is connected")

	e.hub.DisconnectSession(phoneSession)
	if status := phone.waitClosed(t); status != websocket.StatusPolicyViolation {
		t.Fatalf("phone close status = %d, want %d", status, websocket.StatusPolicyViolation)
	}
	aConn.next(t, isPresence(b.ID, false))
}

func TestMention_RolledBackWithTransaction(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	ctx := t.Context()
	body := fmt.Sprintf("tolong cek <@%s>", b.ID)
	mentions := func() int {
		return testdb.Count(t, e.pool, "select count(*) from notifications where type = 'mention' and user_id = $1", b.ID)
	}

	errAbort := errors.New("abort")
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		_, created, err := e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: uuid.New(), Body: body})
		if err != nil {
			return err
		}
		if !created {
			return errors.New("message not created")
		}
		return errAbort
	})
	if !errors.Is(err, errAbort) {
		t.Fatalf("transaction error = %v, want abort", err)
	}
	if n := mentions(); n != 0 {
		t.Fatalf("mention notifications after rollback = %d, want 0", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from messages where conversation_id = $1", conv.ID); n != 0 {
		t.Fatalf("messages after rollback = %d, want 0", n)
	}

	clientID := uuid.New()
	var id int64
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		id, _, err = e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: clientID, Body: body})
		return err
	})
	if n := mentions(); n != 1 {
		t.Fatalf("mention notifications after commit = %d, want 1", n)
	}
	calls := len(e.notifier.snapshot())
	if err := e.svc.Announce(ctx, id); err != nil {
		t.Fatalf("announce: %v", err)
	}
	e.inTx(t, func(tx pgx.Tx) error {
		_, created, err := e.svc.PostMessage(ctx, tx, contract.NewMessage{ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: clientID, Body: body})
		if err == nil && created {
			return errors.New("resend created a new message")
		}
		return err
	})
	if got := len(e.notifier.snapshot()); got != calls {
		t.Fatalf("Announce or resend notified again: %d calls, want %d", got, calls)
	}
	if n := mentions(); n != 1 {
		t.Fatalf("mention notifications = %d, want 1", n)
	}
}

func TestListConversations_ScopeAllAdminOnly(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	staff2 := e.user(t, contract.RoleStaff, &div)
	otherHead := e.user(t, contract.RoleHead, &other)

	extra := e.createChannel(t, head, chat.TypeDivision, "Proyek", staff.ID)
	cross := e.createChannel(t, otherHead, chat.TypeCross, "Lintas", head.ID)
	dm := e.dm(t, head, staff)
	e.send(t, head, extra.ID, "isi rahasia")

	rec := e.do(t, admin, http.MethodGet, "/conversations?scope=all", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	items := apitest.Decode[struct {
		Items []chat.Conversation `json:"items"`
	}](t, rec).Items
	byID := map[uuid.UUID]chat.Conversation{}
	for _, c := range items {
		if c.Type == chat.TypeDM {
			t.Fatalf("scope=all returned a DM: %+v", c)
		}
		if c.UnreadCount != 0 || c.LastMessageID != nil || c.LastReadMessageID != nil {
			t.Fatalf("scope=all leaked message metadata: %+v", c)
		}
		byID[c.ID] = c
	}
	wantIDs := []uuid.UUID{e.defaultChannel(t, div), e.defaultChannel(t, other), extra.ID, cross.ID}
	if len(byID) != len(wantIDs) {
		t.Fatalf("scope=all returned %d channels, want %d", len(byID), len(wantIDs))
	}
	for _, id := range wantIDs {
		if _, ok := byID[id]; !ok {
			t.Fatalf("scope=all is missing channel %s", id)
		}
	}
	if _, ok := byID[dm.ID]; ok {
		t.Fatal("scope=all returned the DM")
	}
	gotExtra := byID[extra.ID]
	if gotExtra.IsDefault || gotExtra.DivisionID == nil || *gotExtra.DivisionID != div || gotExtra.Name == nil || *gotExtra.Name != "Proyek" {
		t.Fatalf("extra channel metadata = %+v", gotExtra)
	}
	if members := gotExtra.MemberIDs; len(members) != 2 || !slices.Contains(members, head.ID) || !slices.Contains(members, staff.ID) {
		t.Fatalf("extra members = %v", members)
	}
	if !byID[e.defaultChannel(t, div)].IsDefault {
		t.Fatal("default channel not marked is_default")
	}

	for _, actor := range []contract.Actor{head, staff} {
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/conversations?scope=all", nil), http.StatusForbidden, "forbidden")
	}
	apitest.RequireError(t, e.do(t, admin, http.MethodGet, "/conversations?scope=semua", nil), http.StatusBadRequest, "validation_error")
	if _, ok := e.conversations(t, admin)[extra.ID]; ok {
		t.Fatal("admin's own list must contain only conversations it belongs to")
	}

	member := func(c uuid.UUID, u contract.Actor) string {
		return "/conversations/" + c.String() + "/members/" + u.ID.String()
	}
	apitest.RequireStatus(t, e.do(t, admin, http.MethodPut, member(extra.ID, staff2), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, admin, http.MethodDelete, member(extra.ID, staff), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, admin, http.MethodPut, member(cross.ID, staff2), nil), http.StatusNoContent)
	if !e.isMember(t, extra.ID, staff2.ID) || e.isMember(t, extra.ID, staff.ID) || !e.isMember(t, cross.ID, staff2.ID) || e.isMember(t, extra.ID, admin.ID) {
		t.Fatal("admin member management did not apply as expected")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where actor_id = $1 and action like 'conversation.member%'", admin.ID); n != 3 {
		t.Fatalf("admin member audit entries = %d, want 3", n)
	}

	for _, path := range []string{"/conversations/" + extra.ID.String() + "/messages", "/conversations/" + cross.ID.String() + "/messages"} {
		apitest.RequireError(t, e.do(t, admin, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
	}
	apitest.RequireError(t, e.do(t, admin, http.MethodPut, member(e.defaultChannel(t, div), admin), nil), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, admin, http.MethodPut, member(dm.ID, admin), nil), http.StatusNotFound, "not_found")
}

func TestConversationUpdated_OnCreateAndMembershipChange(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	staff2 := e.user(t, contract.RoleStaff, &div)
	outsider := e.user(t, contract.RoleStaff, &other)
	outsiderPeer := e.user(t, contract.RoleStaff, &other)
	general := e.defaultChannel(t, div)

	headConn := e.connect(t, head)
	staffConn := e.connect(t, staff)
	staff2Conn := e.connect(t, staff2)
	outConn := e.connect(t, outsider)

	channel := e.createChannel(t, head, chat.TypeDivision, "Proyek", staff.ID)
	headConn.next(t, conversationUpdated(channel.ID))
	staffConn.next(t, conversationUpdated(channel.ID))
	sentinel := e.send(t, head, general, "penanda 1")
	requireNoEvent(t, staff2Conn.until(t, messageNew(sentinel.ID)), conversationUpdated(channel.ID), "event for a channel staff2 is not in")

	apitest.RequireStatus(t, e.do(t, head, http.MethodPut, "/conversations/"+channel.ID.String()+"/members/"+staff2.ID.String(), nil), http.StatusNoContent)
	for _, c := range []*wsClient{headConn, staffConn, staff2Conn} {
		c.next(t, conversationUpdated(channel.ID))
	}

	apitest.RequireStatus(t, e.do(t, head, http.MethodPut, "/conversations/"+channel.ID.String()+"/members/"+staff2.ID.String(), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, head, http.MethodDelete, "/conversations/"+channel.ID.String()+"/members/"+staff.ID.String(), nil), http.StatusNoContent)
	staffConn.next(t, conversationUpdated(channel.ID))
	headConn.next(t, conversationUpdated(channel.ID))
	sentinel = e.send(t, head, general, "penanda setelah keluar")
	updates := 0
	for _, ev := range staff2Conn.until(t, messageNew(sentinel.ID)) {
		if conversationUpdated(channel.ID)(ev) {
			updates++
		}
	}
	if updates != 1 {
		t.Fatalf("staff2 got %d conversation.updated events, want 1 (the unchanged PUT must not emit one)", updates)
	}

	afterRemoval := e.send(t, head, channel.ID, "setelah dikeluarkan")
	staff2Conn.next(t, messageNew(afterRemoval.ID))
	sentinel = e.send(t, head, general, "penanda 2")
	requireNoEvent(t, staffConn.until(t, messageNew(sentinel.ID)), func(ev wsEvent) bool {
		return ev.Type != chat.EventPresence && ev.conversationID(t) == channel.ID
	}, "event for a channel the user was removed from")

	dm := e.dm(t, staff2, outsider)
	staff2Conn.next(t, conversationUpdated(dm.ID))
	outConn.next(t, conversationUpdated(dm.ID))
	again := e.dm(t, outsider, staff2)
	if again.ID != dm.ID {
		t.Fatalf("dm = %s, want existing %s", again.ID, dm.ID)
	}
	outSentinel := e.send(t, outsiderPeer, e.defaultChannel(t, other), "penanda 3")
	outSeen := outConn.until(t, messageNew(outSentinel.ID))
	requireNoEvent(t, outSeen, conversationUpdated(dm.ID), "event for an existing DM")
	requireNoEvent(t, outSeen, conversationUpdated(channel.ID), "event for a channel the outsider is not in")
}
