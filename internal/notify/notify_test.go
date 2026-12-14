package notify_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type env struct {
	pool   *pgxpool.Pool
	router http.Handler
	svc    *notify.Service
	alice  contract.Actor
	bob    contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, svc: notify.NewService(pool)}
	authSvc := auth.NewService(pool, audit.NewService(pool))

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	notify.NewHandler(e.svc).Routes(r)
	e.router = r

	div := testdb.CreateDivision(t, pool, "Keuangan")
	e.alice = testdb.CreateUser(t, pool, contract.RoleStaff, &div)
	e.bob = testdb.CreateUser(t, pool, contract.RoleHead, &div)
	return e
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, testdb.SessionCookie(t, e.pool, actor.ID))
}

type taskPayload struct {
	TaskID uuid.UUID `json:"task_id"`
}

func TestNotify_StoresOneRowPerUser(t *testing.T) {
	e := setup(t)
	taskID := uuid.New()
	users := []uuid.UUID{e.alice.ID, e.bob.ID, e.alice.ID}
	if err := e.svc.Notify(t.Context(), users, notify.KindTaskAssigned, taskPayload{TaskID: taskID}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	for _, u := range []uuid.UUID{e.alice.ID, e.bob.ID} {
		n := testdb.Count(t, e.pool,
			"select count(*) from notifications where user_id = $1 and type = 'task.assigned' and payload->>'task_id' = $2 and read_at is null",
			u, taskID.String())
		if n != 1 {
			t.Fatalf("user %s has %d notifications, want 1", u, n)
		}
	}
}

func TestNotify_Rejected(t *testing.T) {
	e := setup(t)
	users := []uuid.UUID{e.alice.ID}
	if err := e.svc.Notify(t.Context(), users, "unknown.kind", taskPayload{}); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := e.svc.Notify(t.Context(), users, notify.KindTaskAssigned, "not an object"); err == nil {
		t.Fatal("non-object payload accepted")
	}
	if err := e.svc.Notify(t.Context(), nil, notify.KindTaskAssigned, taskPayload{}); err != nil {
		t.Fatalf("empty recipients: %v", err)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications"); n != 0 {
		t.Fatalf("notifications = %d, want 0", n)
	}
}

func TestListNotifications_OwnNewestFirstPaged(t *testing.T) {
	e := setup(t)
	total := notify.PageSize + 5
	base := time.Now().Add(-time.Hour).UTC()
	for i := range total {
		_, err := e.pool.Exec(t.Context(),
			"insert into notifications (id, user_id, type, payload, created_at) values ($1, $2, 'task.assigned', $3, $4)",
			uuid.New(), e.alice.ID, []byte(`{"task_id":"`+uuid.NewString()+`"}`), base.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := e.svc.Notify(t.Context(), []uuid.UUID{e.bob.ID}, notify.KindTaskAssigned, taskPayload{TaskID: uuid.New()}); err != nil {
		t.Fatalf("Notify: %v", err)
	}

	rec := e.do(t, e.alice, http.MethodGet, "/notifications", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	first := apitest.Decode[notify.Page](t, rec)
	if len(first.Items) != notify.PageSize || first.NextBefore == nil {
		t.Fatalf("first page: %d items, next_before = %v", len(first.Items), first.NextBefore)
	}
	if *first.NextBefore != first.Items[len(first.Items)-1].ID {
		t.Fatal("next_before is not the last item id")
	}

	rec = e.do(t, e.alice, http.MethodGet, "/notifications?before="+first.NextBefore.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	second := apitest.Decode[notify.Page](t, rec)
	if len(second.Items) != 5 || second.NextBefore != nil {
		t.Fatalf("second page: %d items, next_before = %v", len(second.Items), second.NextBefore)
	}

	all := append(first.Items, second.Items...)
	seen := map[uuid.UUID]bool{}
	for i, n := range all {
		if seen[n.ID] {
			t.Fatalf("duplicate notification %s", n.ID)
		}
		seen[n.ID] = true
		if i > 0 && n.CreatedAt.After(all[i-1].CreatedAt) {
			t.Fatalf("item %d is newer than item %d", i, i-1)
		}
		if n.Type != notify.KindTaskAssigned || n.ReadAt != nil || n.CreatedAt.Location() != time.UTC {
			t.Fatalf("unexpected item %+v", n)
		}
	}
	if len(seen) != total {
		t.Fatalf("got %d notifications, want %d", len(seen), total)
	}
}

func TestListNotifications_ForeignCursorRejected(t *testing.T) {
	e := setup(t)
	if err := e.svc.Notify(t.Context(), []uuid.UUID{e.bob.ID}, notify.KindTaskAssigned, taskPayload{TaskID: uuid.New()}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	bobPage := apitest.Decode[notify.Page](t, e.do(t, e.bob, http.MethodGet, "/notifications", nil))
	if len(bobPage.Items) != 1 {
		t.Fatalf("bob items = %d", len(bobPage.Items))
	}
	bobID := bobPage.Items[0].ID

	aliceList := e.do(t, e.alice, http.MethodGet, "/notifications", nil)
	apitest.RequireStatus(t, aliceList, http.StatusOK)
	if page := apitest.Decode[notify.Page](t, aliceList); len(page.Items) != 0 {
		t.Fatalf("alice sees %d notifications of bob", len(page.Items))
	}
	foreign := e.do(t, e.alice, http.MethodGet, "/notifications?before="+bobID.String(), nil)
	missing := e.do(t, e.alice, http.MethodGet, "/notifications?before="+uuid.NewString(), nil)
	apitest.RequireError(t, foreign, http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, missing, http.StatusBadRequest, "validation_error")
	if foreign.Body.String() != missing.Body.String() {
		t.Fatalf("foreign cursor response differs from missing cursor: %s vs %s", foreign.Body.String(), missing.Body.String())
	}
	apitest.RequireError(t, e.do(t, e.alice, http.MethodGet, "/notifications?before=abc", nil), http.StatusBadRequest, "validation_error")
}

func TestMarkRead_OnlyOwnNotifications(t *testing.T) {
	e := setup(t)
	for _, u := range []uuid.UUID{e.alice.ID, e.bob.ID} {
		if err := e.svc.Notify(t.Context(), []uuid.UUID{u}, notify.KindTaskAssigned, taskPayload{TaskID: uuid.New()}); err != nil {
			t.Fatalf("Notify: %v", err)
		}
	}
	alice := apitest.Decode[notify.Page](t, e.do(t, e.alice, http.MethodGet, "/notifications", nil)).Items
	bob := apitest.Decode[notify.Page](t, e.do(t, e.bob, http.MethodGet, "/notifications", nil)).Items
	if len(alice) != 1 || len(bob) != 1 {
		t.Fatalf("alice %d, bob %d notifications", len(alice), len(bob))
	}

	rec := e.do(t, e.alice, http.MethodPost, "/notifications/read", map[string]any{"ids": []uuid.UUID{alice[0].ID, bob[0].ID, uuid.New()}})
	apitest.RequireStatus(t, rec, http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Fatalf("mark read leaked body: %s", rec.Body.String())
	}

	if n := testdb.Count(t, e.pool, "select count(*) from notifications where id = $1 and read_at is not null", alice[0].ID); n != 1 {
		t.Fatal("own notification not marked read")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where id = $1 and read_at is null", bob[0].ID); n != 1 {
		t.Fatal("other user's notification was marked read")
	}
	page := apitest.Decode[notify.Page](t, e.do(t, e.alice, http.MethodGet, "/notifications", nil))
	if page.Items[0].ReadAt == nil {
		t.Fatal("read_at not returned")
	}
}

func TestMarkRead_Validation(t *testing.T) {
	e := setup(t)
	tooMany := make([]uuid.UUID, notify.MaxReadIDs+1)
	for i := range tooMany {
		tooMany[i] = uuid.New()
	}
	bodies := map[string]any{
		"empty":    map[string]any{"ids": []uuid.UUID{}},
		"missing":  map[string]any{},
		"bad uuid": `{"ids":["nope"]}`,
		"too many": map[string]any{"ids": tooMany},
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, e.do(t, e.alice, http.MethodPost, "/notifications/read", body), http.StatusBadRequest, "validation_error")
		})
	}
}

func TestNotificationPayloadIsJSONObject(t *testing.T) {
	e := setup(t)
	taskID := uuid.New()
	if err := e.svc.Notify(t.Context(), []uuid.UUID{e.alice.ID}, notify.KindTaskAssigned, taskPayload{TaskID: taskID}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	page := apitest.Decode[notify.Page](t, e.do(t, e.alice, http.MethodGet, "/notifications", nil))
	var got taskPayload
	if err := json.Unmarshal(page.Items[0].Payload, &got); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if got.TaskID != taskID {
		t.Fatalf("payload task_id = %s, want %s", got.TaskID, taskID)
	}
}

func TestNotifyTx_FollowsTransaction(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	payload := taskPayload{TaskID: uuid.New()}

	rolledBack := errors.New("rollback")
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		if err := e.svc.NotifyTx(ctx, tx, []uuid.UUID{e.alice.ID}, notify.KindTaskAssigned, payload); err != nil {
			return err
		}
		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatalf("rolled back tx err = %v", err)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications"); n != 0 {
		t.Fatalf("notifications after rollback = %d, want 0", n)
	}

	err = pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		return e.svc.NotifyTx(ctx, tx, []uuid.UUID{e.alice.ID, e.bob.ID, e.alice.ID}, notify.KindTaskAssigned, payload)
	})
	if err != nil {
		t.Fatalf("committed tx: %v", err)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where payload->>'task_id' = $1", payload.TaskID.String()); n != 2 {
		t.Fatalf("notifications after commit = %d, want 2", n)
	}
}

func TestNotifyTx_Rejected(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	users := []uuid.UUID{e.alice.ID}
	if err := e.svc.NotifyTx(ctx, nil, users, notify.KindTaskAssigned, taskPayload{}); err == nil {
		t.Fatal("nil tx accepted")
	}
	err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		if err := e.svc.NotifyTx(ctx, tx, users, "unknown.kind", taskPayload{}); err == nil {
			t.Error("unknown kind accepted")
		}
		if err := e.svc.NotifyTx(ctx, tx, users, notify.KindTaskAssigned, []int{1}); err == nil {
			t.Error("non-object payload accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("tx: %v", err)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications"); n != 0 {
		t.Fatalf("notifications = %d, want 0", n)
	}
}
