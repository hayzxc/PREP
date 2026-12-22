package chat_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestCreateDM_LocksAdminBeforeOtherUsers(t *testing.T) {
	e := setup(t)
	div := testdb.CreateDivision(t, e.pool, "Operasional")
	staff := testdb.CreateUser(t, e.pool, contract.RoleStaff, &div)
	admin := testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	for bytes.Compare(admin.ID[:], staff.ID[:]) < 0 {
		admin = testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	}
	req := apitest.NewRequest(t, http.MethodPost, "/conversations", map[string]any{"type": "dm", "user_id": admin.ID}, testdb.SessionCookie(t, e.pool, staff.ID))

	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	var pid int
	if err := tx.QueryRow(t.Context(), "select pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatalf("backend pid: %v", err)
	}
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for no key update", admin.ID); err != nil {
		t.Fatalf("lock admin: %v", err)
	}

	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.router.ServeHTTP(rec, req)
	}()
	for testdb.Count(t, e.pool, "select count(*) from pg_stat_activity where $1::int = any(pg_blocking_pids(pid))", pid) == 0 {
		select {
		case <-done:
			if err := tx.Rollback(t.Context()); err != nil {
				t.Errorf("rollback: %v", err)
			}
			t.Fatalf("DM creation did not wait for the admin: %d", rec.Code)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for no key update nowait", staff.ID); err != nil {
		t.Errorf("DM creation holds the staff member while waiting for the admin: %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	<-done
	apitest.RequireStatus(t, rec, http.StatusCreated)
}
