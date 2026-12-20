package task

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/task/store"
)

const (
	StatusAssigned   = "assigned"
	StatusInProgress = "in_progress"
	StatusReview     = "review"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"

	EventAssigned = "task.assigned"
	EventUpdated  = "task.updated"

	ScopeMine     = "mine"
	ScopeDivision = "division"
	ScopeAll      = "all"

	maxTitleLength       = 200
	maxDescriptionLength = 10000
	maxNoteLength        = 2000
	maxCommentLength     = 5000
	maxAssignees         = 100
)

var (
	errInvalidAssignees = platform.Validation("Penerima harus staff aktif di satu divisi. Kepala divisi hanya bisa memilih staff divisinya.")
	errTaskClosed       = platform.NewError(http.StatusForbidden, "forbidden", "Tugas yang semua penerimanya sudah selesai atau dibatalkan tidak bisa diubah.")
)

type transition struct {
	from, to, role string
}

var transitions = map[transition]struct{}{
	{StatusAssigned, StatusInProgress, contract.RoleStaff}: {},
	{StatusInProgress, StatusReview, contract.RoleStaff}:   {},
	{StatusReview, StatusDone, contract.RoleHead}:          {},
	{StatusReview, StatusInProgress, contract.RoleHead}:    {},
	{StatusAssigned, StatusCancelled, contract.RoleHead}:   {},
	{StatusInProgress, StatusCancelled, contract.RoleHead}: {},
	{StatusReview, StatusCancelled, contract.RoleHead}:     {},
}

func isRevision(from, to string) bool {
	return from == StatusReview && to == StatusInProgress
}

func managesTasks(role string) bool {
	return role == contract.RoleHead || role == contract.RoleAdmin
}

func transitionRole(role string) string {
	if managesTasks(role) {
		return contract.RoleHead
	}
	return role
}

func knownStatus(status string) bool {
	switch status {
	case StatusAssigned, StatusInProgress, StatusReview, StatusDone, StatusCancelled:
		return true
	default:
		return false
	}
}

var _ contract.TaskAccess = (*Service)(nil)

type Service struct {
	pool      *pgxpool.Pool
	q         *store.Queries
	publisher contract.Publisher
	notifier  contract.Notifier
}

func NewService(pool *pgxpool.Pool, publisher contract.Publisher, notifier contract.Notifier) *Service {
	return &Service{pool: pool, q: store.New(pool), publisher: publisher, notifier: notifier}
}

type Assignee struct {
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Overdue   bool      `json:"overdue"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Task struct {
	ID          uuid.UUID  `json:"id"`
	DivisionID  uuid.UUID  `json:"division_id"`
	CreatedBy   uuid.UUID  `json:"created_by"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	Priority    string     `json:"priority"`
	DueAt       *time.Time `json:"due_at"`
	CreatedAt   time.Time  `json:"created_at"`
	Assignees   []Assignee `json:"assignees"`
}

