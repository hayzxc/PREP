package chat_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/testdb"
)

func sameSet(a, b []uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}

func TestEnsureChannel_CreatesOnceAndFollowsDivisionName(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	first := e.defaultChannel(t, div)

	if got := e.ensureChannel(t, div, "Operasional"); got != first {
		t.Fatalf("EnsureChannel returned %s, want default channel %s", got, first)
	}
	if got := e.ensureChannel(t, div, "Operasi Lapangan"); got != first {
		t.Fatalf("EnsureChannel after rename returned %s, want %s", got, first)
	}

	if n := testdb.Count(t, e.pool, "select count(*) from conversations where division_id = $1 and is_default", div); n != 1 {
		t.Fatalf("default channels = %d, want 1", n)
	}
	var convType, name string
	if err := e.pool.QueryRow(t.Context(), "select type, name from conversations where id = $1", first).Scan(&convType, &name); err != nil {
		t.Fatalf("read channel: %v", err)
	}
	if convType != chat.TypeDivision || name != "Operasi Lapangan" {
		t.Fatalf("channel = %s %q, want division %q", convType, name, "Operasi Lapangan")
	}
}

func TestSyncMember_MoveDivisionAndBecomeAdmin(t *testing.T) {
	e := setup(t)
	divA := e.division(t, "Operasional")
	divB := e.division(t, "Keuangan")
	headA := e.user(t, contract.RoleHead, &divA)
	headB := e.user(t, contract.RoleHead, &divB)
	defaultA, defaultB := e.defaultChannel(t, divA), e.defaultChannel(t, divB)

	staff := testdb.CreateUser(t, e.pool, contract.RoleStaff, &divA)
	if changed := e.syncMember(t, staff.ID, &divA); !sameSet(changed, []uuid.UUID{defaultA}) {
		t.Fatalf("new user changed = %v, want [%s]", changed, defaultA)
	}
	if !e.isMember(t, defaultA, staff.ID) || e.isMember(t, defaultB, staff.ID) {
		t.Fatal("new user must join only the default channel of its division")
	}
	extraA := e.createChannel(t, headA, chat.TypeDivision, "Proyek A", staff.ID, headA.ID)
	cross := e.createChannel(t, headA, chat.TypeCross, "Lintas", staff.ID, headB.ID)
	dm := e.dm(t, headB, contract.Actor{ID: staff.ID})

	if changed := e.place(t, headA.ID, contract.RoleHead, &divA); len(changed) != 0 {
		t.Fatalf("syncing to the same division changed %v, want nothing", changed)
	}
	if !e.isMember(t, extraA.ID, headA.ID) || !e.isMember(t, defaultA, headA.ID) {
		t.Fatal("syncing to the same division removed channel memberships")
	}

	if changed := e.place(t, staff.ID, contract.RoleStaff, &divB); !sameSet(changed, []uuid.UUID{defaultA, extraA.ID, defaultB}) {
		t.Fatalf("move changed = %v, want old default, old extra and new default", changed)
	}
	if e.isMember(t, defaultA, staff.ID) || e.isMember(t, extraA.ID, staff.ID) {
		t.Fatal("moved user still in old division channels")
	}
	if !e.isMember(t, defaultB, staff.ID) {
		t.Fatal("moved user not in new default channel")
	}
	if !e.isMember(t, cross.ID, staff.ID) || !e.isMember(t, dm.ID, staff.ID) {
		t.Fatal("moving division must not touch cross channels or DMs")
	}

	extraB := e.createChannel(t, headB, chat.TypeDivision, "Proyek B", staff.ID)
	if changed := e.place(t, staff.ID, contract.RoleAdmin, nil); !sameSet(changed, []uuid.UUID{defaultB, extraB.ID}) {
		t.Fatalf("become admin changed = %v, want [%s %s]", changed, defaultB, extraB.ID)
	}
	if n := testdb.Count(t, e.pool,
		"select count(*) from conversation_members m join conversations c on c.id = m.conversation_id where m.user_id = $1 and c.type = 'division'", staff.ID); n != 0 {
		t.Fatalf("admin still in %d division channels", n)
	}
	if !e.isMember(t, cross.ID, staff.ID) || !e.isMember(t, dm.ID, staff.ID) {
		t.Fatal("becoming admin must not touch cross channels or DMs")
	}
	if changed := e.place(t, staff.ID, contract.RoleAdmin, nil); len(changed) != 0 {
		t.Fatalf("repeated sync changed %v, want nothing", changed)
	}
}

