package org_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type spyMutations struct {
	changes []contract.DivisionChange
	err     error
}

func (s *spyMutations) RecordDivisionChange(_ context.Context, tx pgx.Tx, change contract.DivisionChange) error {
	if tx == nil {
		return errors.New("transaction is required")
	}
	s.changes = append(s.changes, change)
	return s.err
}

func requireChange(t *testing.T, got contract.DivisionChange, user, actor uuid.UUID, from, to *uuid.UUID) {
	t.Helper()
	same := func(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	if got.UserID != user || got.ActorID != actor || !same(got.FromDivisionID, from) || !same(got.ToDivisionID, to) {
		t.Fatalf("change = %+v, want user %s from %v to %v by %s", got, user, from, to, actor)
	}
}

func TestUpdateUser_DivisionChangeRecordsMutation(t *testing.T) {
	e := setup(t)
	other := testdb.CreateDivision(t, e.pool, "Gudang")
	path := "/users/" + e.staff.ID.String()

	for _, body := range []map[string]any{{"name": "Nama Baru"}, {"division_id": e.division}, {"role": "head"}, {"is_active": true}} {
		apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, path, body), http.StatusOK)
	}
	if len(e.mutations.changes) != 0 {
		t.Fatalf("mutations without a division change: %+v", e.mutations.changes)
	}

	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"division_id": other}), http.StatusOK)
	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "admin", "division_id": nil}), http.StatusOK)
	if len(e.mutations.changes) != 2 {
		t.Fatalf("mutations = %+v, want 2", e.mutations.changes)
	}
	requireChange(t, e.mutations.changes[0], e.staff.ID, e.admin.ID, &e.division, &other)
	requireChange(t, e.mutations.changes[1], e.staff.ID, e.admin.ID, &other, nil)
}

func TestUpdateUser_FailedMutationUndoesChange(t *testing.T) {
	e := setup(t)
	other := testdb.CreateDivision(t, e.pool, "Gudang")
	e.mutations.err = errors.New("hris unavailable")
	rec := e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"name": "Nama Baru", "division_id": other})
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
	if n := testdb.Count(t, e.pool, "select count(*) from users where id = $1 and division_id = $2 and name <> 'Nama Baru'", e.staff.ID, e.division); n != 1 {
		t.Fatal("user changed although the mutation was not recorded")
	}
	if len(e.channels.announced) != 0 {
		t.Fatalf("failed change announced: %+v", e.channels.announced)
	}
}
