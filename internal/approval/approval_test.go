package approval_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/approval"
	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type published struct {
	users []uuid.UUID
	kind  string
}

type fakePublisher struct {
	contract.StubPublisher
	mu     sync.Mutex
	events []published
}

func (p *fakePublisher) ToUsers(_ context.Context, userIDs []uuid.UUID, eventType string, _ any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, published{users: slices.Clone(userIDs), kind: eventType})
}

func (p *fakePublisher) received(userID uuid.UUID, kind string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.events, func(e published) bool {
		return e.kind == kind && slices.Contains(e.users, userID)
	})
}

type env struct {
	pool      *pgxpool.Pool
	router    http.Handler
	svc       *approval.Service
	pub       *fakePublisher
	admin     contract.Actor
	admin2    contract.Actor
	head      contract.Actor
	otherHead contract.Actor
	staff     contract.Actor
	staff2    contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, pub: &fakePublisher{}}
	authSvc := auth.NewService(pool, audit.NewService(pool))
	e.svc = approval.NewService(pool, e.pub, notify.NewService(pool))
	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	approval.NewHandler(e.svc).Routes(r)
	e.router = r

	division := testdb.CreateDivision(t, pool, "Operasional")
	other := testdb.CreateDivision(t, pool, "Pemasaran")
	e.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.admin2 = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.head = testdb.CreateUser(t, pool, contract.RoleHead, &division)
	e.otherHead = testdb.CreateUser(t, pool, contract.RoleHead, &other)
	e.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &division)
	e.staff2 = testdb.CreateUser(t, pool, contract.RoleStaff, &division)
	return e
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, testdb.SessionCookie(t, e.pool, actor.ID))
}

func (e *env) submit(t *testing.T, requester contract.Actor, approver *contract.Actor) approval.Approval {
	t.Helper()
	body := map[string]any{"title": "Pembelian laptop", "description": "Untuk staff baru"}
	if approver != nil {
		body["approver_id"] = approver.ID
	}
	rec := e.do(t, requester, http.MethodPost, "/approvals", body)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[approval.Approval](t, rec)
}

func (e *env) decide(t *testing.T, actor contract.Actor, id uuid.UUID, status, note string) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{"status": status}
	if note != "" {
		body["note"] = note
	}
	return e.do(t, actor, http.MethodPost, "/approvals/"+id.String()+"/decision", body)
}

func (e *env) cancel(t *testing.T, actor contract.Actor, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(t, actor, http.MethodPost, "/approvals/"+id.String()+"/cancel", nil)
}

func (e *env) listIDs(t *testing.T, actor contract.Actor, scope string) []uuid.UUID {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/approvals?scope="+scope, nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	var ids []uuid.UUID
	for _, item := range apitest.Decode[approval.Page](t, rec).Items {
		ids = append(ids, item.ID)
	}
	return ids
}

func (e *env) notified(t *testing.T, userID uuid.UUID, kind string, id uuid.UUID) bool {
	t.Helper()
	return testdb.Count(t, e.pool,
		"select count(*) from notifications where user_id = $1 and type = $2 and payload->>'approval_id' = $3",
		userID, kind, id.String()) == 1
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestAPPR01_StaffPicksActiveHeadOrAdmin(t *testing.T) {
	e := setup(t)
	for _, approver := range []contract.Actor{e.head, e.otherHead, e.admin} {
		a := e.submit(t, e.staff, &approver)
		if a.Status != approval.StatusPending || a.ApproverID == nil || *a.ApproverID != approver.ID || a.SubjectType != approval.SubjectGeneral {
			t.Fatalf("unexpected approval %+v", a)
		}
		if !slices.Contains(e.listIDs(t, approver, "inbox"), a.ID) {
			t.Fatal("approval is missing from the approver inbox")
		}
	}

	inactive := testdb.CreateUserWith(t, e.pool, contract.RoleAdmin, nil, testdb.UserOptions{Inactive: true})
	for name, approverID := range map[string]any{
		"missing":  nil,
		"self":     e.staff.ID,
		"staff":    e.staff2.ID,
		"inactive": inactive.ID,
		"unknown":  uuid.New(),
	} {
		t.Run(name, func(t *testing.T) {
			rec := e.do(t, e.staff, http.MethodPost, "/approvals", map[string]any{"title": "x", "approver_id": approverID})
			apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
		})
	}
}

func TestAPPR02_HeadRequestGoesToAnyAdmin(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.head, nil)
	for _, admin := range []contract.Actor{e.admin, e.admin2} {
		if !slices.Contains(e.listIDs(t, admin, "inbox"), a.ID) || !e.notified(t, admin.ID, approval.EventRequested, a.ID) {
			t.Fatal("every active admin must receive the request")
		}
	}
	apitest.RequireError(t, e.decide(t, e.otherHead, a.ID, approval.StatusApproved, ""), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.decide(t, e.admin2, a.ID, approval.StatusApproved, ""), http.StatusOK)

	rec := e.do(t, e.head, http.MethodPost, "/approvals", map[string]any{"title": "x", "approver_id": e.otherHead.ID})
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	rec = e.do(t, e.admin, http.MethodPost, "/approvals", map[string]any{"title": "x", "approver_id": e.head.ID})
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
}

