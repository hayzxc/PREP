package org_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func adminAccount(email string) map[string]any {
	return map[string]any{"name": "Admin Lain", "email": email, "password": "rahasia-123", "role": "admin"}
}

func TestCreateUser_AdminCreatesAnotherAdmin(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.admin, http.MethodPost, "/users", adminAccount("admin2@kantor.test"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	created := apitest.Decode[org.User](t, rec)
	if created.Role != contract.RoleAdmin || created.DivisionID != nil || !created.IsActive {
		t.Fatalf("user = %+v, want an active admin without a division", created)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and actor_id = $2 and target_id = $3 and detail->>'role' = 'admin'",
		org.ActionUserCreated, e.admin.ID, created.ID.String()); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}

	second := contract.Actor{ID: created.ID, Role: contract.RoleAdmin}
	apitest.RequireStatus(t, e.do(t, second, http.MethodPost, "/users", adminAccount("admin3@kantor.test")), http.StatusCreated)
}

func TestCreateUser_OnlyAdminCreatesAdmin(t *testing.T) {
	e := setup(t)
	hr := testdb.CreateUser(t, e.pool, contract.RoleHR, &e.division)
	for _, actor := range []contract.Actor{hr, e.head, e.staff} {
		rec := e.do(t, actor, http.MethodPost, "/users", adminAccount(uuid.NewString()+"@kantor.test"))
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from users where role = 'admin'"); n != 1 {
		t.Fatalf("admins = %d, want 1", n)
	}
}
