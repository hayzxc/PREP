package org_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/auth/password"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type channelCall struct {
	userID     uuid.UUID
	divisionID *uuid.UUID
	name       string
	inTx       bool
}

type announceCall struct {
	conversations []uuid.UUID
	alsoNotify    []uuid.UUID
}

type spyChannels struct {
	mu        sync.Mutex
	ensured   []channelCall
	synced    []channelCall
	announced []announceCall
	channelID uuid.UUID
	changed   []uuid.UUID
	syncErr   error
}

func newSpyChannels() *spyChannels {
	return &spyChannels{channelID: uuid.New(), changed: []uuid.UUID{uuid.New(), uuid.New()}}
}

func (s *spyChannels) EnsureChannel(_ context.Context, tx pgx.Tx, divisionID uuid.UUID, name string) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensured = append(s.ensured, channelCall{divisionID: &divisionID, name: name, inTx: tx != nil})
	return s.channelID, nil
}

func (s *spyChannels) SyncMember(_ context.Context, tx pgx.Tx, userID uuid.UUID, divisionID *uuid.UUID) ([]uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.synced = append(s.synced, channelCall{userID: userID, divisionID: divisionID, inTx: tx != nil})
	if s.syncErr != nil {
		return nil, s.syncErr
	}
	return s.changed, nil
}

func (s *spyChannels) AnnounceChanged(_ context.Context, conversationIDs, alsoNotify []uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.announced = append(s.announced, announceCall{conversations: conversationIDs, alsoNotify: alsoNotify})
}

type spyPublisher struct {
	contract.StubPublisher
	mu           sync.Mutex
	disconnected []uuid.UUID
}

func (p *spyPublisher) Disconnect(userID uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.disconnected = append(p.disconnected, userID)
}

type env struct {
	pool      *pgxpool.Pool
	router    http.Handler
	svc       *org.Service
	channels  *spyChannels
	mutations *spyMutations
	approvals *spyReassigner
	publisher *spyPublisher
	division  uuid.UUID
	admin     contract.Actor
	head      contract.Actor
	staff     contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, channels: newSpyChannels(), mutations: &spyMutations{}, approvals: &spyReassigner{}, publisher: &spyPublisher{}}
	auditSvc := audit.NewService(pool)
	authSvc := auth.NewService(pool, auditSvc)
	e.svc = org.NewService(pool, e.channels, e.mutations, e.approvals, e.publisher, auditSvc)

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	org.NewHandler(e.svc).Routes(r)
	e.router = r

	e.division = testdb.CreateDivision(t, pool, "Operasional")
	e.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.head = testdb.CreateUser(t, pool, contract.RoleHead, &e.division)
	e.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &e.division)
	return e
}

func (e *env) as(t *testing.T, actor contract.Actor) *http.Cookie {
	t.Helper()
	return testdb.SessionCookie(t, e.pool, actor.ID)
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, e.as(t, actor))
}

