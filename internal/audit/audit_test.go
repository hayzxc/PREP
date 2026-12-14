package audit_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type page struct {
	Items      []audit.Entry `json:"items"`
	NextBefore *int64        `json:"next_before"`
}

func router(svc *audit.Service, authSvc *auth.Service) http.Handler {
	r := chi.NewRouter()
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	audit.NewHandler(svc).Routes(r)
	return r
}

func TestAuditLogs_NonAdminForbidden(t *testing.T) {
	pool := testdb.New(t)
	svc := audit.NewService(pool)
	h := router(svc, auth.NewService(pool, svc))
	div := testdb.CreateDivision(t, pool, "Umum")
	if err := svc.Log(t.Context(), nil, "test.event", "x", "1", nil); err != nil {
		t.Fatalf("Log: %v", err)
	}

	for _, role := range []string{contract.RoleHead, contract.RoleStaff} {
		actor := testdb.CreateUser(t, pool, role, &div)
		rec := apitest.Do(t, h, http.MethodGet, "/audit-logs", nil, testdb.SessionCookie(t, pool, actor.ID))
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
		rec = apitest.Do(t, h, http.MethodGet, "/audit-logs?before=abc", nil, testdb.SessionCookie(t, pool, actor.ID))
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
	apitest.RequireError(t, apitest.Do(t, h, http.MethodGet, "/audit-logs", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestAuditLogs_AdminPagination(t *testing.T) {
	pool := testdb.New(t)
	svc := audit.NewService(pool)
	h := router(svc, auth.NewService(pool, svc))
	admin := testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	cookie := testdb.SessionCookie(t, pool, admin.ID)

	for i := range 60 {
		if err := svc.Log(t.Context(), &admin.ID, "test.event", "item", fmt.Sprint(i), map[string]int{"n": i}); err != nil {
			t.Fatalf("Log: %v", err)
		}
	}

	rec := apitest.Do(t, h, http.MethodGet, "/audit-logs", nil, cookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	first := apitest.Decode[page](t, rec)
	if len(first.Items) != audit.PageSize || first.NextBefore == nil {
		t.Fatalf("first page items = %d, next = %v", len(first.Items), first.NextBefore)
	}
	if first.Items[0].TargetID != "59" || first.Items[0].ActorID == nil || *first.Items[0].ActorID != admin.ID {
		t.Fatalf("first item = %+v", first.Items[0])
	}
	var detail map[string]int
	if err := json.Unmarshal(first.Items[0].Detail, &detail); err != nil || detail["n"] != 59 {
		t.Fatalf("detail = %s, %v", first.Items[0].Detail, err)
	}
	if first.Items[0].CreatedAt.Location().String() != "UTC" {
		t.Fatalf("created_at not UTC: %v", first.Items[0].CreatedAt)
	}
	for i := 1; i < len(first.Items); i++ {
		if first.Items[i].ID >= first.Items[i-1].ID {
			t.Fatal("items not ordered newest first")
		}
	}

	rec = apitest.Do(t, h, http.MethodGet, fmt.Sprintf("/audit-logs?before=%d", *first.NextBefore), nil, cookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	second := apitest.Decode[page](t, rec)
	if len(second.Items) != 10 || second.NextBefore != nil || second.Items[9].TargetID != "0" {
		t.Fatalf("second page = %d items, next = %v", len(second.Items), second.NextBefore)
	}

	for _, bad := range []string{"abc", "0", "-5"} {
		apitest.RequireError(t, apitest.Do(t, h, http.MethodGet, "/audit-logs?before="+bad, nil, cookie), http.StatusBadRequest, "validation_error")
	}
}

func TestAuditor_NullDetail(t *testing.T) {
	pool := testdb.New(t)
	svc := audit.NewService(pool)
	if err := svc.Log(t.Context(), nil, "test.null", "x", "1", nil); err != nil {
		t.Fatalf("Log: %v", err)
	}
	if n := testdb.Count(t, pool, "select count(*) from audit_logs where action = 'test.null' and detail is null and actor_id is null"); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}
