package chat_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestCreateDM_ReturnsExistingAndValidatesTarget(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	admin := e.user(t, contract.RoleAdmin, nil)
	inactive := testdb.CreateUserWith(t, e.pool, contract.RoleStaff, &div, testdb.UserOptions{Inactive: true})

	rec := e.do(t, a, http.MethodPost, "/conversations", map[string]any{"type": "dm", "user_id": b.ID})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	first := apitest.Decode[chat.Conversation](t, rec)
	if first.Type != chat.TypeDM || first.Name != nil || len(first.MemberIDs) != 2 {
		t.Fatalf("dm = %+v", first)
	}

	rec = e.do(t, b, http.MethodPost, "/conversations", map[string]any{"type": "dm", "user_id": a.ID})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if again := apitest.Decode[chat.Conversation](t, rec); again.ID != first.ID {
		t.Fatalf("second dm = %s, want existing %s", again.ID, first.ID)
	}

	ids := []string{a.ID.String(), b.ID.String()}
	slices.Sort(ids)
	var key string
	if err := e.pool.QueryRow(t.Context(), "select dm_key from conversations where id = $1", first.ID).Scan(&key); err != nil {
		t.Fatalf("read dm_key: %v", err)
	}
	if key != strings.Join(ids, ":") {
		t.Fatalf("dm_key = %q, want %q", key, strings.Join(ids, ":"))
	}

	adminDM := e.dm(t, admin, a)
	if adminDM.ID == first.ID || !slices.Contains(adminDM.MemberIDs, admin.ID) {
		t.Fatalf("admin dm = %+v", adminDM)
	}

	rejected := []map[string]any{
		{"type": "dm", "user_id": a.ID},
		{"type": "dm", "user_id": inactive.ID},
		{"type": "dm", "user_id": uuid.New()},
		{"type": "dm"},
		{"type": "dm", "user_id": b.ID, "name": "x"},
		{"type": "group", "name": "x"},
	}
	for _, body := range rejected {
		apitest.RequireError(t, e.do(t, a, http.MethodPost, "/conversations", body), http.StatusBadRequest, "validation_error")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where type = 'dm'"); n != 2 {
		t.Fatalf("dm conversations = %d, want 2", n)
	}
}

func TestCreateChannel_StaffForbidden(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	staff := e.user(t, contract.RoleStaff, &div)
	peer := e.user(t, contract.RoleStaff, &div)

	for _, convType := range []string{chat.TypeDivision, chat.TypeCross} {
		rec := e.do(t, staff, http.MethodPost, "/conversations", map[string]any{"type": convType, "name": "Liar", "member_ids": []uuid.UUID{staff.ID, peer.ID}})
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where not is_default"); n != 0 {
		t.Fatalf("conversations created by staff: %d", n)
	}
}

