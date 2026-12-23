package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestLogin_RejectedWhenDeactivatedMeanwhile(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	req := apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": "budi@kantor.test", "password": goodPhrase})

	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	var pid int
	if err := tx.QueryRow(t.Context(), "select pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatalf("backend pid: %v", err)
	}
	if _, err := tx.Exec(t.Context(), "update users set is_active = false where id = $1", user.ID); err != nil {
		t.Fatalf("deactivate: %v", err)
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
			t.Fatalf("login did not wait for the deactivation: %d", rec.Code)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	<-done

	apitest.RequireError(t, rec, http.StatusUnauthorized, "unauthenticated")
	if len(rec.Header().Values("Set-Cookie")) != 0 {
		t.Error("rejected login set a cookie")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from sessions where user_id = $1", user.ID); n != 0 {
		t.Errorf("sessions = %d, want 0", n)
	}
}

func (e env) begin(t *testing.T) pgx.Tx {
	t.Helper()
	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.WithoutCancel(t.Context())); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	})
	return tx
}

func waitBlocked(t *testing.T, e env, want int) {
	t.Helper()
	const waiting = `select count(*) from pg_stat_activity
		where datname = current_database() and wait_event_type = 'Lock' and query like '%password_hash%'`
	deadline := time.Now().Add(15 * time.Second)
	for testdb.Count(t, e.pool, waiting) < want {
		if time.Now().After(deadline) {
			t.Fatalf("%d requests never waited for the user lock", want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
