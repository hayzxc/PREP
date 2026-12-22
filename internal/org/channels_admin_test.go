package org_test

import (
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func requireAnnounced(t *testing.T, s *spyChannels, want announceCall) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.announced) != 1 {
		t.Fatalf("AnnounceChanged calls = %+v, want exactly one", s.announced)
	}
	got := s.announced[0]
	if !slices.Equal(got.conversations, want.conversations) || !slices.Equal(got.alsoNotify, want.alsoNotify) {
		t.Fatalf("AnnounceChanged = %+v, want %+v", got, want)
	}
}

func TestCreateUser_AnnouncesChangedChannelsAfterCommit(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.admin, http.MethodPost, "/users", map[string]any{
		"name": "Dewi", "email": "dewi@kantor.test", "password": "rahasia-123", "role": "staff", "division_id": e.division,
	})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	user := apitest.Decode[org.User](t, rec)
	requireAnnounced(t, e.channels, announceCall{conversations: e.channels.changed, alsoNotify: []uuid.UUID{user.ID}})
}

func TestUpdateUser_DivisionOrRoleChangeAnnouncesToMovedUser(t *testing.T) {
	e := setup(t)
	other := testdb.CreateDivision(t, e.pool, "Gudang")

	rec := e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"division_id": other})
	apitest.RequireStatus(t, rec, http.StatusOK)
	requireAnnounced(t, e.channels, announceCall{conversations: e.channels.changed, alsoNotify: []uuid.UUID{e.staff.ID}})

	e.channels.announced = nil
	rec = e.do(t, e.admin, http.MethodPatch, "/users/"+e.head.ID.String(), map[string]any{"role": "admin", "division_id": nil})
	apitest.RequireStatus(t, rec, http.StatusOK)
	requireAnnounced(t, e.channels, announceCall{conversations: e.channels.changed, alsoNotify: []uuid.UUID{e.head.ID}})

	e.channels.announced = nil
	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"name": "Nama Baru"}), http.StatusOK)
	if len(e.channels.announced) != 0 {
		t.Fatalf("name-only change announced: %+v", e.channels.announced)
	}
}

func TestRenameDivision_AnnouncesChannel(t *testing.T) {
	e := setup(t)
	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, "/divisions/"+e.division.String(), map[string]string{"name": "Operasi"}), http.StatusOK)
	requireAnnounced(t, e.channels, announceCall{conversations: []uuid.UUID{e.channels.channelID}})
}

func TestChannels_NoAnnounceWhenTransactionFails(t *testing.T) {
	e := setup(t)
	e.channels.syncErr = errors.New("chat unavailable")

	rec := e.do(t, e.admin, http.MethodPost, "/users", map[string]any{
		"name": "Gagal", "email": "gagal@kantor.test", "password": "rahasia-123", "role": "staff", "division_id": e.division,
	})
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
	other := testdb.CreateDivision(t, e.pool, "Gudang")
	rec = e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"division_id": other})
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")

	e.channels.syncErr = nil
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, "/divisions/"+e.division.String(), map[string]string{"name": "Gudang"}), http.StatusBadRequest, "validation_error")

	if len(e.channels.announced) != 0 {
		t.Fatalf("failed transactions announced: %+v", e.channels.announced)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from users where email = 'gagal@kantor.test' or (id = $1 and division_id = $2)", e.staff.ID, other); n != 0 {
		t.Fatalf("failed transactions committed %d rows", n)
	}
}

func adminService(t *testing.T) (*pgxpool.Pool, *org.Service) {
	t.Helper()
	pool := testdb.New(t)
	return pool, org.NewService(pool, newSpyChannels(), contract.StubEmployeeMutations{}, contract.StubApprovalReassigner{}, contract.StubPublisher{}, audit.NewService(pool))
}

func requireForbidden(t *testing.T, err error) {
	t.Helper()
	var apiErr *platform.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden || apiErr.Code != "forbidden" {
		t.Fatalf("err = %v, want 403 forbidden", err)
	}
}

func activeAdmins(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	return testdb.Count(t, pool, "select count(*) from users where role = 'admin' and is_active")
}

func TestUpdateUser_LastActiveAdminCannotBeRemoved(t *testing.T) {
	pool, svc := adminService(t)
	div := testdb.CreateDivision(t, pool, "Umum")
	last := testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	stale := testdb.CreateUserWith(t, pool, contract.RoleAdmin, nil, testdb.UserOptions{Inactive: true})

	_, err := svc.UpdateUser(t.Context(), stale, last.ID, org.UpdateUserInput{IsActive: platform.Optional[bool]{Set: true, Value: false}})
	requireForbidden(t, err)
	_, err = svc.UpdateUser(t.Context(), stale, last.ID, org.UpdateUserInput{
		Role:       platform.Optional[string]{Set: true, Value: contract.RoleHead},
		DivisionID: platform.Optional[uuid.UUID]{Set: true, Value: div},
	})
	requireForbidden(t, err)
	if n := activeAdmins(t, pool); n != 1 {
		t.Fatalf("active admins = %d, want 1", n)
	}

	second := testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	if _, err := svc.UpdateUser(t.Context(), stale, last.ID, org.UpdateUserInput{IsActive: platform.Optional[bool]{Set: true, Value: false}}); err != nil {
		t.Fatalf("deactivate with another admin left: %v", err)
	}
	_, err = svc.UpdateUser(t.Context(), stale, second.ID, org.UpdateUserInput{IsActive: platform.Optional[bool]{Set: true, Value: false}})
	requireForbidden(t, err)
	if n := activeAdmins(t, pool); n != 1 {
		t.Fatalf("active admins = %d, want 1", n)
	}
}

func TestUpdateUser_ConcurrentAdminsCannotDeactivateEachOther(t *testing.T) {
	pool, svc := adminService(t)
	deactivate := org.UpdateUserInput{IsActive: platform.Optional[bool]{Set: true, Value: false}}

	for round := range 5 {
		if _, err := pool.Exec(t.Context(), "update users set is_active = false where role = 'admin'"); err != nil {
			t.Fatalf("reset admins: %v", err)
		}
		a := testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
		b := testdb.CreateUser(t, pool, contract.RoleAdmin, nil)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		for i, pair := range [][2]contract.Actor{{a, b}, {b, a}} {
			wg.Go(func() {
				<-start
				_, errs[i] = svc.UpdateUser(t.Context(), pair[0], pair[1].ID, deactivate)
			})
		}
		close(start)
		wg.Wait()

		if n := activeAdmins(t, pool); n != 1 {
			t.Fatalf("round %d: active admins = %d, want 1 (errors %v)", round, n, errs)
		}
		failed := 0
		for _, err := range errs {
			if err != nil {
				requireForbidden(t, err)
				failed++
			}
		}
		if failed != 1 {
			t.Fatalf("round %d: failed updates = %d, want 1 (errors %v)", round, failed, errs)
		}
	}
}