func TestCreateChannel_DivisionRules(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	otherStaff := e.user(t, contract.RoleStaff, &other)

	byHead := e.createChannel(t, head, chat.TypeDivision, "  Proyek A  ", staff.ID)
	if byHead.DivisionID == nil || *byHead.DivisionID != div || byHead.IsDefault || byHead.Name == nil || *byHead.Name != "Proyek A" {
		t.Fatalf("head channel = %+v", byHead)
	}
	if !slices.Contains(byHead.MemberIDs, staff.ID) || !slices.Contains(byHead.MemberIDs, head.ID) || len(byHead.MemberIDs) != 2 {
		t.Fatalf("head channel members = %v, want the chosen staff plus the creating head", byHead.MemberIDs)
	}
	if !e.isMember(t, byHead.ID, head.ID) {
		t.Fatal("creating head is not stored as member")
	}

	explicit := e.createDivisionChannel(t, head, div, "Eksplisit")
	if explicit.DivisionID == nil || *explicit.DivisionID != div || !slices.Equal(explicit.MemberIDs, []uuid.UUID{head.ID}) {
		t.Fatalf("head channel with own division_id = %+v", explicit)
	}

	byAdmin := e.createDivisionChannel(t, admin, other, "Audit Keuangan", otherStaff.ID)
	if byAdmin.DivisionID == nil || *byAdmin.DivisionID != other || slices.Contains(byAdmin.MemberIDs, admin.ID) {
		t.Fatalf("admin channel = %+v; admin must not join automatically", byAdmin)
	}
	emptyByAdmin := e.createDivisionChannel(t, admin, div, "Kosong")
	if emptyByAdmin.DivisionID == nil || *emptyByAdmin.DivisionID != div || len(emptyByAdmin.MemberIDs) != 0 {
		t.Fatalf("empty admin channel = %+v", emptyByAdmin)
	}

	withAdmin := e.createChannel(t, head, chat.TypeDivision, "Dengan Admin", staff.ID, admin.ID)
	if !slices.Contains(withAdmin.MemberIDs, admin.ID) {
		t.Fatal("admin can be added to a division channel explicitly")
	}

	rejected := []struct {
		actor  contract.Actor
		body   map[string]any
		status int
	}{
		{head, map[string]any{"type": "division", "division_id": other, "name": "Lain", "member_ids": []uuid.UUID{}}, http.StatusForbidden},
		{head, map[string]any{"type": "division", "name": "Campur", "member_ids": []uuid.UUID{otherStaff.ID}}, http.StatusBadRequest},
		{admin, map[string]any{"type": "division", "name": "Tanpa Divisi", "member_ids": []uuid.UUID{staff.ID}}, http.StatusBadRequest},
		{admin, map[string]any{"type": "division", "division_id": uuid.New(), "name": "Divisi Hantu"}, http.StatusBadRequest},
		{admin, map[string]any{"type": "division", "division_id": div, "name": "Campur", "member_ids": []uuid.UUID{staff.ID, otherStaff.ID}}, http.StatusBadRequest},
		{admin, map[string]any{"type": "cross", "division_id": div, "name": "Lintas"}, http.StatusBadRequest},
		{head, map[string]any{"type": "division", "name": "  ", "member_ids": []uuid.UUID{staff.ID}}, http.StatusBadRequest},
		{head, map[string]any{"type": "division", "member_ids": []uuid.UUID{staff.ID}}, http.StatusBadRequest},
		{head, map[string]any{"type": "division", "name": strings.Repeat("n", 101)}, http.StatusBadRequest},
		{head, map[string]any{"type": "division", "name": "Hantu", "member_ids": []uuid.UUID{uuid.New()}}, http.StatusBadRequest},
		{head, map[string]any{"type": "division", "name": "DM", "user_id": staff.ID}, http.StatusBadRequest},
		{head, map[string]any{"type": "dm", "user_id": staff.ID, "division_id": div}, http.StatusBadRequest},
	}
	for i, rq := range rejected {
		rec := e.do(t, rq.actor, http.MethodPost, "/conversations", rq.body)
		if rec.Code != rq.status {
			t.Fatalf("case %d: status = %d, want %d; body = %s", i, rec.Code, rq.status, rec.Body.String())
		}
	}

	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1", chat.ActionConversationCreated); n != 5 {
		t.Fatalf("conversation.created audit entries = %d, want 5", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where not is_default"); n != 5 {
		t.Fatalf("channels = %d, want 5", n)
	}
}

func TestCreateChannel_CrossRules(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	otherHead := e.user(t, contract.RoleHead, &other)
	inactive := testdb.CreateUserWith(t, e.pool, contract.RoleStaff, &div, testdb.UserOptions{Inactive: true})

	byHead := e.createChannel(t, head, chat.TypeCross, "Koordinasi", otherHead.ID)
	if byHead.DivisionID != nil || !slices.Contains(byHead.MemberIDs, head.ID) || !slices.Contains(byHead.MemberIDs, otherHead.ID) {
		t.Fatalf("head cross channel = %+v; creator head must be a member", byHead)
	}
	byAdmin := e.createChannel(t, admin, chat.TypeCross, "Pengumuman Kepala", head.ID, otherHead.ID)
	if slices.Contains(byAdmin.MemberIDs, admin.ID) {
		t.Fatal("admin must not join a channel automatically")
	}
	rec := e.do(t, admin, http.MethodPost, "/conversations", map[string]any{"type": "cross", "name": "Nonaktif", "member_ids": []uuid.UUID{inactive.ID}})
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
}

func TestManageMembers_AdminAndHeadOfDivision(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	staff2 := e.user(t, contract.RoleStaff, &div)
	otherStaff := e.user(t, contract.RoleStaff, &other)

	channel := e.createDivisionChannel(t, admin, div, "Proyek", staff.ID)
	path := func(u contract.Actor) string {
		return "/conversations/" + channel.ID.String() + "/members/" + u.ID.String()
	}

	apitest.RequireStatus(t, e.do(t, head, http.MethodPut, path(staff2), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, head, http.MethodPut, path(staff2), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, admin, http.MethodPut, path(admin), nil), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, head, http.MethodDelete, path(staff), nil), http.StatusNoContent)
	apitest.RequireError(t, e.do(t, head, http.MethodDelete, path(staff), nil), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, head, http.MethodPut, path(otherStaff), nil), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, head, http.MethodPut, "/conversations/"+channel.ID.String()+"/members/"+uuid.NewString(), nil), http.StatusBadRequest, "validation_error")

	if !e.isMember(t, channel.ID, staff2.ID) || !e.isMember(t, channel.ID, admin.ID) || e.isMember(t, channel.ID, staff.ID) || e.isMember(t, channel.ID, otherStaff.ID) {
		t.Fatal("membership does not match the accepted changes")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = $2", chat.ActionMemberAdded, channel.ID.String()); n != 2 {
		t.Fatalf("member_added audit entries = %d, want 2", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = $2 and detail->>'user_id' = $3", chat.ActionMemberRemoved, channel.ID.String(), staff.ID.String()); n != 1 {
		t.Fatalf("member_removed audit entries = %d, want 1", n)
	}

	cross := e.createChannel(t, admin, chat.TypeCross, "Lintas", head.ID)
	apitest.RequireStatus(t, e.do(t, admin, http.MethodPut, "/conversations/"+cross.ID.String()+"/members/"+otherStaff.ID.String(), nil), http.StatusNoContent)
	if !e.isMember(t, cross.ID, otherStaff.ID) {
		t.Fatal("admin could not add a member to a cross channel")
	}
}