func TestAccountAndDivisionManagement_StaffAndHeadForbidden(t *testing.T) {
	e := setup(t)
	target := testdb.CreateUser(t, e.pool, contract.RoleStaff, &e.division)
	newUser := map[string]any{"name": "Baru", "email": "baru@kantor.test", "password": "rahasia-123", "role": "staff", "division_id": e.division}

	hr := testdb.CreateUser(t, e.pool, contract.RoleHR, &e.division)
	for _, actor := range []contract.Actor{e.head, e.staff, hr} {
		t.Run(actor.Role, func(t *testing.T) {
			requests := []struct {
				method, path string
				body         any
			}{
				{http.MethodPost, "/divisions", map[string]string{"name": "Divisi Liar"}},
				{http.MethodPatch, "/divisions/" + e.division.String(), map[string]string{"name": "Ganti"}},
				{http.MethodPost, "/users", newUser},
				{http.MethodPatch, "/users/" + target.ID.String(), map[string]any{"name": "Ganti"}},
				{http.MethodPatch, "/users/" + target.ID.String(), map[string]any{"is_active": false}},
				{http.MethodPatch, "/users/" + actor.ID.String(), map[string]any{"role": "admin", "division_id": nil}},
				{http.MethodPatch, "/users/" + uuid.NewString(), map[string]any{"name": "X"}},
			}
			for _, rq := range requests {
				rec := e.do(t, actor, rq.method, rq.path, rq.body)
				apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
			}
		})
	}

	if n := testdb.Count(t, e.pool, "select count(*) from divisions"); n != 1 {
		t.Fatalf("divisions = %d, want 1", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from users where email = 'baru@kantor.test' or name = 'Ganti' or role = 'admin' and id <> $1", e.admin.ID); n != 0 {
		t.Fatalf("forbidden requests changed users: %d rows", n)
	}
	if len(e.channels.ensured) != 0 || len(e.channels.synced) != 0 {
		t.Fatal("forbidden requests touched division channels")
	}
}

func TestRequiresSession(t *testing.T) {
	e := setup(t)
	for _, path := range []string{"/divisions", "/users"} {
		apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, path, nil), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestCreateDivision_AdminCreatesWithChannel(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.admin, http.MethodPost, "/divisions", map[string]string{"name": "  Keuangan "})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	div := apitest.Decode[org.Division](t, rec)
	if div.Name != "Keuangan" || div.ID == uuid.Nil {
		t.Fatalf("division = %+v", div)
	}
	if len(e.channels.ensured) != 1 || *e.channels.ensured[0].divisionID != div.ID || e.channels.ensured[0].name != "Keuangan" || !e.channels.ensured[0].inTx {
		t.Fatalf("EnsureChannel calls = %+v", e.channels.ensured)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = $2 and actor_id = $3", org.ActionDivisionCreated, div.ID.String(), e.admin.ID); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}

	list := e.do(t, e.staff, http.MethodGet, "/divisions", nil)
	apitest.RequireStatus(t, list, http.StatusOK)
	if got := apitest.Decode[struct{ Items []org.Division }](t, list); len(got.Items) != 2 {
		t.Fatalf("divisions = %+v", got.Items)
	}
}

func TestCreateDivision_ValidationError(t *testing.T) {
	e := setup(t)
	for _, body := range []any{
		map[string]string{"name": "   "},
		map[string]string{"name": strings.Repeat("a", 101)},
		map[string]string{"name": "Operasional"},
		`{"name":"X","channel":true}`,
		`{"name":`,
	} {
		apitest.RequireError(t, e.do(t, e.admin, http.MethodPost, "/divisions", body), http.StatusBadRequest, "validation_error")
	}
	if len(e.channels.ensured) != 0 {
		t.Fatal("rejected request ensured a channel")
	}
}

func TestRenameDivision(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.admin, http.MethodPatch, "/divisions/"+e.division.String(), map[string]string{"name": "Operasi"})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[org.Division](t, rec); got.Name != "Operasi" || got.ID != e.division {
		t.Fatalf("division = %+v", got)
	}
	if len(e.channels.ensured) != 1 || e.channels.ensured[0].name != "Operasi" {
		t.Fatalf("EnsureChannel calls = %+v", e.channels.ensured)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and detail->>'from' = 'Operasional'", org.ActionDivisionRenamed); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}

	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, "/divisions/"+uuid.NewString(), map[string]string{"name": "X"}), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, "/divisions/bukan-uuid", map[string]string{"name": "X"}), http.StatusNotFound, "not_found")
}

func TestCreateUser_AdminCreatesAccount(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.admin, http.MethodPost, "/users", map[string]any{
		"name": "Rina", "email": "Rina@Kantor.test", "password": "rahasia-123", "role": "head", "division_id": e.division,
	})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "rahasia") {
		t.Fatalf("response leaks password: %s", rec.Body.String())
	}
	user := apitest.Decode[org.User](t, rec)
	if user.Email != "rina@kantor.test" || user.Role != contract.RoleHead || user.DivisionID == nil || *user.DivisionID != e.division || !user.IsActive {
		t.Fatalf("user = %+v", user)
	}

	var hash string
	if err := e.pool.QueryRow(t.Context(), "select password_hash from users where id = $1", user.ID).Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if ok, err := password.Verify("rahasia-123", hash); err != nil || !ok {
		t.Fatalf("stored hash does not verify: %v %v", ok, err)
	}
	if len(e.channels.synced) != 1 || e.channels.synced[0].userID != user.ID || *e.channels.synced[0].divisionID != e.division || !e.channels.synced[0].inTx {
		t.Fatalf("SyncMember calls = %+v", e.channels.synced)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = $2 and detail->>'role' = 'head'", org.ActionUserCreated, user.ID.String()); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where detail::text like '%rahasia%'"); n != 0 {
		t.Fatal("password written to audit log")
	}

	hrRec := e.do(t, e.admin, http.MethodPost, "/users", map[string]any{
		"name": "Sari", "email": "Sari@Kantor.test", "password": "rahasia-123", "role": "hr", "division_id": e.division,
	})
	apitest.RequireStatus(t, hrRec, http.StatusCreated)
	hrUser := apitest.Decode[org.User](t, hrRec)
	if hrUser.Email != "sari@kantor.test" || hrUser.Role != contract.RoleHR || hrUser.DivisionID == nil || *hrUser.DivisionID != e.division {
		t.Fatalf("hr user = %+v", hrUser)
	}
	if len(e.channels.synced) != 2 || e.channels.synced[1].userID != hrUser.ID || *e.channels.synced[1].divisionID != e.division {
		t.Fatalf("SyncMember calls = %+v", e.channels.synced)
	}
}

