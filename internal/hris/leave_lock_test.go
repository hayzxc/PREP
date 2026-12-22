package hris_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestCreateLeave_LocksAdminApproverBeforeRequester(t *testing.T) {
	e := setupLeave(t)
	req := apitest.NewRequest(t, http.MethodPost, "/hris/leaves", leaveBody("sick", "2027-03-02", "2027-03-02", &e.admin.ID), testdb.SessionCookie(t, e.pool, e.staffOps.ID))
	tx, pid := e.begin(t)
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update", e.admin.ID); err != nil {
		t.Fatalf("lock admin: %v", err)
	}
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.router.ServeHTTP(rec, req)
	}()
	for testdb.Count(t, e.pool, blockedSessions, pid) == 0 {
		select {
		case <-done:
			t.Fatalf("submission did not wait for the admin: %d", rec.Code)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update nowait", e.staffOps.ID); err != nil {
		t.Errorf("submission holds the requester while waiting for the admin: %v", err)
		if err := tx.Rollback(t.Context()); err != nil {
			t.Fatalf("rollback: %v", err)
		}
	} else if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	<-done
	apitest.RequireStatus(t, rec, http.StatusCreated)
}
