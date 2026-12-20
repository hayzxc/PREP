package task_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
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
	"inventaris-kantor.local/internal/task"
)

type published struct {
	users []uuid.UUID
	kind  string
	data  any
}

type fakePublisher struct {
	contract.StubPublisher
	mu     sync.Mutex
	events []published
}

func (p *fakePublisher) ToUsers(_ context.Context, userIDs []uuid.UUID, eventType string, data any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, published{users: slices.Clone(userIDs), kind: eventType, data: data})
}

func (p *fakePublisher) byKind(kind string) []published {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []published
	for _, e := range p.events {
		if e.kind == kind {
			out = append(out, e)
		}
	}
	return out
}

type env struct {
	pool       *pgxpool.Pool
	router     http.Handler
	svc        *task.Service
	pub        *fakePublisher
	division   uuid.UUID
	admin      contract.Actor
	head       contract.Actor
	head2      contract.Actor
	staff      contract.Actor
	staff2     contract.Actor
	outsider   contract.Actor
	otherHead  contract.Actor
	otherStaff contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, pub: &fakePublisher{}}
	authSvc := auth.NewService(pool, audit.NewService(pool))
	notifySvc := notify.NewService(pool)
	e.svc = task.NewService(pool, e.pub, notifySvc)

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	task.NewHandler(e.svc).Routes(r)
	notify.NewHandler(notifySvc).Routes(r)
	e.router = r

	e.division = testdb.CreateDivision(t, pool, "Operasional")
	other := testdb.CreateDivision(t, pool, "Pemasaran")
	e.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.head = testdb.CreateUser(t, pool, contract.RoleHead, &e.division)
	e.head2 = testdb.CreateUser(t, pool, contract.RoleHead, &e.division)
	e.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &e.division)
	e.staff2 = testdb.CreateUser(t, pool, contract.RoleStaff, &e.division)
	e.outsider = testdb.CreateUser(t, pool, contract.RoleStaff, &e.division)
	e.otherHead = testdb.CreateUser(t, pool, contract.RoleHead, &other)
	e.otherStaff = testdb.CreateUser(t, pool, contract.RoleStaff, &other)
	return e
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, testdb.SessionCookie(t, e.pool, actor.ID))
}

func (e *env) createTask(t *testing.T, head contract.Actor, extra map[string]any, assignees ...contract.Actor) task.Task {
	t.Helper()
	ids := make([]uuid.UUID, 0, len(assignees))
	for _, a := range assignees {
		ids = append(ids, a.ID)
	}
	body := map[string]any{"title": "Rekap stok gudang", "assignee_ids": ids}
	for k, v := range extra {
		body[k] = v
	}
	rec := e.do(t, head, http.MethodPost, "/tasks", body)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[task.Task](t, rec)
}

func statusPath(taskID, userID uuid.UUID) string {
	return "/tasks/" + taskID.String() + "/assignees/" + userID.String()
}

func (e *env) setStatus(t *testing.T, actor contract.Actor, taskID, userID uuid.UUID, status string, note any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{"status": status}
	if note != nil {
		body["note"] = note
	}
	return e.do(t, actor, http.MethodPatch, statusPath(taskID, userID), body)
}

func (e *env) mustSetStatus(t *testing.T, actor contract.Actor, taskID, userID uuid.UUID, status string, note any) {
	t.Helper()
	apitest.RequireStatus(t, e.setStatus(t, actor, taskID, userID, status, note), http.StatusOK)
}

func (e *env) forceStatus(t *testing.T, taskID, userID uuid.UUID, status string) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), "update task_assignees set status = $3 where task_id = $1 and user_id = $2", taskID, userID, status); err != nil {
		t.Fatalf("force status: %v", err)
	}
}

func (e *env) statusOf(t *testing.T, taskID, userID uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(t.Context(), "select status from task_assignees where task_id = $1 and user_id = $2", taskID, userID).Scan(&s); err != nil {
		t.Fatalf("read status: %v", err)
	}
	return s
}

func (e *env) detail(t *testing.T, actor contract.Actor, taskID uuid.UUID) task.Detail {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/tasks/"+taskID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.Decode[task.Detail](t, rec)
}

func (e *env) list(t *testing.T, actor contract.Actor, scope string) []task.Task {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/tasks?scope="+scope, nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.Decode[struct {
		Items []task.Task `json:"items"`
	}](t, rec).Items
}

func findTask(tasks []task.Task, id uuid.UUID) (task.Task, bool) {
	for _, tk := range tasks {
		if tk.ID == id {
			return tk, true
		}
	}
	return task.Task{}, false
}

func findAssignee(tk task.Task, userID uuid.UUID) (task.Assignee, bool) {
	for _, a := range tk.Assignees {
		if a.UserID == userID {
			return a, true
		}
	}
	return task.Assignee{}, false
}

func sameSet(a, b []uuid.UUID) bool {
	x := slices.Clone(a)
	y := slices.Clone(b)
	cmp := func(p, q uuid.UUID) int { return strings.Compare(p.String(), q.String()) }
	slices.SortFunc(x, cmp)
	slices.SortFunc(y, cmp)
	return slices.Equal(x, y)
}