func TestAPPR03_RejectWithoutNoteRefused(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	apitest.RequireError(t, e.decide(t, e.head, a.ID, approval.StatusRejected, "  "), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.decide(t, e.head, a.ID, approval.StatusCancelled, "x"), http.StatusBadRequest, "validation_error")
	rec := e.decide(t, e.head, a.ID, approval.StatusRejected, "Anggaran habis")
	apitest.RequireStatus(t, rec, http.StatusOK)
	d := apitest.Decode[approval.Detail](t, rec)
	if d.Status != approval.StatusRejected || d.DecidedBy == nil || *d.DecidedBy != e.head.ID || d.DecidedAt == nil {
		t.Fatalf("unexpected detail %+v", d)
	}
}

func TestAPPR04_OnlyTheApproverDecides(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	apitest.RequireError(t, e.decide(t, e.staff, a.ID, approval.StatusApproved, ""), http.StatusForbidden, "forbidden")
	for _, actor := range []contract.Actor{e.staff2, e.otherHead, e.admin} {
		apitest.RequireError(t, e.decide(t, actor, a.ID, approval.StatusApproved, ""), http.StatusNotFound, "not_found")
	}

	own := e.submit(t, e.head, nil)
	e.exec(t, "update users set role = 'admin', division_id = null where id = $1", e.head.ID)
	apitest.RequireError(t, e.decide(t, e.head, own.ID, approval.StatusApproved, ""), http.StatusForbidden, "forbidden")
	if slices.Contains(e.listIDs(t, e.head, "inbox"), own.ID) {
		t.Fatal("requester sees their own request in the inbox")
	}

	e.exec(t, "update users set role = 'staff' , division_id = (select division_id from users where id = $2) where id = $1", e.head.ID, e.staff.ID)
	apitest.RequireError(t, e.decide(t, e.head, a.ID, approval.StatusApproved, ""), http.StatusNotFound, "not_found")
}

func TestAPPR05_OnlyRequesterAndApproverCanView(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	path := "/approvals/" + a.ID.String()
	for _, actor := range []contract.Actor{e.staff, e.head} {
		apitest.RequireStatus(t, e.do(t, actor, http.MethodGet, path, nil), http.StatusOK)
	}
	for _, actor := range []contract.Actor{e.staff2, e.otherHead, e.admin} {
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, path, nil), http.StatusNotFound, "not_found")
		for _, scope := range []string{"mine", "inbox", "decided"} {
			if slices.Contains(e.listIDs(t, actor, scope), a.ID) {
				t.Fatalf("%s sees a foreign approval in scope %s", actor.Role, scope)
			}
		}
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/approvals?before="+a.ID.String(), nil), http.StatusBadRequest, "validation_error")
	}
	apitest.RequireError(t, e.do(t, e.staff, http.MethodGet, "/approvals?scope=all", nil), http.StatusBadRequest, "validation_error")
}

func TestAPPR06_DecisionIsFinal(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	apitest.RequireStatus(t, e.decide(t, e.head, a.ID, approval.StatusApproved, ""), http.StatusOK)
	apitest.RequireError(t, e.decide(t, e.head, a.ID, approval.StatusRejected, "berubah pikiran"), http.StatusConflict, "invalid_transition")
	apitest.RequireError(t, e.cancel(t, e.staff, a.ID), http.StatusConflict, "invalid_transition")
	if slices.Contains(e.listIDs(t, e.head, "inbox"), a.ID) || !slices.Contains(e.listIDs(t, e.head, "decided"), a.ID) {
		t.Fatal("decided approval must move from inbox to decided")
	}
}