type Comment struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	UserName  string    `json:"user_name"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type HistoryEntry struct {
	ID         int64     `json:"id"`
	AssigneeID uuid.UUID `json:"assignee_id"`
	ActorID    uuid.UUID `json:"actor_id"`
	ActorName  string    `json:"actor_name"`
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

type Attachment struct {
	ID           uuid.UUID `json:"id"`
	OriginalName string    `json:"original_name"`
	SizeBytes    int64     `json:"size_bytes"`
}

type Detail struct {
	Task
	Comments []Comment      `json:"comments"`
	History  []HistoryEntry `json:"history"`
	Files    []Attachment   `json:"files"`
}

type assignedEvent struct {
	TaskID uuid.UUID `json:"task_id"`
}

type updatedEvent struct {
	TaskID uuid.UUID `json:"task_id"`
	UserID uuid.UUID `json:"user_id"`
	Status string    `json:"status"`
}

func (s *Service) CanView(ctx context.Context, userID, taskID uuid.UUID) (bool, error) {
	ok, err := s.q.CanViewTask(ctx, store.CanViewTaskParams{UserID: userID, TaskID: taskID})
	if err != nil {
		return false, fmt.Errorf("check task access: %w", err)
	}
	return ok, nil
}

func (s *Service) authorize(ctx context.Context, actor contract.Actor, taskID uuid.UUID) error {
	if !managesTasks(actor.Role) && actor.Role != contract.RoleStaff {
		return platform.ErrNotFound
	}
	ok, err := s.CanView(ctx, actor.ID, taskID)
	if err != nil {
		return err
	}
	if !ok {
		return platform.ErrNotFound
	}
	return nil
}

func (s *Service) List(ctx context.Context, actor contract.Actor, scope string) ([]Task, error) {
	if !managesTasks(actor.Role) && actor.Role != contract.RoleStaff {
		return nil, platform.ErrForbidden
	}
	if scope == "" {
		scope = ScopeMine
		if actor.Role == contract.RoleAdmin {
			scope = ScopeAll
		}
	}
	if scope != ScopeMine && scope != ScopeDivision && scope != ScopeAll {
		return nil, platform.Validation("Parameter scope harus mine, division, atau all.")
	}
	var rows []store.Task
	var err error
	switch {
	case (actor.Role == contract.RoleAdmin) != (scope == ScopeAll):
		return nil, platform.ErrForbidden
	case scope == ScopeAll:
		rows, err = s.q.ListAllTasks(ctx)
	case actor.Role == contract.RoleStaff && scope == ScopeDivision:
		return nil, platform.ErrForbidden
	case actor.Role == contract.RoleStaff:
		rows, err = s.q.ListTasksAssignedTo(ctx, actor.ID)
	case actor.DivisionID == nil:
		return nil, platform.ErrForbidden
	case scope == ScopeDivision:
		rows, err = s.q.ListTasksInDivision(ctx, *actor.DivisionID)
	default:
		rows, err = s.q.ListTasksCreatedBy(ctx, store.ListTasksCreatedByParams{DivisionID: *actor.DivisionID, CreatedBy: actor.ID})
	}
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	tasks, err := s.withAssignees(ctx, s.q, actor, rows)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	return tasks, nil
}

func (s *Service) withAssignees(ctx context.Context, q *store.Queries, actor contract.Actor, rows []store.Task) ([]Task, error) {
	out := make([]Task, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	assignees, err := q.ListAssignees(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list assignees: %w", err)
	}
	byTask := make(map[uuid.UUID][]Assignee, len(rows))
	for _, a := range assignees {
		if actor.Role == contract.RoleStaff && a.UserID != actor.ID {
			continue
		}
		byTask[a.TaskID] = append(byTask[a.TaskID], Assignee{
			UserID:    a.UserID,
			Name:      a.Name,
			Status:    a.Status,
			Overdue:   a.Overdue,
			UpdatedAt: a.UpdatedAt.UTC(),
		})
	}
	for _, row := range rows {
		t := taskView(row)
		if list, ok := byTask[row.ID]; ok {
			t.Assignees = list
		}
		out = append(out, t)
	}
	return out, nil
}

func taskView(row store.Task) Task {
	var due *time.Time
	if row.DueAt != nil {
		v := row.DueAt.UTC()
		due = &v
	}
	return Task{
		ID:          row.ID,
		DivisionID:  row.DivisionID,
		CreatedBy:   row.CreatedBy,
		Title:       row.Title,
		Description: row.Description,
		Priority:    row.Priority,
		DueAt:       due,
		CreatedAt:   row.CreatedAt.UTC(),
		Assignees:   []Assignee{},
	}
}

func (s *Service) Get(ctx context.Context, actor contract.Actor, taskID uuid.UUID) (Detail, error) {
	if err := s.authorize(ctx, actor, taskID); err != nil {
		return Detail{}, err
	}
	var d Detail
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.GetTask(ctx, taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}
		tasks, err := s.withAssignees(ctx, q, actor, []store.Task{row})
		if err != nil {
			return err
		}
		d.Task = tasks[0]
		if d.Comments, err = listComments(ctx, q, taskID); err != nil {
			return err
		}
		if d.History, err = listHistory(ctx, q, actor, taskID); err != nil {
			return err
		}
		d.Files, err = listFiles(ctx, q, taskID)
		return err
	})
	if err != nil {
		return Detail{}, fmt.Errorf("get task detail: %w", err)
	}
	return d, nil
}

func listComments(ctx context.Context, q *store.Queries, taskID uuid.UUID) ([]Comment, error) {
	rows, err := q.ListComments(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	out := make([]Comment, 0, len(rows))
	for _, row := range rows {
		out = append(out, Comment{ID: row.ID, UserID: row.UserID, UserName: row.UserName, Body: row.Body, CreatedAt: row.CreatedAt.UTC()})
	}
	return out, nil
}

func listHistory(ctx context.Context, q *store.Queries, actor contract.Actor, taskID uuid.UUID) ([]HistoryEntry, error) {
	rows, err := q.ListHistory(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	out := make([]HistoryEntry, 0, len(rows))
	for _, row := range rows {
		if actor.Role == contract.RoleStaff && row.AssigneeID != actor.ID {
			continue
		}
		out = append(out, HistoryEntry{
			ID:         row.ID,
			AssigneeID: row.AssigneeID,
			ActorID:    row.ActorID,
			ActorName:  row.ActorName,
			FromStatus: row.FromStatus,
			ToStatus:   row.ToStatus,
			Note:       row.Note,
			CreatedAt:  row.CreatedAt.UTC(),
		})
	}
	return out, nil
}

func listFiles(ctx context.Context, q *store.Queries, taskID uuid.UUID) ([]Attachment, error) {
	rows, err := q.ListTaskFiles(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task files: %w", err)
	}
	out := make([]Attachment, 0, len(rows))
	for _, row := range rows {
		out = append(out, Attachment(row))
	}
	return out, nil
}

type CreateInput struct {
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	Priority    *string     `json:"priority"`
	DueAt       *time.Time  `json:"due_at"`
	AssigneeIDs []uuid.UUID `json:"assignee_ids"`
}

func (s *Service) Create(ctx context.Context, actor contract.Actor, in CreateInput) (Task, error) {
	if !managesTasks(actor.Role) || (actor.Role == contract.RoleHead && actor.DivisionID == nil) {
		return Task{}, platform.ErrForbidden
	}
	title, err := cleanTitle(in.Title)
	if err != nil {
		return Task{}, err
	}
	description, err := cleanDescription(in.Description)
	if err != nil {
		return Task{}, err
	}
	priority := "normal"
	if in.Priority != nil {
		if err := checkPriority(*in.Priority); err != nil {
			return Task{}, err
		}
		priority = *in.Priority
	}
	assignees, err := checkAssigneeIDs(in.AssigneeIDs)
	if err != nil {
		return Task{}, err
	}

	var row store.Task
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		candidates, err := q.LockAssigneeCandidates(ctx, assignees)
		if err != nil {
			return fmt.Errorf("load assignees: %w", err)
		}
		if len(candidates) != len(assignees) {
			return errInvalidAssignees
		}
		divisionID := actor.DivisionID
		if actor.Role == contract.RoleAdmin {
			divisionID = candidates[0].DivisionID
		}
		for _, c := range candidates {
			if c.Role != contract.RoleStaff || !c.IsActive || c.DivisionID == nil || divisionID == nil || *c.DivisionID != *divisionID {
				return errInvalidAssignees
			}
		}
		row, err = q.CreateTask(ctx, store.CreateTaskParams{
			ID:          uuid.New(),
			CreatedBy:   actor.ID,
			DivisionID:  *divisionID,
			Title:       title,
			Description: description,
			Priority:    priority,
			DueAt:       utcPtr(in.DueAt),
		})
		if err != nil {
			return fmt.Errorf("insert task: %w", err)
		}
		for _, userID := range assignees {
			if err := q.InsertAssignee(ctx, store.InsertAssigneeParams{TaskID: row.ID, UserID: userID}); err != nil {
				return fmt.Errorf("insert assignee: %w", err)
			}
			err := q.InsertHistory(ctx, store.InsertHistoryParams{
				TaskID:     row.ID,
				AssigneeID: userID,
				ActorID:    actor.ID,
				ToStatus:   StatusAssigned,
			})
			if err != nil {
				return fmt.Errorf("insert history: %w", err)
			}
		}
		if err := s.notifier.NotifyTx(ctx, tx, assignees, EventAssigned, assignedEvent{TaskID: row.ID}); err != nil {
			return fmt.Errorf("notify assignees: %w", err)
		}
		return nil
	})
	if err != nil {
		return Task{}, fmt.Errorf("create task: %w", err)
	}

	s.publisher.ToUsers(ctx, assignees, EventAssigned, assignedEvent{TaskID: row.ID})

	tasks, err := s.withAssignees(ctx, s.q, actor, []store.Task{row})
	if err != nil {
		return Task{}, fmt.Errorf("create task: %w", err)
	}
	return tasks[0], nil
}

type UpdateInput struct {
	Title       platform.Optional[string]    `json:"title"`
	Description platform.Optional[string]    `json:"description"`
	Priority    platform.Optional[string]    `json:"priority"`
	DueAt       platform.Optional[time.Time] `json:"due_at"`
}

func (s *Service) Update(ctx context.Context, actor contract.Actor, taskID uuid.UUID, in UpdateInput) (Task, error) {
	if err := s.authorize(ctx, actor, taskID); err != nil {
		return Task{}, err
	}
	if !managesTasks(actor.Role) {
		return Task{}, platform.ErrForbidden
	}
	if !in.Title.Set && !in.Description.Set && !in.Priority.Set && !in.DueAt.Set {
		return Task{}, platform.Validation("Tidak ada data yang diubah.")
	}
	var title string
	if in.Title.Set {
		if in.Title.Null {
			return Task{}, platform.Validation("Judul wajib diisi.")
		}
		t, err := cleanTitle(in.Title.Value)
		if err != nil {
			return Task{}, err
		}
		title = t
	}
	var description *string
	if in.Description.Set {
		d, err := cleanDescription(in.Description.Ptr())
		if err != nil {
			return Task{}, err
		}
		description = d
	}
	if in.Priority.Set {
		if in.Priority.Null {
			return Task{}, platform.Validation("Prioritas wajib diisi.")
		}
		if err := checkPriority(in.Priority.Value); err != nil {
			return Task{}, err
		}
	}

	var row store.Task
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetTaskForUpdate(ctx, taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}
		open, err := q.CountOpenAssignees(ctx, taskID)
		if err != nil {
			return fmt.Errorf("count open assignees: %w", err)
		}
		if open == 0 {
			return errTaskClosed
		}
		params := store.UpdateTaskParams{
			ID:          cur.ID,
			Title:       cur.Title,
			Description: cur.Description,
			Priority:    cur.Priority,
			DueAt:       cur.DueAt,
		}
		if in.Title.Set {
			params.Title = title
		}
		if in.Description.Set {
			params.Description = description
		}
		if in.Priority.Set {
			params.Priority = in.Priority.Value
		}
		if in.DueAt.Set {
			params.DueAt = utcPtr(in.DueAt.Ptr())
		}
		row, err = q.UpdateTask(ctx, params)
		if err != nil {
			return fmt.Errorf("update task row: %w", err)
		}
		return nil
	})
	if err != nil {
		return Task{}, fmt.Errorf("update task: %w", err)
	}
	tasks, err := s.withAssignees(ctx, s.q, actor, []store.Task{row})
	if err != nil {
		return Task{}, fmt.Errorf("update task: %w", err)
	}
	return tasks[0], nil
}

type StatusInput struct {
	Status string  `json:"status"`
	Note   *string `json:"note"`
}

func (s *Service) UpdateStatus(ctx context.Context, actor contract.Actor, taskID, assigneeID uuid.UUID, in StatusInput) (Assignee, error) {
	if err := s.authorize(ctx, actor, taskID); err != nil {
		return Assignee{}, err
	}
	if actor.Role == contract.RoleStaff && assigneeID != actor.ID {
		return Assignee{}, platform.ErrForbidden
	}
	if !knownStatus(in.Status) {
		return Assignee{}, platform.Validation("Status tidak dikenal.")
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return Assignee{}, err
	}

	event := updatedEvent{TaskID: taskID, UserID: assigneeID, Status: in.Status}
	var audience []uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		t, err := q.GetTaskForShare(ctx, taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}
		cur, err := q.GetAssigneeForUpdate(ctx, store.GetAssigneeForUpdateParams{TaskID: taskID, UserID: assigneeID})
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get assignee: %w", err)
		}
		if _, ok := transitions[transition{from: cur.Status, to: in.Status, role: transitionRole(actor.Role)}]; !ok {
			return platform.ErrInvalidTransition
		}
		if isRevision(cur.Status, in.Status) && note == nil {
			return platform.Validation("Catatan revisi wajib diisi.")
		}
		err = q.UpdateAssigneeStatus(ctx, store.UpdateAssigneeStatusParams{TaskID: taskID, UserID: assigneeID, Status: in.Status})
		if err != nil {
			return fmt.Errorf("update assignee status: %w", err)
		}
		err = q.InsertHistory(ctx, store.InsertHistoryParams{
			TaskID:     taskID,
			AssigneeID: assigneeID,
			ActorID:    actor.ID,
			FromStatus: &cur.Status,
			ToStatus:   in.Status,
			Note:       note,
		})
		if err != nil {
			return fmt.Errorf("insert history: %w", err)
		}
		reviewers, err := q.ListReviewers(ctx, store.ListReviewersParams{DivisionID: &t.DivisionID, CreatedBy: t.CreatedBy})
		if err != nil {
			return fmt.Errorf("list reviewers: %w", err)
		}
		audience = uniqueIDs(append([]uuid.UUID{assigneeID}, reviewers...))
		others := make([]uuid.UUID, 0, len(audience))
		for _, id := range audience {
			if id != actor.ID {
				others = append(others, id)
			}
		}
		if err := s.notifier.NotifyTx(ctx, tx, others, EventUpdated, event); err != nil {
			return fmt.Errorf("notify task parties: %w", err)
		}
		return nil
	})
	if err != nil {
		return Assignee{}, fmt.Errorf("update task status: %w", err)
	}

	s.publisher.ToUsers(ctx, audience, EventUpdated, event)

	rows, err := s.q.ListAssignees(ctx, []uuid.UUID{taskID})
	if err != nil {
		return Assignee{}, fmt.Errorf("update task status: list assignees: %w", err)
	}
	for _, a := range rows {
		if a.UserID == assigneeID {
			return Assignee{UserID: a.UserID, Name: a.Name, Status: a.Status, Overdue: a.Overdue, UpdatedAt: a.UpdatedAt.UTC()}, nil
		}
	}
	return Assignee{}, fmt.Errorf("update task status: assignee %s disappeared", assigneeID)
}

func (s *Service) AddComment(ctx context.Context, actor contract.Actor, taskID uuid.UUID, rawBody string) (Comment, error) {
	if err := s.authorize(ctx, actor, taskID); err != nil {
		return Comment{}, err
	}
	body := strings.TrimSpace(rawBody)
	if body == "" {
		return Comment{}, platform.Validation("Komentar wajib diisi.")
	}
	if utf8.RuneCountInString(body) > maxCommentLength {
		return Comment{}, platform.Validation(fmt.Sprintf("Komentar maksimal %d karakter.", maxCommentLength))
	}
	row, err := s.q.InsertComment(ctx, store.InsertCommentParams{ID: uuid.New(), TaskID: taskID, UserID: actor.ID, Body: body})
	if err != nil {
		return Comment{}, fmt.Errorf("insert comment: %w", err)
	}
	return Comment{ID: row.ID, UserID: row.UserID, UserName: row.UserName, Body: row.Body, CreatedAt: row.CreatedAt.UTC()}, nil
}

func cleanTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", platform.Validation("Judul wajib diisi.")
	}
	if utf8.RuneCountInString(title) > maxTitleLength {
		return "", platform.Validation(fmt.Sprintf("Judul maksimal %d karakter.", maxTitleLength))
	}
	return title, nil
}

func cleanDescription(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	d := strings.TrimSpace(*raw)
	if d == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(d) > maxDescriptionLength {
		return nil, platform.Validation(fmt.Sprintf("Deskripsi maksimal %d karakter.", maxDescriptionLength))
	}
	return &d, nil
}

func cleanNote(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	n := strings.TrimSpace(*raw)
	if n == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(n) > maxNoteLength {
		return nil, platform.Validation(fmt.Sprintf("Catatan maksimal %d karakter.", maxNoteLength))
	}
	return &n, nil
}

func checkPriority(p string) error {
	switch p {
	case "low", "normal", "high":
		return nil
	default:
		return platform.Validation("Prioritas harus low, normal, atau high.")
	}
}

func checkAssigneeIDs(ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, platform.Validation("Pilih minimal satu penerima.")
	}
	if len(ids) > maxAssignees {
		return nil, platform.Validation(fmt.Sprintf("Maksimal %d penerima.", maxAssignees))
	}
	if len(uniqueIDs(ids)) != len(ids) {
		return nil, platform.Validation("Penerima tidak boleh duplikat.")
	}
	return ids, nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}