func TestTASK01_StaffReceivesNewTaskWithoutReload(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)

	if tk.DivisionID != e.division || tk.CreatedBy != e.head.ID || tk.Priority != "normal" || len(tk.Assignees) != 2 {
		t.Fatalf("created task = %+v", tk)
	}
	for _, a := range tk.Assignees {
		if a.Status != task.StatusAssigned {
			t.Fatalf("assignee %s status %s", a.UserID, a.Status)
		}
	}

	events := e.pub.byKind(task.EventAssigned)
	if len(events) != 1 {
		t.Fatalf("task.assigned events = %d, want 1", len(events))
	}
	if !sameSet(events[0].users, []uuid.UUID{e.staff.ID, e.staff2.ID}) {
		t.Fatalf("task.assigned sent to %v", events[0].users)
	}
	data := apitest.Decode[map[string]string](t, jsonRecorder(t, events[0].data))
	if data["task_id"] != tk.ID.String() || len(data) != 1 {
		t.Fatalf("task.assigned data = %v", data)
	}

	for _, staff := range []contract.Actor{e.staff, e.staff2} {
		n := testdb.Count(t, e.pool,
			"select count(*) from notifications where user_id = $1 and type = 'task.assigned' and payload->>'task_id' = $2",
			staff.ID, tk.ID.String())
		if n != 1 {
			t.Fatalf("staff %s has %d task.assigned notifications", staff.ID, n)
		}
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where user_id = $1", e.head.ID); n != 0 {
		t.Fatalf("head received %d notifications for own task", n)
	}

	if _, ok := findTask(e.list(t, e.staff, task.ScopeMine), tk.ID); !ok {
		t.Fatal("staff does not see new task in scope=mine")
	}
	if n := testdb.Count(t, e.pool,
		"select count(*) from task_history where task_id = $1 and from_status is null and to_status = 'assigned' and actor_id = $2",
		tk.ID, e.head.ID); n != 2 {
		t.Fatalf("initial history rows = %d, want 2", n)
	}
}

func jsonRecorder(t *testing.T, v any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	platform.WriteJSON(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), http.StatusOK, v)
	return rec
}

func TestTASK02_RevisionWithoutNoteRejected(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)

	apitest.RequireError(t, e.setStatus(t, e.head, tk.ID, e.staff.ID, task.StatusInProgress, nil), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.setStatus(t, e.head, tk.ID, e.staff.ID, task.StatusInProgress, "   "), http.StatusBadRequest, "validation_error")
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusReview {
		t.Fatalf("status after rejected revision = %s", got)
	}

	e.mustSetStatus(t, e.head, tk.ID, e.staff.ID, task.StatusInProgress, "Lengkapi tabel bulan Mei")
	if n := testdb.Count(t, e.pool,
		"select count(*) from task_history where task_id = $1 and from_status = 'review' and to_status = 'in_progress' and note = 'Lengkapi tabel bulan Mei'",
		tk.ID); n != 1 {
		t.Fatal("revision note not stored in history")
	}
}

func TestTASK03_StaffCannotMarkDone(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusDone, nil), http.StatusConflict, "invalid_transition")
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)

	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusDone, nil), http.StatusConflict, "invalid_transition")
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusCancelled, nil), http.StatusConflict, "invalid_transition")
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusReview {
		t.Fatalf("status = %s, want review", got)
	}
}

func TestTASK04_StatusIsPerAssignee(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)

	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	if got := e.statusOf(t, tk.ID, e.staff2.ID); got != task.StatusAssigned {
		t.Fatalf("staff2 status changed to %s", got)
	}
	e.mustSetStatus(t, e.head, tk.ID, e.staff2.ID, task.StatusCancelled, nil)
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusInProgress {
		t.Fatalf("staff status changed to %s", got)
	}

	d := e.detail(t, e.head, tk.ID)
	s1, ok1 := findAssignee(d.Task, e.staff.ID)
	s2, ok2 := findAssignee(d.Task, e.staff2.ID)
	if !ok1 || !ok2 || s1.Status != task.StatusInProgress || s2.Status != task.StatusCancelled {
		t.Fatalf("assignees = %+v", d.Assignees)
	}

	updates := e.pub.byKind(task.EventUpdated)
	if len(updates) != 2 {
		t.Fatalf("task.updated events = %d, want 2", len(updates))
	}
	if !sameSet(updates[0].users, []uuid.UUID{e.staff.ID, e.head.ID, e.head2.ID}) {
		t.Fatalf("task.updated audience = %v", updates[0].users)
	}
	data := apitest.Decode[map[string]string](t, jsonRecorder(t, updates[0].data))
	if data["task_id"] != tk.ID.String() || data["user_id"] != e.staff.ID.String() || data["status"] != task.StatusInProgress {
		t.Fatalf("task.updated data = %v", data)
	}

	countUpdated := func(userID uuid.UUID) int {
		return testdb.Count(t, e.pool, "select count(*) from notifications where user_id = $1 and type = 'task.updated'", userID)
	}
	if got := countUpdated(e.staff.ID); got != 0 {
		t.Fatalf("actor staff notified about own change %d times", got)
	}
	if got := countUpdated(e.head.ID); got != 1 {
		t.Fatalf("head task.updated notifications = %d, want 1", got)
	}
	if got := countUpdated(e.head2.ID); got != 2 {
		t.Fatalf("head2 task.updated notifications = %d, want 2", got)
	}
	if got := countUpdated(e.staff2.ID); got != 1 {
		t.Fatalf("staff2 task.updated notifications = %d, want 1", got)
	}
	if n := testdb.Count(t, e.pool,
		"select count(*) from notifications where user_id = $1 and payload->>'user_id' = $2 and payload->>'status' = 'cancelled'",
		e.staff2.ID, e.staff2.ID.String()); n != 1 {
		t.Fatal("staff2 notification payload mismatch")
	}
}