func TestAPPR06_ConcurrentDecisionsKeepOne(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.head, nil)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, admin := range []contract.Actor{e.admin, e.admin2} {
		wg.Go(func() {
			_, err := e.svc.Decide(t.Context(), admin, a.ID, approval.DecisionInput{Status: approval.StatusApproved})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	var ok, conflict int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, platform.ErrInvalidTransition):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("ok = %d, conflict = %d; want 1 and 1", ok, conflict)
	}
}

func TestAPPR07_HistoryShowsActorTimeStatusAndNote(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	apitest.RequireStatus(t, e.decide(t, e.head, a.ID, approval.StatusApproved, "Silakan"), http.StatusOK)
	rec := e.do(t, e.staff, http.MethodGet, "/approvals/"+a.ID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	h := apitest.Decode[approval.Detail](t, rec).History
	if len(h) != 2 {
		t.Fatalf("history = %+v, want 2 entries", h)
	}
	if h[0].ActorID != e.staff.ID || h[0].FromStatus != nil || h[0].ToStatus != approval.StatusPending || h[0].CreatedAt.IsZero() {
		t.Fatalf("unexpected first entry %+v", h[0])
	}
	if h[1].ActorID != e.head.ID || h[1].ActorName == "" || h[1].FromStatus == nil || *h[1].FromStatus != approval.StatusPending ||
		h[1].ToStatus != approval.StatusApproved || h[1].Note == nil || *h[1].Note != "Silakan" {
		t.Fatalf("unexpected second entry %+v", h[1])
	}
}

func TestAPPR08_NotifiesApproverThenRequester(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	if !e.notified(t, e.head.ID, approval.EventRequested, a.ID) || !e.pub.received(e.head.ID, approval.EventRequested) {
		t.Fatal("approver was not notified about the request")
	}
	if e.notified(t, e.staff.ID, approval.EventRequested, a.ID) || e.notified(t, e.admin.ID, approval.EventRequested, a.ID) {
		t.Fatal("request notification reached someone else")
	}
	apitest.RequireStatus(t, e.decide(t, e.head, a.ID, approval.StatusApproved, ""), http.StatusOK)
	if !e.notified(t, e.staff.ID, approval.EventUpdated, a.ID) || !e.pub.received(e.staff.ID, approval.EventUpdated) {
		t.Fatal("requester was not notified about the decision")
	}
	if e.notified(t, e.head.ID, approval.EventUpdated, a.ID) {
		t.Fatal("approver was notified about their own decision")
	}
}

func TestAPPR09_RequesterCancelsPending(t *testing.T) {
	e := setup(t)
	a := e.submit(t, e.staff, &e.head)
	apitest.RequireError(t, e.cancel(t, e.head, a.ID), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.cancel(t, e.staff2, a.ID), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.cancel(t, e.staff, a.ID), http.StatusOK)
	if !e.notified(t, e.head.ID, approval.EventUpdated, a.ID) {
		t.Fatal("approver was not notified about the cancellation")
	}
	apitest.RequireError(t, e.decide(t, e.head, a.ID, approval.StatusApproved, ""), http.StatusConflict, "invalid_transition")
}

func (e *env) requestFor(t *testing.T, subjectType string, subjectID uuid.UUID) (uuid.UUID, error) {
	t.Helper()
	var id uuid.UUID
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		var err error
		id, err = e.svc.RequestTx(t.Context(), tx, contract.ApprovalRequest{
			Requester:   e.staff,
			ApproverID:  &e.head.ID,
			SubjectType: subjectType,
			SubjectID:   subjectID,
			Title:       "Pinjam proyektor",
		})
		return err
	})
	return id, err
}

