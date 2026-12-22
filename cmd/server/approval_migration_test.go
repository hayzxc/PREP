package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/testdb"
	"inventaris-kantor.local/migrations"
)

func TestMigration7_BackfillsPendingLeaves(t *testing.T) {
	pool := testdb.New(t)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close migration db: %v", err)
		}
	})
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("migration provider: %v", err)
	}
	if _, err := provider.DownTo(t.Context(), 6); err != nil {
		t.Fatalf("migrate down: %v", err)
	}

	ops := testdb.CreateDivision(t, pool, "Operasional")
	fin := testdb.CreateDivision(t, pool, "Keuangan")
	user := func(role string, division *uuid.UUID, inactive bool) uuid.UUID {
		t.Helper()
		return testdb.CreateUserWith(t, pool, role, division, testdb.UserOptions{Inactive: inactive}).ID
	}
	admin := user(contract.RoleAdmin, nil, false)
	head := user(contract.RoleHead, &ops, false)
	staff := user(contract.RoleStaff, &ops, false)
	movedHead := user(contract.RoleHead, &fin, false)

	insert := func(requester uuid.UUID, approver *uuid.UUID, status string) uuid.UUID {
		t.Helper()
		id, subject := uuid.New(), uuid.New()
		if _, err := pool.Exec(t.Context(), `insert into leave_requests (id, user_id, division_id, leave_type, start_date, end_date, days_count, reason, status)
			values ($1, $2, $3, 'sick', '2026-12-01', '2026-12-01', 1, 'x', $4)`, subject, requester, ops, status); err != nil {
			t.Fatalf("insert leave: %v", err)
		}
		if _, err := pool.Exec(t.Context(), `insert into approvals (id, requester_id, approver_id, subject_type, subject_id, title, status, decided_by, decided_at)
			values ($1, $2, $3, 'leave_request', $4, 'Izin', $5, case when $5 = 'approved' then $3::uuid end, case when $5 = 'approved' then now() end)`,
			id, requester, approver, subject, status); err != nil {
			t.Fatalf("insert approval: %v", err)
		}
		return id
	}
	general := uuid.New()
	if _, err := pool.Exec(t.Context(), "insert into approvals (id, requester_id, approver_id, title) values ($1, $2, $3, 'Laptop')", general, staff, movedHead); err != nil {
		t.Fatalf("insert general approval: %v", err)
	}
	demoted, inactive := user(contract.RoleStaff, &ops, false), user(contract.RoleHead, &ops, true)
	inactiveAdmin := user(contract.RoleAdmin, nil, true)
	cases := []struct {
		name     string
		id       uuid.UUID
		approver *uuid.UUID
		division *uuid.UUID
	}{
		{"current head", insert(staff, &head, "pending"), &head, &ops},
		{"admin", insert(staff, &admin, "pending"), &admin, &ops},
		{"moved head", insert(staff, &movedHead, "pending"), nil, &ops},
		{"demoted head", insert(staff, &demoted, "pending"), nil, &ops},
		{"inactive head", insert(staff, &inactive, "pending"), nil, &ops},
		{"inactive admin", insert(staff, &inactiveAdmin, "pending"), nil, &ops},
		{"requested by head", insert(head, nil, "pending"), nil, nil},
		{"approved", insert(staff, &movedHead, "approved"), &movedHead, nil},
		{"cancelled", insert(staff, &movedHead, "cancelled"), &movedHead, nil},
		{"general", general, &movedHead, nil},
	}

	if _, err := provider.UpTo(t.Context(), 7); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	const matching = "select count(*) from approvals where id = $1 and approver_id is not distinct from $2 and approver_division_id is not distinct from $3"
	for _, tc := range cases {
		if n := testdb.Count(t, pool, matching, tc.id, tc.approver, tc.division); n != 1 {
			t.Errorf("%s: unexpected approver or division", tc.name)
		}
	}
}