func TestSyncMember_CreatesMissingDefaultChannel(t *testing.T) {
	e := setup(t)
	div := testdb.CreateDivision(t, e.pool, "Gudang")
	staff := testdb.CreateUser(t, e.pool, contract.RoleStaff, &div)

	first := e.syncMember(t, staff.ID, &div)
	if again := e.syncMember(t, staff.ID, &div); len(again) != 0 {
		t.Fatalf("second sync changed %v, want nothing", again)
	}

	channel := e.defaultChannel(t, div)
	if !slices.Equal(first, []uuid.UUID{channel}) {
		t.Fatalf("first sync changed %v, want [%s]", first, channel)
	}
	if !e.isMember(t, channel, staff.ID) {
		t.Fatal("user not in created default channel")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where division_id = $1 and is_default and name = 'Gudang'", div); n != 1 {
		t.Fatalf("default channels named after division = %d, want 1", n)
	}
}

func TestSyncMember_RollsBackWithTransaction(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	staff := e.user(t, contract.RoleStaff, &div)
	channel := e.defaultChannel(t, div)

	errAbort := errors.New("abort")
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		if _, err := e.svc.SyncMember(t.Context(), tx, staff.ID, nil); err != nil {
			return err
		}
		return errAbort
	})
	if !errors.Is(err, errAbort) {
		t.Fatalf("transaction error = %v, want abort", err)
	}
	if !e.isMember(t, channel, staff.ID) {
		t.Fatal("SyncMember changes survived a rolled back transaction")
	}
}

func TestAnnounceChanged_NotifiesMembersAndRemovedUserOnce(t *testing.T) {
	e := setup(t)
	divA := e.division(t, "Operasional")
	divB := e.division(t, "Keuangan")
	stayA := e.user(t, contract.RoleStaff, &divA)
	stayB := e.user(t, contract.RoleStaff, &divB)
	mover := e.user(t, contract.RoleStaff, &divA)
	bystander := e.user(t, contract.RoleStaff, &divB)
	defaultA, defaultB := e.defaultChannel(t, divA), e.defaultChannel(t, divB)

	stayAConn := e.connect(t, stayA)
	stayBConn := e.connect(t, stayB)
	moverPhone := e.connect(t, mover)
	moverLaptop := e.connect(t, mover)

	changed := e.place(t, mover.ID, contract.RoleStaff, &divB)
	e.svc.AnnounceChanged(t.Context(), append(changed, changed...), []uuid.UUID{mover.ID, mover.ID})

	stayAConn.next(t, conversationUpdated(defaultA))
	stayBConn.next(t, conversationUpdated(defaultB))
	for _, c := range []*wsClient{moverPhone, moverLaptop} {
		sentinel := e.send(t, bystander, defaultB, "penanda")
		counts := map[uuid.UUID]int{}
		for _, ev := range c.until(t, messageNew(sentinel.ID)) {
			if ev.Type == chat.EventConversationUpdated {
				counts[ev.conversationID(t)]++
			}
		}
		if counts[defaultA] != 1 || counts[defaultB] != 1 || len(counts) != 2 {
			t.Fatalf("mover connection got conversation.updated counts %v, want one per changed channel", counts)
		}
	}

	sentinel := e.send(t, stayA, defaultA, "penanda A")
	requireNoEvent(t, stayAConn.until(t, messageNew(sentinel.ID)), conversationUpdated(defaultB), "event for a channel stayA is not in")
}