func TestManageMembers_HeadCannotManageOtherDivisionOrCross(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	other := e.division(t, "Keuangan")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	otherHead := e.user(t, contract.RoleHead, &other)
	otherStaff := e.user(t, contract.RoleStaff, &other)
	otherStaff2 := e.user(t, contract.RoleStaff, &other)

	otherChannel := e.createChannel(t, otherHead, chat.TypeDivision, "Anggaran", otherStaff.ID)
	crossMember := e.createChannel(t, otherHead, chat.TypeCross, "Lintas", head.ID)
	crossOutside := e.createChannel(t, admin, chat.TypeCross, "Tertutup", otherHead.ID)

	cases := []struct {
		name   string
		method string
		conv   uuid.UUID
		target contract.Actor
		status int
		code   string
	}{
		{"other division add", http.MethodPut, otherChannel.ID, otherStaff2, http.StatusNotFound, "not_found"},
		{"other division remove", http.MethodDelete, otherChannel.ID, otherStaff, http.StatusNotFound, "not_found"},
		{"cross as member add", http.MethodPut, crossMember.ID, staff, http.StatusForbidden, "forbidden"},
		{"cross as member remove", http.MethodDelete, crossMember.ID, otherHead, http.StatusForbidden, "forbidden"},
		{"cross not member", http.MethodPut, crossOutside.ID, staff, http.StatusNotFound, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.do(t, head, tc.method, "/conversations/"+tc.conv.String()+"/members/"+tc.target.ID.String(), nil)
			apitest.RequireError(t, rec, tc.status, tc.code)
		})
	}

	if e.isMember(t, otherChannel.ID, otherStaff2.ID) || !e.isMember(t, otherChannel.ID, otherStaff.ID) ||
		e.isMember(t, crossMember.ID, staff.ID) || !e.isMember(t, crossMember.ID, otherHead.ID) ||
		e.isMember(t, crossOutside.ID, staff.ID) {
		t.Fatal("rejected requests changed membership")
	}

	staffChannel := e.createChannel(t, head, chat.TypeDivision, "Tim", staff.ID)
	apitest.RequireError(t, e.do(t, staff, http.MethodDelete, "/conversations/"+staffChannel.ID.String()+"/members/"+staff.ID.String(), nil), http.StatusForbidden, "forbidden")
}

func TestManageMembers_DefaultChannelAndDMLocked(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	admin := e.user(t, contract.RoleAdmin, nil)
	head := e.user(t, contract.RoleHead, &div)
	staff := e.user(t, contract.RoleStaff, &div)
	channel := e.defaultChannel(t, div)
	dm := e.dm(t, head, staff)

	for _, actor := range []contract.Actor{admin, head} {
		apitest.RequireError(t, e.do(t, actor, http.MethodDelete, "/conversations/"+channel.String()+"/members/"+staff.ID.String(), nil), http.StatusForbidden, "forbidden")
		apitest.RequireError(t, e.do(t, actor, http.MethodPut, "/conversations/"+channel.String()+"/members/"+admin.ID.String(), nil), http.StatusForbidden, "forbidden")
	}
	apitest.RequireError(t, e.do(t, head, http.MethodPut, "/conversations/"+dm.ID.String()+"/members/"+admin.ID.String(), nil), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, head, http.MethodDelete, "/conversations/"+dm.ID.String()+"/members/"+staff.ID.String(), nil), http.StatusForbidden, "forbidden")

	if !e.isMember(t, channel, staff.ID) || e.isMember(t, channel, admin.ID) || !e.isMember(t, dm.ID, staff.ID) || e.isMember(t, dm.ID, admin.ID) {
		t.Fatal("locked memberships changed")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action like 'conversation.member%'"); n != 0 {
		t.Fatalf("audit entries for rejected changes: %d", n)
	}
}