func TestAPPR10_OtherModulesReuseApproval(t *testing.T) {
	e := setup(t)
	var results []contract.ApprovalResult
	var handlerErr error
	handler := func(ctx context.Context, tx pgx.Tx, r contract.ApprovalResult) error {
		results = append(results, r)
		if _, err := tx.Exec(ctx, "insert into divisions (id, name) values ($1, $2)", uuid.New(), "efek "+r.Status); err != nil {
			return err
		}
		return handlerErr
	}
	if err := e.svc.Handle("asset_loan", handler); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if err := e.svc.Handle("asset_loan", handler); err == nil {
		t.Fatal("duplicate handler accepted")
	}
	if err := e.svc.Handle(approval.SubjectGeneral, handler); err == nil {
		t.Fatal("handler for general approvals accepted")
	}
	if _, err := e.requestFor(t, "unknown", uuid.New()); err == nil {
		t.Fatal("subject type without handler accepted")
	}

	subject := uuid.New()
	id, err := e.requestFor(t, "asset_loan", subject)
	if err != nil {
		t.Fatalf("RequestTx: %v", err)
	}
	if err := e.svc.Announce(t.Context(), id); err != nil {
		t.Fatalf("Announce: %v", err)
	}
	if !e.pub.received(e.head.ID, approval.EventRequested) {
		t.Fatal("approver got no realtime event")
	}
	var apiErr *platform.Error
	if _, err := e.requestFor(t, "asset_loan", subject); !errors.As(err, &apiErr) || apiErr.Code != "validation_error" {
		t.Fatalf("second pending request err = %v, want validation_error", err)
	}

	handlerErr = errors.New("stok habis")
	apitest.RequireError(t, e.decide(t, e.head, id, approval.StatusApproved, ""), http.StatusInternalServerError, "internal_error")
	if n := testdb.Count(t, e.pool, "select count(*) from approvals where id = $1 and status = 'pending'", id); n != 1 {
		t.Fatal("failed handler did not undo the decision")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from divisions where name like 'efek %'"); n != 0 {
		t.Fatal("failed handler left its own changes")
	}

	handlerErr = nil
	apitest.RequireStatus(t, e.decide(t, e.head, id, approval.StatusApproved, "Ok"), http.StatusOK)
	last := results[len(results)-1]
	if last.ApprovalID != id || last.SubjectID != subject || last.Status != approval.StatusApproved || last.ActorID != e.head.ID ||
		last.RequesterID != e.staff.ID || last.Note == nil || *last.Note != "Ok" {
		t.Fatalf("unexpected result %+v", last)
	}
	if _, err := e.requestFor(t, "asset_loan", subject); err != nil {
		t.Fatalf("new request after decision: %v", err)
	}
}

func TestCreate_InputLimits(t *testing.T) {
	e := setup(t)
	for name, body := range map[string]map[string]any{
		"empty title":      {"title": "  "},
		"long title":       {"title": strings.Repeat("a", 201)},
		"long description": {"title": "x", "description": strings.Repeat("a", 10001)},
		"forged subject":   {"title": "x", "subject_type": "asset_loan", "subject_id": uuid.New()},
	} {
		t.Run(name, func(t *testing.T) {
			body["approver_id"] = e.head.ID
			apitest.RequireError(t, e.do(t, e.staff, http.MethodPost, "/approvals", body), http.StatusBadRequest, "validation_error")
		})
	}
}

func TestList_Paged(t *testing.T) {
	e := setup(t)
	total := approval.PageSize + 3
	e.exec(t, `insert into approvals (id, requester_id, approver_id, title, created_at)
		select gen_random_uuid(), $1, $2, 'p' || n, now() - n * interval '1 minute' from generate_series(1, $3::int) n`, e.staff.ID, e.head.ID, total)
	for _, tc := range []struct {
		actor contract.Actor
		scope string
	}{{e.staff, "mine"}, {e.head, "inbox"}} {
		first := apitest.Decode[approval.Page](t, e.do(t, tc.actor, http.MethodGet, "/approvals?scope="+tc.scope, nil))
		if len(first.Items) != approval.PageSize || first.NextBefore == nil {
			t.Fatalf("first page = %d items, next = %v", len(first.Items), first.NextBefore)
		}
		rec := e.do(t, tc.actor, http.MethodGet, "/approvals?scope="+tc.scope+"&before="+first.NextBefore.String(), nil)
		second := apitest.Decode[approval.Page](t, rec)
		if len(second.Items) != 3 || second.NextBefore != nil || second.Items[0].Title != "p51" {
			t.Fatalf("second page = %+v", second)
		}
	}
}