func TestTASK05_HistoryShowsActorTimeAndStatuses(t *testing.T) {
	e := setup(t)
	start := time.Now().Add(-time.Minute)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, "Sudah diunggah")
	e.mustSetStatus(t, e.head2, tk.ID, e.staff.ID, task.StatusDone, nil)

	d := e.detail(t, e.head, tk.ID)
	type step struct {
		assignee, actor uuid.UUID
		from            *string
		to              string
	}
	str := func(s string) *string { return &s }
	want := []step{
		{e.staff.ID, e.head.ID, nil, task.StatusAssigned},
		{e.staff2.ID, e.head.ID, nil, task.StatusAssigned},
		{e.staff.ID, e.staff.ID, str(task.StatusAssigned), task.StatusInProgress},
		{e.staff.ID, e.staff.ID, str(task.StatusInProgress), task.StatusReview},
		{e.staff.ID, e.head2.ID, str(task.StatusReview), task.StatusDone},
	}
	if len(d.History) != len(want) {
		t.Fatalf("history length = %d, want %d: %+v", len(d.History), len(want), d.History)
	}
	for i, h := range d.History {
		w := want[i]
		if h.AssigneeID != w.assignee || h.ActorID != w.actor || h.ToStatus != w.to {
			t.Fatalf("history[%d] = %+v, want %+v", i, h, w)
		}
		if (h.FromStatus == nil) != (w.from == nil) || (h.FromStatus != nil && *h.FromStatus != *w.from) {
			t.Fatalf("history[%d].from = %v, want %v", i, h.FromStatus, w.from)
		}
		if h.ActorName == "" {
			t.Fatalf("history[%d] has no actor name", i)
		}
		if h.CreatedAt.Before(start) || h.CreatedAt.Location() != time.UTC {
			t.Fatalf("history[%d].created_at = %v", i, h.CreatedAt)
		}
	}
	if note := d.History[3].Note; note == nil || *note != "Sudah diunggah" {
		t.Fatalf("history note = %v", note)
	}

	staffView := e.detail(t, e.staff, tk.ID)
	for _, h := range staffView.History {
		if h.AssigneeID != e.staff.ID {
			t.Fatalf("staff sees history of other assignee: %+v", h)
		}
	}
	if len(staffView.History) != 4 {
		t.Fatalf("staff history length = %d, want 4", len(staffView.History))
	}
}

func TestCreateTask_StaffForbidden(t *testing.T) {
	e := setup(t)
	for _, actor := range []contract.Actor{e.staff} {
		rec := e.do(t, actor, http.MethodPost, "/tasks", map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.staff2.ID}})
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from tasks"); n != 0 {
		t.Fatalf("tasks = %d, want 0", n)
	}
}

func TestCreateTask_HeadCannotAssignOtherDivisionStaff(t *testing.T) {
	e := setup(t)
	rec := e.do(t, e.head, http.MethodPost, "/tasks", map[string]any{
		"title":        "Bantu pemasaran",
		"assignee_ids": []uuid.UUID{e.staff.ID, e.otherStaff.ID},
	})
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	if n := testdb.Count(t, e.pool, "select count(*) from tasks"); n != 0 {
		t.Fatalf("tasks = %d, want 0", n)
	}
	if got := e.pub.byKind(task.EventAssigned); len(got) != 0 {
		t.Fatalf("events published for rejected task: %v", got)
	}
}

func TestCreateTask_RejectsInvalidInput(t *testing.T) {
	e := setup(t)
	inactive := testdb.CreateUserWith(t, e.pool, contract.RoleStaff, &e.division, testdb.UserOptions{Inactive: true})
	cases := map[string]any{
		"another head":     map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.head2.ID}},
		"self":             map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.head.ID}},
		"inactive staff":   map[string]any{"title": "x", "assignee_ids": []uuid.UUID{inactive.ID}},
		"admin":            map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.admin.ID}},
		"unknown user":     map[string]any{"title": "x", "assignee_ids": []uuid.UUID{uuid.New()}},
		"duplicate":        map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.staff.ID, e.staff.ID}},
		"no assignee":      map[string]any{"title": "x", "assignee_ids": []uuid.UUID{}},
		"missing assignee": map[string]any{"title": "x"},
		"blank title":      map[string]any{"title": "  ", "assignee_ids": []uuid.UUID{e.staff.ID}},
		"long title":       map[string]any{"title": strings.Repeat("a", 201), "assignee_ids": []uuid.UUID{e.staff.ID}},
		"bad priority":     map[string]any{"title": "x", "priority": "urgent", "assignee_ids": []uuid.UUID{e.staff.ID}},
		"bad due_at":       map[string]any{"title": "x", "due_at": "besok", "assignee_ids": []uuid.UUID{e.staff.ID}},
		"client division":  map[string]any{"title": "x", "division_id": uuid.New(), "assignee_ids": []uuid.UUID{e.staff.ID}},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, e.do(t, e.head, http.MethodPost, "/tasks", body), http.StatusBadRequest, "validation_error")
		})
	}
	if n := testdb.Count(t, e.pool, "select count(*) from tasks"); n != 0 {
		t.Fatalf("tasks = %d, want 0", n)
	}
}

