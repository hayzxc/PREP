package chat_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func messageIDs(items []chat.Message) []int64 {
	ids := make([]int64, 0, len(items))
	for _, m := range items {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestCHAT01_MessageReachesOnlineRecipient(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)

	bConn := e.connect(t, b)
	sent := e.send(t, a, conv.ID, "Halo, rapat jam 10")

	ev := bConn.next(t, messageNew(sent.ID))
	got := decodeData[chat.Message](t, ev)
	if got.Body != "Halo, rapat jam 10" || got.SenderID != a.ID || got.ConversationID != conv.ID || got.ClientMsgID != sent.ClientMsgID {
		t.Fatalf("message.new = %+v, want message %+v", got, sent)
	}
	if got.Files == nil {
		t.Fatal("files must be an empty list, not null")
	}

	channel := e.defaultChannel(t, div)
	inChannel := e.send(t, a, channel, "Untuk semua")
	bConn.next(t, messageNew(inChannel.ID))
}

func TestCHAT02_ReconnectFetchesExactlyMissedMessages(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)

	first := e.connect(t, b)
	m1 := e.send(t, a, conv.ID, "satu")
	first.next(t, messageNew(m1.ID))
	first.close(t)
	first.waitClosed(t)

	m2 := e.send(t, a, conv.ID, "dua")
	m3 := e.send(t, a, conv.ID, "tiga")

	second := e.connect(t, b)
	page := e.messages(t, b, conv.ID, "after="+strconv.FormatInt(m1.ID, 10))
	if got, want := messageIDs(page.Items), []int64{m2.ID, m3.ID}; !slices.Equal(got, want) {
		t.Fatalf("after=%d returned %v, want %v", m1.ID, got, want)
	}

	m4 := e.send(t, a, conv.ID, "empat")
	before := second.until(t, messageNew(m4.ID))
	for _, ev := range before {
		if ev.Type == chat.EventMessageNew {
			t.Fatalf("reconnected socket received an unexpected message before m4: %s", ev.Data)
		}
	}

	page = e.messages(t, b, conv.ID, "after="+strconv.FormatInt(m3.ID, 10))
	if got, want := messageIDs(page.Items), []int64{m4.ID}; !slices.Equal(got, want) {
		t.Fatalf("after=%d returned %v, want %v", m3.ID, got, want)
	}
}

func TestCHAT02_HistoryPagination(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)

	var all []int64
	for i := range 5 {
		all = append(all, e.send(t, a, conv.ID, "pesan "+strconv.Itoa(i)).ID)
	}

	latest := e.messages(t, b, conv.ID, "limit=2")
	if got := messageIDs(latest.Items); !slices.Equal(got, all[3:]) {
		t.Fatalf("latest = %v, want %v", got, all[3:])
	}
	if latest.NextBefore == nil || *latest.NextBefore != all[3] {
		t.Fatalf("next_before = %v, want %d", latest.NextBefore, all[3])
	}
	older := e.messages(t, b, conv.ID, "limit=2&before="+strconv.FormatInt(*latest.NextBefore, 10))
	if got := messageIDs(older.Items); !slices.Equal(got, all[1:3]) {
		t.Fatalf("before page = %v, want %v", got, all[1:3])
	}
	oldest := e.messages(t, b, conv.ID, "limit=2&before="+strconv.FormatInt(*older.NextBefore, 10))
	if got := messageIDs(oldest.Items); !slices.Equal(got, all[:1]) || oldest.NextBefore != nil {
		t.Fatalf("last page = %v next_before %v, want %v and null", got, oldest.NextBefore, all[:1])
	}
	after := e.messages(t, b, conv.ID, "limit=2&after="+strconv.FormatInt(all[0], 10))
	if got := messageIDs(after.Items); !slices.Equal(got, all[1:3]) {
		t.Fatalf("after page = %v, want %v", got, all[1:3])
	}

	base := "/conversations/" + conv.ID.String() + "/messages?"
	for _, query := range []string{"limit=0", "limit=51", "limit=x", "before=-1", "after=abc", "before=3&after=1"} {
		apitest.RequireError(t, e.do(t, b, http.MethodGet, base+query, nil), http.StatusBadRequest, "validation_error")
	}
}