func TestCreateUser_ValidationError(t *testing.T) {
	e := setup(t)
	other := testdb.CreateUser(t, e.pool, contract.RoleStaff, &e.division)
	var existingEmail string
	if err := e.pool.QueryRow(t.Context(), "select email from users where id = $1", other.ID).Scan(&existingEmail); err != nil {
		t.Fatalf("read email: %v", err)
	}
	base := func(changes map[string]any) map[string]any {
		body := map[string]any{"name": "Andi", "email": "andi@kantor.test", "password": "rahasia-123", "role": "staff", "division_id": e.division}
		for k, v := range changes {
			if v == nil {
				delete(body, k)
				continue
			}
			body[k] = v
		}
		return body
	}
	cases := map[string]any{
		"hr without division":    base(map[string]any{"role": "hr", "division_id": nil}),
		"head without division":  base(map[string]any{"role": "head", "division_id": nil}),
		"staff without division": base(map[string]any{"division_id": nil}),
		"staff null division":    `{"name":"Andi","email":"andi@kantor.test","password":"rahasia-123","role":"staff","division_id":null}`,
		"admin with division":    base(map[string]any{"role": "admin"}),
		"unknown division":       base(map[string]any{"division_id": uuid.New()}),
		"bad role":               base(map[string]any{"role": "owner"}),
		"empty name":             base(map[string]any{"name": " "}),
		"bad email":              base(map[string]any{"email": "andi"}),
		"display name email":     base(map[string]any{"email": "Andi <andi@kantor.test>"}),
		"short password":         base(map[string]any{"password": "1234567"}),
		"duplicate email":        base(map[string]any{"email": strings.ToUpper(existingEmail)}),
		"unknown field":          `{"name":"Andi","email":"andi@kantor.test","password":"rahasia-123","role":"staff","division_id":"` + e.division.String() + `","is_admin":true}`,
		"bad division id":        base(map[string]any{"division_id": "bukan-uuid"}),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, e.do(t, e.admin, http.MethodPost, "/users", body), http.StatusBadRequest, "validation_error")
		})
	}
	if n := testdb.Count(t, e.pool, "select count(*) from users where email = 'andi@kantor.test'"); n != 0 {
		t.Fatal("invalid request created a user")
	}
	if len(e.channels.synced) != 0 {
		t.Fatal("invalid request synced channel membership")
	}
}

func TestUpdateUser_DeactivateRevokesSessions(t *testing.T) {
	e := setup(t)
	first := e.as(t, e.staff)
	second := e.as(t, e.staff)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/divisions", nil, first), http.StatusOK)

	rec := e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"is_active": false})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[org.User](t, rec); got.IsActive {
		t.Fatalf("user still active: %+v", got)
	}

	if n := testdb.Count(t, e.pool, "select count(*) from sessions where user_id = $1 and revoked_at is null", e.staff.ID); n != 0 {
		t.Fatalf("active sessions = %d, want 0", n)
	}
	for _, c := range []*http.Cookie{first, second} {
		apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/divisions", nil, c), http.StatusUnauthorized, "unauthenticated")
	}
	if len(e.publisher.disconnected) != 1 || e.publisher.disconnected[0] != e.staff.ID {
		t.Fatalf("Disconnect calls = %v", e.publisher.disconnected)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = $2", org.ActionUserDeactivated, e.staff.ID.String()); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}

	rec = e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"is_active": true})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1", org.ActionUserActivated); n != 1 {
		t.Fatalf("activation audit rows = %d, want 1", n)
	}
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/divisions", nil, first), http.StatusUnauthorized, "unauthenticated")
}

func TestUpdateUser_RoleAndDivisionChange(t *testing.T) {
	e := setup(t)
	other := testdb.CreateDivision(t, e.pool, "Gudang")

	rec := e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"role": "head", "division_id": other, "name": "Staff Naik"})
	apitest.RequireStatus(t, rec, http.StatusOK)
	got := apitest.Decode[org.User](t, rec)
	if got.Role != contract.RoleHead || got.DivisionID == nil || *got.DivisionID != other || got.Name != "Staff Naik" {
		t.Fatalf("user = %+v", got)
	}
	if len(e.channels.synced) != 1 || *e.channels.synced[0].divisionID != other || !e.channels.synced[0].inTx {
		t.Fatalf("SyncMember calls = %+v", e.channels.synced)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and detail->>'from' = 'staff' and detail->>'to' = 'head'", org.ActionUserRoleChanged); n != 1 {
		t.Fatalf("role audit rows = %d, want 1", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and detail ? 'division_id' and detail ? 'name'", org.ActionUserUpdated); n != 1 {
		t.Fatalf("update audit rows = %d, want 1", n)
	}

	rec = e.do(t, e.admin, http.MethodPatch, "/users/"+e.staff.ID.String(), map[string]any{"name": "Hanya Nama"})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if len(e.channels.synced) != 1 {
		t.Fatal("name change synced channel membership")
	}
}