func TestCreateTask_StoresOptionalFields(t *testing.T) {
	e := setup(t)
	due := time.Date(2027, 1, 15, 9, 30, 0, 0, time.FixedZone("WIB", 7*3600))
	tk := e.createTask(t, e.head, map[string]any{"description": " Detail ", "priority": "high", "due_at": due.Format(time.RFC3339)}, e.staff)
	if tk.Description == nil || *tk.Description != "Detail" || tk.Priority != "high" {
		t.Fatalf("task = %+v", tk)
	}
	if tk.DueAt == nil || !tk.DueAt.Equal(due) || tk.DueAt.Location() != time.UTC {
		t.Fatalf("due_at = %v, want %v in UTC", tk.DueAt, due)
	}
}

func TestTASK06_AdminManagesTasksInEveryDivision(t *testing.T) {
	e := setup(t)
	first := e.createTask(t, e.head, nil, e.staff)
	second := e.createTask(t, e.otherHead, nil, e.otherStaff)

	for _, path := range []string{"/tasks", "/tasks?scope=all"} {
		rec := e.do(t, e.admin, http.MethodGet, path, nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		list := apitest.Decode[struct {
			Items []task.Task `json:"items"`
		}](t, rec)
		if len(list.Items) != 2 || list.Items[0].ID != second.ID || list.Items[1].ID != first.ID {
			t.Fatalf("%s: tasks = %+v", path, list.Items)
		}
	}
	for _, scope := range []string{"mine", "division"} {
		apitest.RequireError(t, e.do(t, e.admin, http.MethodGet, "/tasks?scope="+scope, nil), http.StatusForbidden, "forbidden")
	}
	for _, actor := range []contract.Actor{e.head, e.staff} {
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/tasks?scope=all", nil), http.StatusForbidden, "forbidden")
	}

	mixed := map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.staff.ID, e.otherStaff.ID}}
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPost, "/tasks", mixed), http.StatusBadRequest, "validation_error")

	own := e.createTask(t, e.admin, nil, e.otherStaff)
	if own.CreatedBy != e.admin.ID || own.DivisionID != *e.otherStaff.DivisionID {
		t.Fatalf("task = %+v", own)
	}
	apitest.RequireStatus(t, e.do(t, e.admin, http.MethodPatch, "/tasks/"+own.ID.String(), map[string]any{"title": "Baru"}), http.StatusOK)
	apitest.RequireStatus(t, e.setStatus(t, e.otherStaff, own.ID, e.otherStaff.ID, "in_progress", nil), http.StatusOK)
	apitest.RequireStatus(t, e.setStatus(t, e.otherStaff, own.ID, e.otherStaff.ID, "review", nil), http.StatusOK)
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where user_id = $1 and type = $2", e.admin.ID, task.EventUpdated); n != 2 {
		t.Fatalf("notifications for admin = %d, want 2", n)
	}
	apitest.RequireError(t, e.setStatus(t, e.admin, own.ID, e.otherStaff.ID, "in_progress", nil), http.StatusBadRequest, "validation_error")
	apitest.RequireStatus(t, e.setStatus(t, e.admin, own.ID, e.otherStaff.ID, "done", nil), http.StatusOK)
}

func TestTaskEndpoints_HRForbidden(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	hr := testdb.CreateUser(t, e.pool, contract.RoleHR, &e.division)
	apitest.RequireError(t, e.do(t, hr, http.MethodGet, "/tasks", nil), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, hr, http.MethodPost, "/tasks", map[string]any{"title": "x", "assignee_ids": []uuid.UUID{e.staff.ID}}), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, hr, http.MethodGet, "/tasks/"+tk.ID.String(), nil), http.StatusNotFound, "not_found")
}

func TestGetTask_NotVisibleIsNotFound(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	for name, actor := range map[string]contract.Actor{"unassigned staff": e.outsider, "other division head": e.otherHead, "other division staff": e.otherStaff} {
		t.Run(name, func(t *testing.T) {
			id := tk.ID.String()
			apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/tasks/"+id, nil), http.StatusNotFound, "not_found")
			apitest.RequireError(t, e.do(t, actor, http.MethodPost, "/tasks/"+id+"/comments", map[string]any{"body": "x"}), http.StatusNotFound, "not_found")
			apitest.RequireError(t, e.do(t, actor, http.MethodPatch, "/tasks/"+id, map[string]any{"title": "x"}), http.StatusNotFound, "not_found")
			apitest.RequireError(t, e.setStatus(t, actor, tk.ID, e.staff.ID, task.StatusInProgress, nil), http.StatusNotFound, "not_found")
			apitest.RequireError(t, e.setStatus(t, actor, tk.ID, actor.ID, task.StatusInProgress, nil), http.StatusNotFound, "not_found")
			if _, ok := findTask(e.list(t, actor, task.ScopeMine), tk.ID); ok {
				t.Fatal("task appears in scope=mine")
			}
		})
	}
	apitest.RequireError(t, e.do(t, e.head, http.MethodGet, "/tasks/"+uuid.NewString(), nil), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, e.head, http.MethodGet, "/tasks/not-a-uuid", nil), http.StatusNotFound, "not_found")
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusAssigned {
		t.Fatalf("status = %s", got)
	}
}