func TestCHAT03_ResendWithSameClientMsgIDDoesNotDuplicate(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	bConn := e.connect(t, b)

	path := "/conversations/" + conv.ID.String() + "/messages"
	req := map[string]any{"client_msg_id": uuid.New(), "body": "kirim sekali"}
	first := e.do(t, a, http.MethodPost, path, req)
	apitest.RequireStatus(t, first, http.StatusCreated)
	second := e.do(t, a, http.MethodPost, path, req)
	apitest.RequireStatus(t, second, http.StatusOK)

	m1 := apitest.Decode[chat.Message](t, first)
	m2 := apitest.Decode[chat.Message](t, second)
	if m1.ID != m2.ID || m2.Body != "kirim sekali" {
		t.Fatalf("resend returned %+v, want original %+v", m2, m1)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from messages where conversation_id = $1", conv.ID); n != 1 {
		t.Fatalf("messages = %d, want 1", n)
	}

	sentinel := e.send(t, a, conv.ID, "penanda")
	seen := bConn.until(t, messageNew(sentinel.ID))
	count := 0
	for _, ev := range seen {
		if messageNew(m1.ID)(ev) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("message.new for %d delivered %d times, want 1", m1.ID, count)
	}

	var id int64
	var created bool
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		id, created, err = e.svc.PostMessage(t.Context(), tx, contract.NewMessage{
			ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: m1.ClientMsgID, Body: "lain",
		})
		return err
	})
	if id != m1.ID || created {
		t.Fatalf("PostMessage resend = %d, %v; want %d, false", id, created, m1.ID)
	}
}

func TestCHAT04_UnreadCountConsistentAcrossDevices(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)

	laptop := e.connect(t, b)
	phone := e.connect(t, b)
	aConn := e.connect(t, a)

	m1 := e.send(t, a, conv.ID, "satu")
	m2 := e.send(t, a, conv.ID, "dua")
	own := e.send(t, b, conv.ID, "balasan sendiri")
	for _, c := range []*wsClient{laptop, phone} {
		c.next(t, messageNew(m2.ID))
		c.next(t, messageNew(own.ID))
	}

	got := e.conversations(t, b)[conv.ID]
	if got.UnreadCount != 2 || got.LastMessageID == nil || *got.LastMessageID != own.ID {
		t.Fatalf("before read: unread = %d last = %v, want 2 and %d", got.UnreadCount, got.LastMessageID, own.ID)
	}

	rec := e.do(t, b, http.MethodPost, "/conversations/"+conv.ID.String()+"/read", map[string]any{"last_read_message_id": m2.ID})
	apitest.RequireStatus(t, rec, http.StatusOK)
	state := apitest.Decode[chat.ReadState](t, rec)
	if state.LastReadMessageID == nil || *state.LastReadMessageID != m2.ID {
		t.Fatalf("read state = %+v, want last read %d", state, m2.ID)
	}

	for name, c := range map[string]*wsClient{"laptop": laptop, "phone": phone, "sender": aConn} {
		ev := c.next(t, ofType(chat.EventMessageRead))
		read := decodeData[chat.ReadState](t, ev)
		if read.ConversationID != conv.ID || read.UserID != b.ID || read.LastReadMessageID == nil || *read.LastReadMessageID != m2.ID {
			t.Fatalf("%s got message.read %s", name, ev.Data)
		}
	}
	if got := e.conversations(t, b)[conv.ID]; got.UnreadCount != 0 {
		t.Fatalf("after read: unread = %d, want 0", got.UnreadCount)
	}
	if got := e.conversations(t, a)[conv.ID]; got.UnreadCount != 1 {
		t.Fatalf("sender unread = %d, want 1 (the reply)", got.UnreadCount)
	}

	rec = e.do(t, b, http.MethodPost, "/conversations/"+conv.ID.String()+"/read", map[string]any{"last_read_message_id": m1.ID})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if state := apitest.Decode[chat.ReadState](t, rec); state.LastReadMessageID == nil || *state.LastReadMessageID != m2.ID {
		t.Fatalf("read moved backwards: %+v", state)
	}
	if got := e.conversations(t, b)[conv.ID]; got.LastReadMessageID == nil || *got.LastReadMessageID != m2.ID {
		t.Fatalf("stored last read = %v, want %d", got.LastReadMessageID, m2.ID)
	}

	m3 := e.send(t, a, conv.ID, "tiga")
	seen := phone.until(t, messageNew(m3.ID))
	for _, ev := range seen {
		if ev.Type == chat.EventMessageRead {
			t.Fatalf("backward read must not be broadcast: %s", ev.Data)
		}
	}
	if got := e.conversations(t, b)[conv.ID]; got.UnreadCount != 1 {
		t.Fatalf("after new message: unread = %d, want 1", got.UnreadCount)
	}
}

func TestCHAT04_ReadRejectsMessageFromOtherConversation(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	other := e.send(t, a, e.defaultChannel(t, div), "di channel")

	path := "/conversations/" + conv.ID.String() + "/read"
	apitest.RequireError(t, e.do(t, b, http.MethodPost, path, map[string]any{"last_read_message_id": other.ID}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, b, http.MethodPost, path, map[string]any{"last_read_message_id": 0}), http.StatusBadRequest, "validation_error")
}

