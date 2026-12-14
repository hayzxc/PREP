package chat_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestEnsureChannel_CreatesOnceAndFollowsDivisionName(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	first := e.defaultChannel(t, div)

	e.inTx(t, func(tx pgx.Tx) error { return e.svc.EnsureChannel(t.Context(), tx, div, "Operasional") })
	e.inTx(t, func(tx pgx.Tx) error { return e.svc.EnsureChannel(t.Context(), tx, div, "Operasi Lapangan") })

	if n := testdb.Count(t, e.pool, "select count(*) from conversations where division_id = $1 and is_default", div); n != 1 {
		t.Fatalf("default channels = %d, want 1", n)
	}
	if got := e.defaultChannel(t, div); got != first {
		t.Fatalf("default channel id changed from %s to %s", first, got)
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
	staff := e.user(t, contract.RoleStaff, &divA)
	defaultA, defaultB := e.defaultChannel(t, divA), e.defaultChannel(t, divB)

	if !e.isMember(t, defaultA, staff.ID) || e.isMember(t, defaultB, staff.ID) {
		t.Fatal("new user must join only the default channel of its division")
	}
	extraA := e.createChannel(t, headA, chat.TypeDivision, "Proyek A", staff.ID, headA.ID)
	cross := e.createChannel(t, headA, chat.TypeCross, "Lintas", staff.ID, headB.ID)
	dm := e.dm(t, staff, headB)

	e.place(t, headA.ID, contract.RoleHead, &divA)
	if !e.isMember(t, extraA.ID, headA.ID) || !e.isMember(t, defaultA, headA.ID) {
		t.Fatal("syncing to the same division removed channel memberships")
	}

	e.place(t, staff.ID, contract.RoleStaff, &divB)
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
	e.place(t, staff.ID, contract.RoleAdmin, nil)
	if n := testdb.Count(t, e.pool,
		"select count(*) from conversation_members m join conversations c on c.id = m.conversation_id where m.user_id = $1 and c.type = 'division'", staff.ID); n != 0 {
		t.Fatalf("admin still in %d division channels", n)
	}
	if e.isMember(t, extraB.ID, staff.ID) {
		t.Fatal("admin still in additional division channel")
	}
	if !e.isMember(t, cross.ID, staff.ID) || !e.isMember(t, dm.ID, staff.ID) {
		t.Fatal("becoming admin must not touch cross channels or DMs")
	}
}

func TestSyncMember_CreatesMissingDefaultChannel(t *testing.T) {
	e := setup(t)
	div := testdb.CreateDivision(t, e.pool, "Gudang")
	staff := testdb.CreateUser(t, e.pool, contract.RoleStaff, &div)

	e.inTx(t, func(tx pgx.Tx) error { return e.svc.SyncMember(t.Context(), tx, staff.ID, &div) })
	e.inTx(t, func(tx pgx.Tx) error { return e.svc.SyncMember(t.Context(), tx, staff.ID, &div) })

	channel := e.defaultChannel(t, div)
	if !e.isMember(t, channel, staff.ID) {
		t.Fatal("user not in created default channel")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversations where division_id = $1 and is_default and name = 'Gudang'", div); n != 1 {
		t.Fatalf("default channels named after division = %d, want 1", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from conversation_members where user_id = $1", staff.ID); n != 1 {
		t.Fatalf("memberships = %d, want 1", n)
	}
}

func TestSyncMember_RollsBackWithTransaction(t *testing.T) {
	e := setup(t)
	div := e.division(t, "Operasional")
	staff := e.user(t, contract.RoleStaff, &div)
	channel := e.defaultChannel(t, div)

	errAbort := errors.New("abort")
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		if err := e.svc.SyncMember(t.Context(), tx, staff.ID, nil); err != nil {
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