func TestUpdateUser_RoleConsistency(t *testing.T) {
	e := setup(t)
	path := "/users/" + e.staff.ID.String()

	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "admin"}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"division_id": nil}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"division_id": uuid.New()}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "boss"}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": nil}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"name": nil}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"is_active": nil}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"email": "x@y.test"}), http.StatusBadRequest, "validation_error")
	if len(e.channels.synced) != 0 {
		t.Fatal("rejected request synced channel membership")
	}

	rec := e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "admin", "division_id": nil})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[org.User](t, rec); got.Role != contract.RoleAdmin || got.DivisionID != nil {
		t.Fatalf("user = %+v", got)
	}
	if len(e.channels.synced) != 1 || e.channels.synced[0].divisionID != nil {
		t.Fatalf("SyncMember calls = %+v", e.channels.synced)
	}

	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "staff"}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "hr"}), http.StatusBadRequest, "validation_error")

	hrRec := e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "hr", "division_id": e.division})
	apitest.RequireStatus(t, hrRec, http.StatusOK)
	if got := apitest.Decode[org.User](t, hrRec); got.Role != contract.RoleHR || got.DivisionID == nil || *got.DivisionID != e.division {
		t.Fatalf("hr user = %+v", got)
	}
}

func TestUpdateUser_AdminCannotDemoteOrDeactivateSelf(t *testing.T) {
	e := setup(t)
	path := "/users/" + e.admin.ID.String()
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"is_active": false}), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"role": "head", "division_id": e.division}), http.StatusForbidden, "forbidden")
	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, path, map[string]any{"name": "Admin Baru"}), http.StatusOK)
}

func TestUpdateUser_NotFound(t *testing.T) {
	e := setup(t)
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPatch, "/users/"+uuid.NewString(), map[string]any{"name": "X"}), http.StatusNotFound, "not_found")
}

func TestListUsers_DirectoryForAllUsers(t *testing.T) {
	e := setup(t)
	other := testdb.CreateDivision(t, e.pool, "Gudang")
	testdb.CreateUser(t, e.pool, contract.RoleStaff, &other)

	rec := e.do(t, e.staff, http.MethodGet, "/users", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	body := rec.Body.String()
	for _, leaked := range []string{"password", "email", "created_at", "@test.local"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("directory leaks %q: %s", leaked, body)
		}
	}
	list := apitest.Decode[struct{ Items []org.User }](t, rec)
	if len(list.Items) != 4 {
		t.Fatalf("users = %d, want 4", len(list.Items))
	}

	filtered := apitest.Decode[struct{ Items []org.User }](t, e.do(t, e.head, http.MethodGet, "/users?division_id="+other.String(), nil))
	if len(filtered.Items) != 1 || *filtered.Items[0].DivisionID != other {
		t.Fatalf("filtered = %+v", filtered.Items)
	}
	apitest.RequireError(t, e.do(t, e.head, http.MethodGet, "/users?division_id=xyz", nil), http.StatusBadRequest, "validation_error")

	admin := e.do(t, e.admin, http.MethodGet, "/users", nil)
	apitest.RequireStatus(t, admin, http.StatusOK)
	if strings.Contains(admin.Body.String(), "password") {
		t.Fatalf("admin listing leaks password: %s", admin.Body.String())
	}
	for _, u := range apitest.Decode[struct{ Items []org.User }](t, admin).Items {
		if u.Email == "" || u.CreatedAt == nil {
			t.Fatalf("admin listing misses account fields: %+v", u)
		}
	}
}

func TestCreateAdmin_OnlyWhenNoActiveAdmin(t *testing.T) {
	pool := testdb.New(t)
	channels := newSpyChannels()
	svc := org.NewService(pool, channels, contract.StubEmployeeMutations{}, contract.StubApprovalReassigner{}, contract.StubPublisher{}, audit.NewService(pool))

	admin, err := svc.CreateAdmin(t.Context(), "Admin", "Admin@Kantor.test", "rahasia-admin")
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	if admin.Role != contract.RoleAdmin || admin.DivisionID != nil || admin.Email != "admin@kantor.test" {
		t.Fatalf("admin = %+v", admin)
	}
	if n := testdb.Count(t, pool, "select count(*) from audit_logs where action = $1 and actor_id is null", org.ActionUserCreated); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
	if _, err := svc.CreateAdmin(t.Context(), "Admin 2", "admin2@kantor.test", "rahasia-admin"); err == nil {
		t.Fatal("second CreateAdmin succeeded")
	}
	if _, err := svc.CreateAdmin(t.Context(), "Admin 3", "admin3@kantor.test", "pendek"); err == nil {
		t.Fatal("short password accepted")
	}
}