type typingEvent struct {
	ConversationID uuid.UUID `json:"conversation_id"`
	UserID         uuid.UUID `json:"user_id"`
}

func TestCHAT05_NonMemberCannotReadOrReceiveEvents(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	head := e.user(t, contract.RoleHead, &div)
	member := e.user(t, contract.RoleStaff, &div)
	outsider := e.user(t, contract.RoleStaff, &other)
	peer := e.user(t, contract.RoleStaff, &other)

	secret := e.createChannel(t, head, chat.TypeDivision, "Rahasia", head.ID, member.ID)
	outsiderChannel := e.defaultChannel(t, other)

	outConn := e.connect(t, outsider)
	memberConn := e.connect(t, member)
	headConn := e.connect(t, head)
	peerConn := e.connect(t, peer)

	m := e.send(t, head, secret.ID, "hanya anggota")
	memberConn.next(t, messageNew(m.ID))

	memberConn.sendTyping(t, secret.ID)
	typing := decodeData[typingEvent](t, headConn.next(t, ofType(chat.EventTyping)))
	if typing.ConversationID != secret.ID || typing.UserID != member.ID {
		t.Fatalf("typing = %+v, want conversation %s from %s", typing, secret.ID, member.ID)
	}

	outConn.sendTyping(t, secret.ID)
	outConn.sendTyping(t, outsiderChannel)
	peerTyping := decodeData[typingEvent](t, peerConn.next(t, ofType(chat.EventTyping)))
	if peerTyping.ConversationID != outsiderChannel || peerTyping.UserID != outsider.ID {
		t.Fatalf("peer typing = %+v", peerTyping)
	}
	headSentinel := e.send(t, member, secret.ID, "penanda anggota")
	for _, ev := range headConn.until(t, messageNew(headSentinel.ID)) {
		if ev.Type == chat.EventTyping {
			t.Fatalf("typing from a non-member was relayed: %s", ev.Data)
		}
	}

	sentinel := e.send(t, peer, outsiderChannel, "penanda")
	for _, ev := range outConn.until(t, messageNew(sentinel.ID)) {
		if ev.Type != chat.EventPresence && ev.conversationID(t) == secret.ID {
			t.Fatalf("outsider received %s for a conversation it is not in: %s", ev.Type, ev.Data)
		}
	}

	base := "/conversations/" + secret.ID.String()
	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, base + "/messages", nil},
		{http.MethodGet, base + "/messages?after=0", nil},
		{http.MethodPost, base + "/messages", map[string]any{"client_msg_id": uuid.New(), "body": "masuk"}},
		{http.MethodPost, base + "/read", map[string]any{"last_read_message_id": m.ID}},
		{http.MethodPut, base + "/members/" + outsider.ID.String(), nil},
		{http.MethodDelete, base + "/members/" + member.ID.String(), nil},
		{http.MethodGet, "/conversations/" + uuid.NewString() + "/messages", nil},
		{http.MethodGet, "/conversations/bukan-uuid/messages", nil},
	}
	for _, rq := range requests {
		apitest.RequireError(t, e.do(t, outsider, rq.method, rq.path, rq.body), http.StatusNotFound, "not_found")
	}
	if _, ok := e.conversations(t, outsider)[secret.ID]; ok {
		t.Fatal("outsider sees the conversation in its list")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from messages where conversation_id = $1", secret.ID); n != 2 {
		t.Fatalf("messages = %d, want 2", n)
	}
	if !e.isMember(t, secret.ID, member.ID) || e.isMember(t, secret.ID, outsider.ID) {
		t.Fatal("membership changed by a non-member")
	}
}

func TestCHAT05_AdminCannotOpenOthersDM(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	admin := e.user(t, contract.RoleAdmin, nil)
	a := e.user(t, contract.RoleHead, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	m := e.send(t, a, conv.ID, "pribadi")

	base := "/conversations/" + conv.ID.String()
	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, base + "/messages", nil},
		{http.MethodPost, base + "/messages", map[string]any{"client_msg_id": uuid.New(), "body": "intip"}},
		{http.MethodPost, base + "/read", map[string]any{"last_read_message_id": m.ID}},
		{http.MethodPut, base + "/members/" + admin.ID.String(), nil},
		{http.MethodDelete, base + "/members/" + b.ID.String(), nil},
	}
	for _, rq := range requests {
		apitest.RequireError(t, e.do(t, admin, rq.method, rq.path, rq.body), http.StatusNotFound, "not_found")
	}
	if _, ok := e.conversations(t, admin)[conv.ID]; ok {
		t.Fatal("admin sees someone else's DM")
	}
	if e.isMember(t, conv.ID, admin.ID) || !e.isMember(t, conv.ID, b.ID) {
		t.Fatal("DM membership changed")
	}
}
