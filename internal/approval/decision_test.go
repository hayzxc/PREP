package approval_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/approval"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/testdb"
)

const blockedSessions = `
with recursive waiting(pid) as (
	select $1::int
	union
	select a.pid from pg_stat_activity a join waiting w on w.pid = any(pg_blocking_pids(a.pid))
)
select count(*) - 1 from waiting`

func (e *env) hold(t *testing.T, sql string, args ...any) pgx.Tx {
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
	if _, err := tx.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return tx
}

func (e *env) waitBlocked(t *testing.T, tx pgx.Tx, sessions int) {
	t.Helper()
	pid := int64(tx.Conn().PgConn().PID())
	deadline := time.Now().Add(5 * time.Second)
	for testdb.Count(t, e.pool, blockedSessions, pid) < sessions {
		if time.Now().After(deadline) {
			t.Errorf("fewer than %d sessions waited for the lock", sessions)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func commit(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestAPPR06_DecisionAgainstCancellationKeepsOne(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	tx := e.hold(t, "select 1 from approvals where id = $1 for update", a.ID)
	var decideErr, cancelErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		_, decideErr = e.svc.Decide(t.Context(), e.head, a.ID, approval.DecisionInput{Status: approval.StatusApproved})
	})
	wg.Go(func() {
		_, cancelErr = e.svc.Cancel(t.Context(), e.staff, a.ID)
	})
	e.waitBlocked(t, tx, 2)
	commit(t, tx)
	wg.Wait()

	want, loser := approval.StatusApproved, cancelErr
	if decideErr != nil {
		want, loser = approval.StatusCancelled, decideErr
	}
	if (decideErr == nil) == (cancelErr == nil) || !errors.Is(loser, platform.ErrInvalidTransition) {
		t.Fatalf("decide err = %v, cancel err = %v; want one invalid_transition", decideErr, cancelErr)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from approvals where id = $1 and status = $2", a.ID, want); n != 1 {
		t.Fatalf("status is not %s", want)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from approval_history where approval_id = $1", a.ID); n != 2 {
		t.Fatalf("history entries = %d, want 2", n)
	}
}

func TestAPPR04_ApproverAccountRecheckedDuringDecision(t *testing.T) {
	for name, tc := range map[string]struct {
		change string
		want   error
	}{
		"demoted":     {"update users set role = 'staff' where id = $1", platform.ErrNotFound},
		"deactivated": {"update users set is_active = false where id = $1", platform.ErrUnauthenticated},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			a := e.submit(t, e.staff, &e.head)
			tx := e.hold(t, tc.change, e.head.ID)
			done := make(chan error, 1)
			go func() {
				_, err := e.svc.Decide(t.Context(), e.head, a.ID, approval.DecisionInput{Status: approval.StatusApproved})
				done <- err
			}()
			e.waitBlocked(t, tx, 1)
			commit(t, tx)
			if err := <-done; !errors.Is(err, tc.want) {
				t.Errorf("Decide err = %v, want %v", err, tc.want)
			}
			if n := testdb.Count(t, e.pool, "select count(*) from approvals where id = $1 and status = 'pending'", a.ID); n != 1 {
				t.Error("approval is no longer pending")
			}
		})
	}
}

func TestDecide_LocksAdminsBeforeOtherUsers(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.head, nil)
	tx := e.hold(t, "select id from users where role = 'admin' and is_active order by id for update")
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.Decide(t.Context(), e.admin, a.ID, approval.DecisionInput{Status: approval.StatusApproved})
		done <- err
	}()
	e.waitBlocked(t, tx, 1)
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update nowait", e.head.ID); err != nil {
		t.Fatalf("Decide holds the requester while waiting for the admin: %v", err)
	}
	commit(t, tx)
	if err := <-done; err != nil {
		t.Fatalf("Decide: %v", err)
	}
}

func TestDecide_WaitsForEveryAdminBeforeLockingRequester(t *testing.T) {
	e := setup(t)
	other := testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	a := e.submit(t, e.head, nil)
	tx := e.hold(t, "select 1 from users where id = $1 for update", other.ID)
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.Decide(t.Context(), e.admin, a.ID, approval.DecisionInput{Status: approval.StatusApproved})
		done <- err
	}()
	e.waitBlocked(t, tx, 1)
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update nowait", e.head.ID); err != nil {
		t.Fatalf("Decide holds the requester while waiting for another admin: %v", err)
	}
	commit(t, tx)
	if err := <-done; err != nil {
		t.Fatalf("Decide: %v", err)
	}
}

func TestAPPR11_CancelLocksUsersBeforeApproval(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	for name, userID := range map[string]any{"admin": e.admin2.ID, "approver": e.head.ID} {
		tx := e.hold(t, "select 1 from users where id = $1 for update", userID)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			_, err := e.svc.Cancel(ctx, e.staff, a.ID)
			done <- err
		}()
		e.waitBlocked(t, tx, 1)
		if _, err := tx.Exec(t.Context(), "select 1 from approvals where id = $1 for update nowait", a.ID); err != nil {
			t.Errorf("Cancel holds the approval while waiting for the %s: %v", name, err)
		}
		cancel()
		if err := <-done; err == nil {
			t.Fatalf("Cancel did not wait for the %s", name)
		}
		if err := tx.Rollback(t.Context()); err != nil {
			t.Fatalf("rollback: %v", err)
		}
	}
	if _, err := e.svc.Cancel(t.Context(), e.staff, a.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
}
