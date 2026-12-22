package main

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestHRIS01_AccountDivisionChangeIsRecordedAsMutation(t *testing.T) {
	a := newApp(t)
	from := testdb.CreateDivision(t, a.db.Pool, "Operasional")
	to := testdb.CreateDivision(t, a.db.Pool, "Keuangan")
	admin := testdb.CreateUser(t, a.db.Pool, contract.RoleAdmin, nil)
	staff := testdb.CreateUser(t, a.db.Pool, contract.RoleStaff, &from)
	if _, err := a.db.Pool.Exec(t.Context(), "insert into employee_profiles (user_id, job_title) values ($1, 'Analis')", staff.ID); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	cookie := testdb.SessionCookie(t, a.db.Pool, admin.ID)
	patch := func(body map[string]any) {
		t.Helper()
		apitest.RequireStatus(t, apitest.Do(t, a.router, http.MethodPatch, "/api/v1/users/"+staff.ID.String(), body, cookie), http.StatusOK)
	}
	requireMutation := func(from, to *uuid.UUID, total int) {
		t.Helper()
		const matching = `select count(*) from employee_mutations where user_id = $1 and created_by = $2
			and from_division_id is not distinct from $3 and to_division_id is not distinct from $4
			and from_job_title = 'Analis' and to_job_title = 'Analis'`
		if n := testdb.Count(t, a.db.Pool, matching, staff.ID, admin.ID, from, to); n != 1 {
			t.Fatalf("matching mutations = %d, want 1", n)
		}
		if n := testdb.Count(t, a.db.Pool, "select count(*) from employee_mutations"); n != total {
			t.Fatalf("mutations = %d, want %d", n, total)
		}
	}

	patch(map[string]any{"division_id": to})
	requireMutation(&from, &to, 1)
	patch(map[string]any{"name": "Nama Baru", "role": "head", "division_id": to})
	requireMutation(&from, &to, 1)
	patch(map[string]any{"role": "admin", "division_id": nil})
	requireMutation(&to, nil, 2)
}