func TestUpdateStatus_StaffCannotChangeOtherAssignee(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff2.ID, task.StatusInProgress, nil), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.outsider.ID, task.StatusInProgress, nil), http.StatusForbidden, "forbidden")
	if got := e.statusOf(t, tk.ID, e.staff2.ID); got != task.StatusAssigned {
		t.Fatalf("staff2 status = %s", got)
	}
}

func TestUpdateStatus_TransitionTable(t *testing.T) {
	e := setup(t)
	all := []string{task.StatusAssigned, task.StatusInProgress, task.StatusReview, task.StatusDone, task.StatusCancelled}
	allowed := map[string]map[[2]string]bool{
		contract.RoleStaff: {
			{task.StatusAssigned, task.StatusInProgress}: true,
			{task.StatusInProgress, task.StatusReview}:   true,
		},
		contract.RoleHead: {
			{task.StatusReview, task.StatusDone}:          true,
			{task.StatusReview, task.StatusInProgress}:    true,
			{task.StatusAssigned, task.StatusCancelled}:   true,
			{task.StatusInProgress, task.StatusCancelled}: true,
			{task.StatusReview, task.StatusCancelled}:     true,
		},
	}
	tk := e.createTask(t, e.head, nil, e.staff)
	for _, actor := range []contract.Actor{e.staff, e.head} {
		for _, from := range all {
			for _, to := range all {
				t.Run(actor.Role+" "+from+" to "+to, func(t *testing.T) {
					e.forceStatus(t, tk.ID, e.staff.ID, from)
					rec := e.setStatus(t, actor, tk.ID, e.staff.ID, to, "catatan")
					if allowed[actor.Role][[2]string{from, to}] {
						apitest.RequireStatus(t, rec, http.StatusOK)
						if got := apitest.Decode[task.Assignee](t, rec); got.Status != to || got.UserID != e.staff.ID {
							t.Fatalf("response = %+v", got)
						}
						return
					}
					apitest.RequireError(t, rec, http.StatusConflict, "invalid_transition")
					if got := e.statusOf(t, tk.ID, e.staff.ID); got != from {
						t.Fatalf("status changed to %s", got)
					}
				})
			}
		}
	}
}

func TestUpdateStatus_FinalStatesRejected(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	e.mustSetStatus(t, e.head, tk.ID, e.staff2.ID, task.StatusCancelled, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)
	e.mustSetStatus(t, e.head, tk.ID, e.staff.ID, task.StatusDone, nil)

	historyBefore := testdb.Count(t, e.pool, "select count(*) from task_history where task_id = $1", tk.ID)
	for _, to := range []string{task.StatusAssigned, task.StatusInProgress, task.StatusReview, task.StatusDone, task.StatusCancelled} {
		apitest.RequireError(t, e.setStatus(t, e.head, tk.ID, e.staff.ID, to, "x"), http.StatusConflict, "invalid_transition")
		apitest.RequireError(t, e.setStatus(t, e.head, tk.ID, e.staff2.ID, to, "x"), http.StatusConflict, "invalid_transition")
		apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, to, nil), http.StatusConflict, "invalid_transition")
		apitest.RequireError(t, e.setStatus(t, e.staff2, tk.ID, e.staff2.ID, to, nil), http.StatusConflict, "invalid_transition")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from task_history where task_id = $1", tk.ID); n != historyBefore {
		t.Fatalf("history grew from %d to %d", historyBefore, n)
	}
}

func TestUpdateStatus_Validation(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, "finished", nil), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.setStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, strings.Repeat("a", 2001)), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.setStatus(t, e.head, tk.ID, e.outsider.ID, task.StatusCancelled, nil), http.StatusNotFound, "not_found")
}

func TestUpdateStatus_OtherHeadInDivisionCanReview(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)
	e.mustSetStatus(t, e.head2, tk.ID, e.staff.ID, task.StatusInProgress, "Perbaiki ringkasan")
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)
	e.mustSetStatus(t, e.head2, tk.ID, e.staff.ID, task.StatusDone, nil)
	e.mustSetStatus(t, e.head2, tk.ID, e.staff2.ID, task.StatusCancelled, nil)

	apitest.RequireError(t, e.setStatus(t, e.otherHead, tk.ID, e.staff.ID, task.StatusCancelled, nil), http.StatusNotFound, "not_found")
	if _, ok := findTask(e.list(t, e.head2, task.ScopeDivision), tk.ID); !ok {
		t.Fatal("head2 does not see division task")
	}
}

