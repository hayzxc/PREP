package org_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/platform/testdb"
)

func TestRenameDivision_LocksActorBeforeDivision(t *testing.T) {
	e := setup(t)
	done := make(chan error, 1)
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update", e.admin.ID); err != nil {
			return err
		}
		go func() {
			_, err := e.svc.RenameDivision(t.Context(), e.admin, e.division, "Nama Baru")
			done <- err
		}()
		pid := int64(tx.Conn().PgConn().PID())
		deadline := time.Now().Add(5 * time.Second)
		for testdb.Count(t, e.pool, "select count(*) from pg_stat_activity where $1::int = any(pg_blocking_pids(pid))", pid) == 0 {
			if time.Now().After(deadline) {
				t.Error("rename did not wait for the actor")
				return nil
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, err := tx.Exec(t.Context(), "select 1 from divisions where id = $1 for update nowait", e.division)
		return err
	})
	if err != nil {
		t.Errorf("rename holds the division while waiting for the actor: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("rename: %v", err)
	}
}
