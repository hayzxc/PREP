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

type spyReassigner struct {
	calls     [][2]uuid.UUID
	announced int
	err       error
}

func (s *spyReassigner) ReassignTx(_ context.Context, tx pgx.Tx, userID, actorID uuid.UUID) ([]contract.ReassignedApproval, error) {
	if tx == nil {
		return nil, errors.New("transaction is required")
	}
	s.calls = append(s.calls, [2]uuid.UUID{userID, actorID})
	return []contract.ReassignedApproval{{FormerApproverID: userID, ActorID: actorID}}, s.err
}

func (s *spyReassigner) AnnounceReassigned(_ context.Context, reassigned []contract.ReassignedApproval) {
	s.announced += len(reassigned)
}

func TestAPPR11_AccountChangeReassignsApprovals(t *testing.T) {
	e := setup(t)
	path := "/users/" + e.head.ID.String()
	other := testdb.CreateDivision(t, e.pool, "Gudang")
	patch := func(body map[string]any, calls int) {
		t.Helper()
		apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, path, body), http.StatusOK)
		if len(e.approvals.calls) != calls || e.approvals.announced != calls {
			t.Fatalf("after %v: calls = %d, announced = %d; want %d", body, len(e.approvals.calls), e.approvals.announced, calls)
		}
	}
	patch(map[string]any{"name": "Nama Baru", "role": "head", "division_id": e.division, "is_active": true}, 0)
	patch(map[string]any{"division_id": other}, 1)
	patch(map[string]any{"role": "staff"}, 2)
	patch(map[string]any{"is_active": false}, 3)
	for _, call := range e.approvals.calls {
		if call != [2]uuid.UUID{e.head.ID, e.admin.ID} {
			t.Fatalf("call = %v", call)
		}
	}
}

func TestAPPR11_FailedReassignmentIsNotAnnounced(t *testing.T) {
	e := setup(t)
	e.approvals.err = errors.New("approvals unavailable")
	rec := e.do(t, e.admin, http.MethodPatch, "/users/"+e.head.ID.String(), map[string]any{"is_active": false})
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
	if n := testdb.Count(t, e.pool, "select count(*) from users where id = $1 and is_active", e.head.ID); n != 1 {
		t.Fatal("account was deactivated although the reassignment failed")
	}
	if e.approvals.announced != 0 || len(e.publisher.disconnected) != 0 {
		t.Fatal("failed change was announced")
	}
}