func TestSendMessage_ReplyToOtherConversationRejected(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	elsewhere := e.send(t, a, e.defaultChannel(t, div), "di channel")
	here := e.send(t, a, conv.ID, "di dm")

	path := "/conversations/" + conv.ID.String() + "/messages"
	for _, replyTo := range []int64{elsewhere.ID, here.ID + 1000} {
		rec := e.do(t, b, http.MethodPost, path, map[string]any{"client_msg_id": uuid.New(), "body": "balas", "reply_to": replyTo})
		apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	}
	rec := e.do(t, b, http.MethodPost, path, map[string]any{"client_msg_id": uuid.New(), "body": "balas", "reply_to": here.ID})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	if got := apitest.Decode[chat.Message](t, rec); got.ReplyTo == nil || *got.ReplyTo != here.ID {
		t.Fatalf("reply_to = %v, want %d", got.ReplyTo, here.ID)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from messages where conversation_id = $1", conv.ID); n != 2 {
		t.Fatalf("messages = %d, want 2", n)
	}
}

func TestSendMessage_BodyLimits(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	conv := e.dm(t, a, b)
	path := "/conversations/" + conv.ID.String() + "/messages"

	for name, body := range map[string]string{
		"too long": strings.Repeat("é", chat.MaxBodyLength+1),
		"empty":    "",
		"blank":    " \n\t ",
		"nul":      "a\x00b",
	} {
		rec := e.do(t, a, http.MethodPost, path, map[string]any{"client_msg_id": uuid.New(), "body": body})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", name, rec.Code)
		}
	}
	apitest.RequireError(t, e.do(t, a, http.MethodPost, path, map[string]any{"body": "tanpa id"}), http.StatusBadRequest, "validation_error")

	maxBody := strings.Repeat("é", chat.MaxBodyLength)
	if got := e.send(t, a, conv.ID, maxBody); got.Body != maxBody {
		t.Fatal("4000-character body was altered")
	}

	e.inTx(t, func(tx pgx.Tx) error {
		_, created, err := e.svc.PostMessage(t.Context(), tx, contract.NewMessage{ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: uuid.New()})
		if err != nil || !created {
			t.Errorf("PostMessage with empty body = %v, %v; want created", created, err)
		}
		return nil
	})
	e.inTx(t, func(tx pgx.Tx) error {
		_, _, err := e.svc.PostMessage(t.Context(), tx, contract.NewMessage{ConversationID: conv.ID, SenderID: a.ID, ClientMsgID: uuid.New(), Body: strings.Repeat("x", chat.MaxBodyLength+1)})
		if err == nil {
			t.Error("PostMessage accepted a body over the limit")
		}
		return nil
	})
	if n := testdb.Count(t, e.pool, "select count(*) from messages where conversation_id = $1", conv.ID); n != 2 {
		t.Fatalf("messages = %d, want 2", n)
	}
}

func TestMessenger_CanPostAndPostMessageRequireMembership(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	a := e.user(t, contract.RoleStaff, &div)
	b := e.user(t, contract.RoleStaff, &div)
	outsider := e.user(t, contract.RoleAdmin, nil)
	var conv uuid.UUID
	e.inTx(t, func(tx pgx.Tx) error {
		var err error
		conv, err = e.svc.EnsureDM(t.Context(), tx, a.ID, b.ID)
		return err
	})
	e.inTx(t, func(tx pgx.Tx) error {
		again, err := e.svc.EnsureDM(t.Context(), tx, b.ID, a.ID)
		if err == nil && again != conv {
			t.Errorf("EnsureDM returned %s, want existing %s", again, conv)
		}
		return err
	})

	if ok, err := e.svc.CanPost(t.Context(), a.ID, conv); err != nil || !ok {
		t.Fatalf("member CanPost = %v, %v", ok, err)
	}
	if ok, err := e.svc.CanPost(t.Context(), outsider.ID, conv); err != nil || ok {
		t.Fatalf("outsider CanPost = %v, %v", ok, err)
	}
	if _, err := e.pool.Exec(t.Context(), "update users set is_active = false where id = $1", b.ID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if ok, err := e.svc.CanPost(t.Context(), b.ID, conv); err != nil || ok {
		t.Fatalf("inactive member CanPost = %v, %v", ok, err)
	}

	for _, sender := range []uuid.UUID{outsider.ID, b.ID} {
		err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
			_, _, err := e.svc.PostMessage(t.Context(), tx, contract.NewMessage{ConversationID: conv, SenderID: sender, ClientMsgID: uuid.New(), Body: "x"})
			return err
		})
		if err == nil {
			t.Fatalf("PostMessage by %s succeeded, want rejection", sender)
		}
	}
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		_, err := e.svc.EnsureDM(t.Context(), tx, a.ID, a.ID)
		return err
	})
	if err == nil {
		t.Fatal("EnsureDM with the same user succeeded")
	}
}