func TestUpdateStatus_ConcurrentChangesDoNotOverwrite(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusInProgress, nil)
	e.mustSetStatus(t, e.staff, tk.ID, e.staff.ID, task.StatusReview, nil)

	targets := []string{task.StatusDone, task.StatusCancelled, task.StatusDone, task.StatusCancelled}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, to := range targets {
		wg.Go(func() {
			_, errs[i] = e.svc.UpdateStatus(t.Context(), e.head, tk.ID, e.staff.ID, task.StatusInput{Status: to})
		})
	}
	wg.Wait()

	var okCount int
	var winner string
	for i, err := range errs {
		switch {
		case err == nil:
			okCount++
			winner = targets[i]
		case errors.Is(err, platform.ErrInvalidTransition):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount != 1 {
		t.Fatalf("successful updates = %d, want 1", okCount)
	}
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != winner {
		t.Fatalf("status = %s, want %s", got, winner)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from task_history where task_id = $1 and from_status = 'review'", tk.ID); n != 1 {
		t.Fatalf("history rows from review = %d, want 1", n)
	}
}

func TestUpdateStatus_WaitsForLockedRow(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	e.forceStatus(t, tk.ID, e.staff.ID, task.StatusReview)

	ctx := t.Context()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() {
		if err := tx.Rollback(context.WithoutCancel(ctx)); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	}()
	if _, err := tx.Exec(ctx, "select 1 from task_assignees where task_id = $1 and user_id = $2 for update", tk.ID, e.staff.ID); err != nil {
		t.Fatalf("lock row: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.UpdateStatus(ctx, e.head2, tk.ID, e.staff.ID, task.StatusInput{Status: task.StatusCancelled})
		done <- err
	}()

	deadline := time.Now().Add(10 * time.Second)
	for testdb.Count(t, e.pool, "select count(*) from pg_stat_activity where wait_event_type = 'Lock' and query like '%task_assignees%'") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("UpdateStatus never waited for the row lock")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if _, err := tx.Exec(ctx, "update task_assignees set status = 'done' where task_id = $1 and user_id = $2", tk.ID, e.staff.ID); err != nil {
		t.Fatalf("concurrent update: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := <-done; !errors.Is(err, platform.ErrInvalidTransition) {
		t.Fatalf("UpdateStatus err = %v, want invalid_transition", err)
	}
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusDone {
		t.Fatalf("status = %s, want done", got)
	}
}

func TestListTasks_Scopes(t *testing.T) {
	e := setup(t)
	mine := e.createTask(t, e.head, nil, e.staff)
	theirs := e.createTask(t, e.head2, nil, e.staff2)
	foreign := e.createTask(t, e.otherHead, nil, e.otherStaff)

	ids := func(tasks []task.Task) []uuid.UUID {
		out := make([]uuid.UUID, 0, len(tasks))
		for _, tk := range tasks {
			out = append(out, tk.ID)
		}
		return out
	}
	if got := ids(e.list(t, e.head, task.ScopeMine)); !sameSet(got, []uuid.UUID{mine.ID}) {
		t.Fatalf("head mine = %v", got)
	}
	if got := ids(e.list(t, e.head, task.ScopeDivision)); !sameSet(got, []uuid.UUID{mine.ID, theirs.ID}) {
		t.Fatalf("head division = %v", got)
	}
	if got := ids(e.list(t, e.otherHead, task.ScopeDivision)); !sameSet(got, []uuid.UUID{foreign.ID}) {
		t.Fatalf("other head division = %v", got)
	}
	if got := ids(e.list(t, e.staff, task.ScopeMine)); !sameSet(got, []uuid.UUID{mine.ID}) {
		t.Fatalf("staff mine = %v", got)
	}
	if got := e.list(t, e.outsider, task.ScopeMine); len(got) != 0 {
		t.Fatalf("outsider sees %d tasks", len(got))
	}

	rec := e.do(t, e.staff, http.MethodGet, "/tasks", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"items":[`) {
		t.Fatalf("default scope body = %s", rec.Body.String())
	}
	apitest.RequireError(t, e.do(t, e.staff, http.MethodGet, "/tasks?scope=division", nil), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, e.head, http.MethodGet, "/tasks?scope=semua", nil), http.StatusBadRequest, "validation_error")

	empty := e.do(t, e.outsider, http.MethodGet, "/tasks?scope=mine", nil)
	if !strings.Contains(empty.Body.String(), `"items":[]`) {
		t.Fatalf("empty list body = %s", empty.Body.String())
	}
}

func TestListTasks_StaffSeesOnlyOwnAssigneeRow(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	got, ok := findTask(e.list(t, e.staff, task.ScopeMine), tk.ID)
	if !ok || len(got.Assignees) != 1 || got.Assignees[0].UserID != e.staff.ID {
		t.Fatalf("staff list assignees = %+v", got.Assignees)
	}
	if d := e.detail(t, e.staff, tk.ID); len(d.Assignees) != 1 || d.Assignees[0].UserID != e.staff.ID {
		t.Fatalf("staff detail assignees = %+v", d.Assignees)
	}
	if d := e.detail(t, e.head2, tk.ID); len(d.Assignees) != 2 {
		t.Fatalf("head detail assignees = %+v", d.Assignees)
	}
}

func TestListTasks_OverdueComputedPerAssignee(t *testing.T) {
	e := setup(t)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	future := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	third := testdb.CreateUser(t, e.pool, contract.RoleStaff, &e.division)

	late := e.createTask(t, e.head, map[string]any{"due_at": past}, e.staff, e.staff2, third)
	e.forceStatus(t, late.ID, e.staff2.ID, task.StatusDone)
	e.forceStatus(t, late.ID, third.ID, task.StatusCancelled)
	upcoming := e.createTask(t, e.head, map[string]any{"due_at": future}, e.staff)
	noDue := e.createTask(t, e.head, nil, e.staff)

	tasks := e.list(t, e.head, task.ScopeDivision)
	overdue := func(taskID, userID uuid.UUID) bool {
		tk, ok := findTask(tasks, taskID)
		if !ok {
			t.Fatalf("task %s missing", taskID)
		}
		a, ok := findAssignee(tk, userID)
		if !ok {
			t.Fatalf("assignee %s missing", userID)
		}
		return a.Overdue
	}
	if !overdue(late.ID, e.staff.ID) {
		t.Fatal("open assignee past due is not overdue")
	}
	if overdue(late.ID, e.staff2.ID) || overdue(late.ID, third.ID) {
		t.Fatal("done or cancelled assignee is overdue")
	}
	if overdue(upcoming.ID, e.staff.ID) || overdue(noDue.ID, e.staff.ID) {
		t.Fatal("task without past due date is overdue")
	}

	e.mustSetStatus(t, e.head, upcoming.ID, e.staff.ID, task.StatusCancelled, nil)
	if _, err := e.pool.Exec(t.Context(), "update tasks set due_at = now() - interval '1 minute' where id = $1", noDue.ID); err != nil {
		t.Fatalf("move due date: %v", err)
	}
	d := e.detail(t, e.staff, noDue.ID)
	if a, ok := findAssignee(d.Task, e.staff.ID); !ok || !a.Overdue {
		t.Fatalf("detail overdue = %+v", d.Assignees)
	}
}

func TestUpdateTask(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, map[string]any{"description": "awal", "due_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, e.staff)
	path := "/tasks/" + tk.ID.String()

	rec := e.do(t, e.head2, http.MethodPatch, path, map[string]any{"title": "Judul baru", "description": nil, "priority": "low", "due_at": nil})
	apitest.RequireStatus(t, rec, http.StatusOK)
	got := apitest.Decode[task.Task](t, rec)
	if got.Title != "Judul baru" || got.Description != nil || got.Priority != "low" || got.DueAt != nil || len(got.Assignees) != 1 {
		t.Fatalf("updated task = %+v", got)
	}

	rec = e.do(t, e.head, http.MethodPatch, path, map[string]any{"priority": "high"})
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[task.Task](t, rec); got.Title != "Judul baru" || got.Priority != "high" {
		t.Fatalf("partial update = %+v", got)
	}

	apitest.RequireError(t, e.do(t, e.staff, http.MethodPatch, path, map[string]any{"title": "x"}), http.StatusForbidden, "forbidden")
	for name, body := range map[string]any{
		"empty":         map[string]any{},
		"null title":    map[string]any{"title": nil},
		"blank title":   map[string]any{"title": " "},
		"null priority": map[string]any{"priority": nil},
		"bad priority":  map[string]any{"priority": "x"},
		"unknown field": map[string]any{"division_id": uuid.New()},
	} {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, e.do(t, e.head, http.MethodPatch, path, body), http.StatusBadRequest, "validation_error")
		})
	}

	e.mustSetStatus(t, e.head, tk.ID, e.staff.ID, task.StatusCancelled, nil)
	apitest.RequireError(t, e.do(t, e.head, http.MethodPatch, path, map[string]any{"title": "Lagi"}), http.StatusForbidden, "forbidden")
}

func TestComments(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	path := "/tasks/" + tk.ID.String() + "/comments"

	rec := e.do(t, e.staff, http.MethodPost, path, map[string]any{"body": "  Mulai dikerjakan  "})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	c := apitest.Decode[task.Comment](t, rec)
	if c.Body != "Mulai dikerjakan" || c.UserID != e.staff.ID || c.UserName == "" {
		t.Fatalf("comment = %+v", c)
	}
	apitest.RequireStatus(t, e.do(t, e.head2, http.MethodPost, path, map[string]any{"body": "Oke"}), http.StatusCreated)
	apitest.RequireError(t, e.do(t, e.staff, http.MethodPost, path, map[string]any{"body": "  "}), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.do(t, e.staff, http.MethodPost, path, map[string]any{"body": strings.Repeat("a", 5001)}), http.StatusBadRequest, "validation_error")

	d := e.detail(t, e.staff, tk.ID)
	if len(d.Comments) != 2 || d.Comments[0].UserID != e.staff.ID || d.Comments[1].UserID != e.head2.ID {
		t.Fatalf("comments = %+v", d.Comments)
	}
}

func TestGetTask_ListsActiveAttachmentsOnly(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	addFile := func(name string, revoked bool) uuid.UUID {
		id := uuid.New()
		var revokedAt *time.Time
		if revoked {
			now := time.Now()
			revokedAt = &now
		}
		_, err := e.pool.Exec(t.Context(),
			"insert into files (id, owner_id, original_name, storage_key, size_bytes, mime_type, revoked_at) values ($1, $2, $3, $4, 42, 'application/pdf', $5)",
			id, e.head.ID, name, "secret/"+id.String(), revokedAt)
		if err != nil {
			t.Fatalf("insert file: %v", err)
		}
		if _, err := e.pool.Exec(t.Context(), "insert into task_files (task_id, file_id) values ($1, $2)", tk.ID, id); err != nil {
			t.Fatalf("attach file: %v", err)
		}
		return id
	}
	active := addFile("laporan.pdf", false)
	addFile("lama.pdf", true)

	rec := e.do(t, e.staff, http.MethodGet, "/tasks/"+tk.ID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "secret/") || strings.Contains(rec.Body.String(), "storage_key") {
		t.Fatalf("storage key leaked: %s", rec.Body.String())
	}
	d := apitest.Decode[task.Detail](t, rec)
	if len(d.Files) != 1 || d.Files[0].ID != active || d.Files[0].OriginalName != "laporan.pdf" || d.Files[0].SizeBytes != 42 {
		t.Fatalf("files = %+v", d.Files)
	}
}

func TestCanView(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	inactiveStaff := testdb.CreateUser(t, e.pool, contract.RoleStaff, &e.division)
	tk2 := e.createTask(t, e.head, nil, inactiveStaff)
	if _, err := e.pool.Exec(t.Context(), "update users set is_active = false where id = $1", inactiveStaff.ID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	cases := []struct {
		name   string
		user   uuid.UUID
		taskID uuid.UUID
		want   bool
	}{
		{"creator head", e.head.ID, tk.ID, true},
		{"other head same division", e.head2.ID, tk.ID, true},
		{"assignee", e.staff.ID, tk.ID, true},
		{"unassigned staff", e.outsider.ID, tk.ID, false},
		{"other division head", e.otherHead.ID, tk.ID, false},
		{"admin", e.admin.ID, tk.ID, true},
		{"inactive assignee", inactiveStaff.ID, tk2.ID, false},
		{"unknown task", e.head.ID, uuid.New(), false},
		{"unknown user", uuid.New(), tk.ID, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := e.svc.CanView(t.Context(), tc.user, tc.taskID)
			if err != nil {
				t.Fatalf("CanView: %v", err)
			}
			if got != tc.want {
				t.Fatalf("CanView = %v, want %v", got, tc.want)
			}
		})
	}
}

var errNotifyFailed = errors.New("notify failed")

type failingNotifier struct {
	real *notify.Service
}

func (f failingNotifier) Notify(context.Context, []uuid.UUID, string, any) error {
	return errNotifyFailed
}

func (f failingNotifier) NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error {
	if err := f.real.NotifyTx(ctx, tx, userIDs, kind, payload); err != nil {
		return err
	}
	return errNotifyFailed
}

var _ contract.Notifier = failingNotifier{}

func TestCreateTask_NotifyFailureRollsBack(t *testing.T) {
	e := setup(t)
	pub := &fakePublisher{}
	svc := task.NewService(e.pool, pub, failingNotifier{real: notify.NewService(e.pool)})

	_, err := svc.Create(t.Context(), e.head, task.CreateInput{Title: "Gagal", AssigneeIDs: []uuid.UUID{e.staff.ID}})
	if !errors.Is(err, errNotifyFailed) {
		t.Fatalf("Create err = %v, want notify failure", err)
	}
	for _, table := range []string{"tasks", "task_assignees", "task_history", "notifications"} {
		if n := testdb.Count(t, e.pool, "select count(*) from "+table); n != 0 {
			t.Fatalf("%s rows = %d after failed notify, want 0", table, n)
		}
	}
	if len(pub.byKind(task.EventAssigned)) != 0 {
		t.Fatal("task.assigned published for rolled back task")
	}
}

func TestUpdateStatus_NotifyFailureRollsBack(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff)
	pub := &fakePublisher{}
	svc := task.NewService(e.pool, pub, failingNotifier{real: notify.NewService(e.pool)})
	historyBefore := testdb.Count(t, e.pool, "select count(*) from task_history")
	notificationsBefore := testdb.Count(t, e.pool, "select count(*) from notifications")

	_, err := svc.UpdateStatus(t.Context(), e.staff, tk.ID, e.staff.ID, task.StatusInput{Status: task.StatusInProgress})
	if !errors.Is(err, errNotifyFailed) {
		t.Fatalf("UpdateStatus err = %v, want notify failure", err)
	}
	if got := e.statusOf(t, tk.ID, e.staff.ID); got != task.StatusAssigned {
		t.Fatalf("status = %s after failed notify, want assigned", got)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from task_history"); n != historyBefore {
		t.Fatalf("history rows = %d, want %d", n, historyBefore)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications"); n != notificationsBefore {
		t.Fatalf("notifications = %d, want %d", n, notificationsBefore)
	}
	if len(pub.byKind(task.EventUpdated)) != 0 {
		t.Fatal("task.updated published for rolled back change")
	}
}

func TestComments_AllowedWhenAllAssigneesFinal(t *testing.T) {
	e := setup(t)
	tk := e.createTask(t, e.head, nil, e.staff, e.staff2)
	e.forceStatus(t, tk.ID, e.staff.ID, task.StatusDone)
	e.forceStatus(t, tk.ID, e.staff2.ID, task.StatusCancelled)
	path := "/tasks/" + tk.ID.String() + "/comments"

	apitest.RequireError(t, e.do(t, e.head, http.MethodPatch, "/tasks/"+tk.ID.String(), map[string]any{"title": "Lagi"}), http.StatusForbidden, "forbidden")
	for _, actor := range []contract.Actor{e.staff, e.staff2, e.head, e.head2} {
		apitest.RequireStatus(t, e.do(t, actor, http.MethodPost, path, map[string]any{"body": "Catatan penutup"}), http.StatusCreated)
	}
	if d := e.detail(t, e.staff, tk.ID); len(d.Comments) != 4 {
		t.Fatalf("comments = %d, want 4", len(d.Comments))
	}
}
