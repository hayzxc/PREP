package approval

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/approval/store"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"

	SubjectGeneral = "general"

	EventRequested = "approval.requested"
	EventUpdated   = "approval.updated"

	ScopeMine    = "mine"
	ScopeInbox   = "inbox"
	ScopeDecided = "decided"

	PageSize = 50

	maxTitleLength       = 200
	maxDescriptionLength = 10000
	maxNoteLength        = 2000

	reassignNote = "Penyetuju dialihkan ke kepala divisi atau admin."
)

var (
	errApproverRequired = platform.Validation("Pilih penyetuju.")
	errInvalidApprover  = platform.Validation("Penyetuju harus kepala divisi atau admin yang aktif.")
	errOtherDivision    = platform.Validation("Penyetuju harus kepala divisi Anda atau admin yang aktif.")
	errApproverFixed    = platform.Validation("Pengajuan kepala divisi diputuskan oleh admin, jadi penyetuju tidak bisa dipilih.")
	errAlreadyPending   = platform.Validation("Data ini masih punya pengajuan yang menunggu keputusan.")
	errInvalidCursor    = platform.Validation("Parameter before tidak valid.")
)

var (
	_ contract.Approvals          = (*Service)(nil)
	_ contract.ApprovalReassigner = (*Service)(nil)
)

type Service struct {
	pool      *pgxpool.Pool
	q         *store.Queries
	publisher contract.Publisher
	notifier  contract.Notifier
	handlers  map[string]contract.ApprovalHandler
}

func NewService(pool *pgxpool.Pool, publisher contract.Publisher, notifier contract.Notifier) *Service {
	return &Service{
		pool:      pool,
		q:         store.New(pool),
		publisher: publisher,
		notifier:  notifier,
		handlers:  map[string]contract.ApprovalHandler{},
	}
}

type Approval struct {
	ID                 uuid.UUID  `json:"id"`
	RequesterID        uuid.UUID  `json:"requester_id"`
	ApproverID         *uuid.UUID `json:"approver_id"`
	ApproverDivisionID *uuid.UUID `json:"approver_division_id"`
	SubjectType        string     `json:"subject_type"`
	SubjectID          *uuid.UUID `json:"subject_id"`
	Title              string     `json:"title"`
	Description        *string    `json:"description"`
	Status             string     `json:"status"`
	DecidedBy          *uuid.UUID `json:"decided_by"`
	DecidedAt          *time.Time `json:"decided_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type HistoryEntry struct {
	ID         int64     `json:"id"`
	ActorID    uuid.UUID `json:"actor_id"`
	ActorName  string    `json:"actor_name"`
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

type Detail struct {
	Approval
	History []HistoryEntry `json:"history"`
}

type Page struct {
	Items      []Approval `json:"items"`
	NextBefore *uuid.UUID `json:"next_before"`
}

type requestedEvent struct {
	ApprovalID  uuid.UUID `json:"approval_id"`
	RequesterID uuid.UUID `json:"requester_id"`
}

type updatedEvent struct {
	ApprovalID  uuid.UUID `json:"approval_id"`
	RequesterID uuid.UUID `json:"requester_id"`
	ActorID     uuid.UUID `json:"actor_id"`
	Status      string    `json:"status"`
}

func isApprover(actor contract.Actor, row store.Approval) bool {
	if row.RequesterID == actor.ID {
		return false
	}
	if row.ApproverID != nil && *row.ApproverID != actor.ID {
		return false
	}
	switch actor.Role {
	case contract.RoleAdmin:
		return true
	case contract.RoleHead:
		if row.ApproverDivisionID == nil {
			return row.ApproverID != nil
		}
		return actor.DivisionID != nil && *actor.DivisionID == *row.ApproverDivisionID
	default:
		return false
	}
}

func canApprove(role string) bool {
	return role == contract.RoleHead || role == contract.RoleAdmin
}

func canView(actor contract.Actor, row store.Approval) bool {
	if row.RequesterID == actor.ID || isApprover(actor, row) {
		return true
	}
	return row.DecidedBy != nil && *row.DecidedBy == actor.ID
}

func (s *Service) Handle(subjectType string, handler contract.ApprovalHandler) error {
	if subjectType == "" || subjectType == SubjectGeneral || handler == nil {
		return fmt.Errorf("approval: invalid handler for subject type %q", subjectType)
	}
	if _, ok := s.handlers[subjectType]; ok {
		return fmt.Errorf("approval: subject type %q already has a handler", subjectType)
	}
	s.handlers[subjectType] = handler
	return nil
}

func (s *Service) RequestTx(ctx context.Context, tx pgx.Tx, req contract.ApprovalRequest) (uuid.UUID, error) {
	if tx == nil {
		return uuid.Nil, errors.New("request approval: transaction is required")
	}
	if _, ok := s.handlers[req.SubjectType]; !ok {
		return uuid.Nil, fmt.Errorf("request approval: no handler for subject type %q", req.SubjectType)
	}
	if req.SubjectID == uuid.Nil {
		return uuid.Nil, errors.New("request approval: subject id is required")
	}
	row, err := s.insert(ctx, tx, req, &req.SubjectID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("request approval: %w", err)
	}
	return row.ID, nil
}

func (s *Service) Announce(ctx context.Context, approvalID uuid.UUID) error {
	row, err := s.q.GetApproval(ctx, approvalID)
	if err != nil {
		return fmt.Errorf("announce approval: %w", err)
	}
	approvers, err := approverIDs(ctx, s.q, row)
	if err != nil {
		return fmt.Errorf("announce approval: %w", err)
	}
	s.publisher.ToUsers(ctx, approvers, EventRequested, requestedEvent{ApprovalID: row.ID, RequesterID: row.RequesterID})
	return nil
}

func (s *Service) insert(ctx context.Context, tx pgx.Tx, req contract.ApprovalRequest, subjectID *uuid.UUID) (store.Approval, error) {
	switch req.Requester.Role {
	case contract.RoleStaff, contract.RoleHR, contract.RoleHead:
	default:
		return store.Approval{}, platform.ErrForbidden
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return store.Approval{}, platform.Validation("Judul wajib diisi.")
	}
	if utf8.RuneCountInString(title) > maxTitleLength {
		return store.Approval{}, platform.Validation(fmt.Sprintf("Judul maksimal %d karakter.", maxTitleLength))
	}
	description, err := cleanText(req.Description, "Keterangan", maxDescriptionLength)
	if err != nil {
		return store.Approval{}, err
	}
	q := s.q.WithTx(tx)
	if err := checkApprover(ctx, q, req); err != nil {
		return store.Approval{}, err
	}
	var approverDivisionID *uuid.UUID
	if req.ApproverInOwnDivision && req.Requester.Role != contract.RoleHead {
		approverDivisionID = req.Requester.DivisionID
	}
	row, err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID:                 uuid.New(),
		RequesterID:        req.Requester.ID,
		ApproverID:         req.ApproverID,
		ApproverDivisionID: approverDivisionID,
		SubjectType:        req.SubjectType,
		SubjectID:          subjectID,
		Title:              title,
		Description:        description,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Approval{}, errAlreadyPending
	}
	if err != nil {
		return store.Approval{}, fmt.Errorf("insert approval: %w", err)
	}
	err = q.InsertHistory(ctx, store.InsertHistoryParams{ApprovalID: row.ID, ActorID: row.RequesterID, ToStatus: StatusPending})
	if err != nil {
		return store.Approval{}, fmt.Errorf("insert history: %w", err)
	}
	approvers, err := approverIDs(ctx, q, row)
	if err != nil {
		return store.Approval{}, err
	}
	event := requestedEvent{ApprovalID: row.ID, RequesterID: row.RequesterID}
	if err := s.notifier.NotifyTx(ctx, tx, approvers, EventRequested, event); err != nil {
		return store.Approval{}, fmt.Errorf("notify approvers: %w", err)
	}
	return row, nil
}

func checkApprover(ctx context.Context, q *store.Queries, req contract.ApprovalRequest) error {
	if req.Requester.Role == contract.RoleHead {
		if req.ApproverID != nil {
			return errApproverFixed
		}
		return nil
	}
	if req.ApproverID == nil {
		return errApproverRequired
	}
	if *req.ApproverID == req.Requester.ID {
		return errInvalidApprover
	}
	candidate, err := q.LockApproverCandidate(ctx, *req.ApproverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInvalidApprover
	}
	if err != nil {
		return fmt.Errorf("load approver: %w", err)
	}
	if !candidate.IsActive || !canApprove(candidate.Role) {
		return errInvalidApprover
	}
	division := req.Requester.DivisionID
	if req.ApproverInOwnDivision && division != nil && candidate.Role == contract.RoleHead &&
		(candidate.DivisionID == nil || *candidate.DivisionID != *division) {
		return errOtherDivision
	}
	return nil
}

func approverIDs(ctx context.Context, q *store.Queries, row store.Approval) ([]uuid.UUID, error) {
	if row.ApproverID != nil {
		return []uuid.UUID{*row.ApproverID}, nil
	}
	ids, err := q.ListOpenApproverIDs(ctx, store.ListOpenApproverIDsParams{RequesterID: row.RequesterID, DivisionID: row.ApproverDivisionID})
	if err != nil {
		return nil, fmt.Errorf("list approvers: %w", err)
	}
	return ids, nil
}

func (s *Service) ReassignTx(ctx context.Context, tx pgx.Tx, userID, actorID uuid.UUID) ([]contract.ReassignedApproval, error) {
	if tx == nil {
		return nil, errors.New("reassign approvals: transaction is required")
	}
	q := s.q.WithTx(tx)
	rows, err := q.ReleaseIneligibleApprover(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("reassign approvals: release: %w", err)
	}
	pending, note := StatusPending, reassignNote
	out := make([]contract.ReassignedApproval, 0, len(rows))
	for _, row := range rows {
		err := q.InsertHistory(ctx, store.InsertHistoryParams{
			ApprovalID: row.ID,
			ActorID:    actorID,
			FromStatus: &pending,
			ToStatus:   pending,
			Note:       &note,
		})
		if err != nil {
			return nil, fmt.Errorf("reassign approvals: insert history: %w", err)
		}
		approvers, err := approverIDs(ctx, q, row)
		if err != nil {
			return nil, fmt.Errorf("reassign approvals: %w", err)
		}
		event := requestedEvent{ApprovalID: row.ID, RequesterID: row.RequesterID}
		if err := s.notifier.NotifyTx(ctx, tx, approvers, EventRequested, event); err != nil {
			return nil, fmt.Errorf("reassign approvals: notify approvers: %w", err)
		}
		out = append(out, contract.ReassignedApproval{
			ApprovalID:       row.ID,
			RequesterID:      row.RequesterID,
			FormerApproverID: userID,
			ActorID:          actorID,
			ApproverIDs:      approvers,
		})
	}
	return out, nil
}

func (s *Service) AnnounceReassigned(ctx context.Context, reassigned []contract.ReassignedApproval) {
	for _, r := range reassigned {
		s.publisher.ToUsers(ctx, r.ApproverIDs, EventRequested, requestedEvent{ApprovalID: r.ApprovalID, RequesterID: r.RequesterID})
		s.publisher.ToUsers(ctx, []uuid.UUID{r.RequesterID, r.FormerApproverID}, EventUpdated, updatedEvent{
			ApprovalID:  r.ApprovalID,
			RequesterID: r.RequesterID,
			ActorID:     r.ActorID,
			Status:      StatusPending,
		})
	}
}

type CreateInput struct {
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	ApproverID  *uuid.UUID `json:"approver_id"`
}

func (s *Service) Create(ctx context.Context, actor contract.Actor, in CreateInput) (Approval, error) {
	var row store.Approval
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		row, err = s.insert(ctx, tx, contract.ApprovalRequest{
			Requester:   actor,
			ApproverID:  in.ApproverID,
			SubjectType: SubjectGeneral,
			Title:       in.Title,
			Description: in.Description,
		}, nil)
		return err
	})
	if err != nil {
		return Approval{}, fmt.Errorf("create approval: %w", err)
	}
	if err := s.Announce(ctx, row.ID); err != nil {
		slog.ErrorContext(ctx, "announce approval", "approval_id", row.ID, "error", err)
	}
	return view(row), nil
}

func (s *Service) List(ctx context.Context, actor contract.Actor, scope, beforeParam string) (Page, error) {
	if scope == "" {
		scope = ScopeMine
	}
	var beforeCreatedAt *time.Time
	var beforeID *uuid.UUID
	if beforeParam != "" {
		id, err := uuid.Parse(beforeParam)
		if err != nil {
			return Page{}, errInvalidCursor
		}
		cursor, err := s.load(ctx, actor, id)
		if errors.Is(err, platform.ErrNotFound) {
			return Page{}, errInvalidCursor
		}
		if err != nil {
			return Page{}, fmt.Errorf("list approvals: cursor: %w", err)
		}
		beforeCreatedAt, beforeID = &cursor.CreatedAt, &cursor.ID
	}
	var rows []store.Approval
	var err error
	switch scope {
	case ScopeMine:
		rows, err = s.q.ListRequested(ctx, store.ListRequestedParams{
			UserID:          actor.ID,
			BeforeCreatedAt: beforeCreatedAt,
			BeforeID:        beforeID,
			PageSize:        PageSize,
		})
	case ScopeInbox, ScopeDecided:
		rows, err = s.q.ListForApprover(ctx, store.ListForApproverParams{
			UserID:          actor.ID,
			Pending:         scope == ScopeInbox,
			Role:            actor.Role,
			DivisionID:      actor.DivisionID,
			BeforeCreatedAt: beforeCreatedAt,
			BeforeID:        beforeID,
			PageSize:        PageSize,
		})
	default:
		return Page{}, platform.Validation("Parameter scope harus mine, inbox, atau decided.")
	}
	if err != nil {
		return Page{}, fmt.Errorf("list approvals: %w", err)
	}
	page := Page{Items: make([]Approval, 0, len(rows))}
	for _, row := range rows {
		page.Items = append(page.Items, view(row))
	}
	if len(rows) == PageSize {
		last := rows[len(rows)-1].ID
		page.NextBefore = &last
	}
	return page, nil
}

func (s *Service) load(ctx context.Context, actor contract.Actor, id uuid.UUID) (store.Approval, error) {
	row, err := s.q.GetApproval(ctx, id)
	return visible(actor, row, err)
}

func visible(actor contract.Actor, row store.Approval, err error) (store.Approval, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Approval{}, platform.ErrNotFound
	}
	if err != nil {
		return store.Approval{}, fmt.Errorf("get approval: %w", err)
	}
	if !canView(actor, row) {
		return store.Approval{}, platform.ErrNotFound
	}
	return row, nil
}

func (s *Service) Get(ctx context.Context, actor contract.Actor, id uuid.UUID) (Detail, error) {
	row, err := s.load(ctx, actor, id)
	if err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, row)
}

func (s *Service) detail(ctx context.Context, row store.Approval) (Detail, error) {
	rows, err := s.q.ListHistory(ctx, row.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("list approval history: %w", err)
	}
	d := Detail{Approval: view(row), History: make([]HistoryEntry, 0, len(rows))}
	for _, h := range rows {
		d.History = append(d.History, HistoryEntry{
			ID:         h.ID,
			ActorID:    h.ActorID,
			ActorName:  h.ActorName,
			FromStatus: h.FromStatus,
			ToStatus:   h.ToStatus,
			Note:       h.Note,
			CreatedAt:  h.CreatedAt.UTC(),
		})
	}
	return d, nil
}

type DecisionInput struct {
	Status string  `json:"status"`
	Note   *string `json:"note"`
}

func (s *Service) Decide(ctx context.Context, actor contract.Actor, id uuid.UUID, in DecisionInput) (Detail, error) {
	check := func(actor contract.Actor, row store.Approval) error {
		if !isApprover(actor, row) {
			return platform.ErrForbidden
		}
		return nil
	}
	if in.Status != StatusApproved && in.Status != StatusRejected {
		return Detail{}, platform.Validation("Keputusan harus approved atau rejected.")
	}
	note, err := cleanText(in.Note, "Catatan", maxNoteLength)
	if err != nil {
		return Detail{}, err
	}
	if in.Status == StatusRejected && note == nil {
		return Detail{}, platform.Validation("Catatan wajib diisi saat menolak.")
	}
	return s.closeApproval(ctx, actor, id, in.Status, note, check)
}

func (s *Service) Cancel(ctx context.Context, actor contract.Actor, id uuid.UUID) (Detail, error) {
	return s.closeApproval(ctx, actor, id, StatusCancelled, nil, func(actor contract.Actor, row store.Approval) error {
		if row.RequesterID != actor.ID {
			return platform.ErrForbidden
		}
		return nil
	})
}

func (s *Service) closeApproval(ctx context.Context, actor contract.Actor, id uuid.UUID, status string, note *string, check func(contract.Actor, store.Approval) error) (Detail, error) {
	var row store.Approval
	var approvers []uuid.UUID
	var event updatedEvent
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		actor, err := lockUsers(ctx, q, actor, id)
		if err != nil {
			return err
		}
		cur, err := q.GetApprovalForUpdate(ctx, id)
		cur, err = visible(actor, cur, err)
		if err != nil {
			return err
		}
		if err := check(actor, cur); err != nil {
			return err
		}
		if cur.Status != StatusPending {
			return platform.ErrInvalidTransition
		}
		if status == StatusCancelled {
			row, err = q.SetCancelled(ctx, id)
		} else {
			row, err = q.SetDecision(ctx, store.SetDecisionParams{ID: id, Status: status, DecidedBy: &actor.ID})
		}
		if err != nil {
			return fmt.Errorf("set status: %w", err)
		}
		err = q.InsertHistory(ctx, store.InsertHistoryParams{
			ApprovalID: id,
			ActorID:    actor.ID,
			FromStatus: &cur.Status,
			ToStatus:   status,
			Note:       note,
		})
		if err != nil {
			return fmt.Errorf("insert history: %w", err)
		}
		if err := s.runHandler(ctx, tx, row, actor.ID, note); err != nil {
			return err
		}
		if approvers, err = approverIDs(ctx, q, row); err != nil {
			return err
		}
		recipients := []uuid.UUID{row.RequesterID}
		if status == StatusCancelled {
			recipients = approvers
		}
		event = updatedEvent{ApprovalID: id, RequesterID: row.RequesterID, ActorID: actor.ID, Status: status}
		if err := s.notifier.NotifyTx(ctx, tx, recipients, EventUpdated, event); err != nil {
			return fmt.Errorf("notify: %w", err)
		}
		return nil
	})
	if err != nil {
		return Detail{}, fmt.Errorf("close approval: %w", err)
	}
	s.publisher.ToUsers(ctx, append([]uuid.UUID{row.RequesterID}, approvers...), EventUpdated, event)
	return s.detail(ctx, row)
}

// lockUsers locks active admins before other users, like org.UpdateUser, and runs before the approval is locked:
// account changes lock approvals while they hold a user. Changing either order can deadlock with them.
func lockUsers(ctx context.Context, q *store.Queries, actor contract.Actor, approvalID uuid.UUID) (contract.Actor, error) {
	users, err := q.LockApprovalUsers(ctx, store.LockApprovalUsersParams{ActorID: actor.ID, ApprovalID: approvalID})
	if err != nil {
		return contract.Actor{}, fmt.Errorf("lock approval users: %w", err)
	}
	for _, u := range users {
		if u.ID == actor.ID && u.IsActive {
			actor.Role, actor.DivisionID = u.Role, u.DivisionID
			return actor, nil
		}
	}
	return contract.Actor{}, platform.ErrUnauthenticated
}

func (s *Service) runHandler(ctx context.Context, tx pgx.Tx, row store.Approval, actorID uuid.UUID, note *string) error {
	if row.SubjectID == nil {
		return nil
	}
	handler, ok := s.handlers[row.SubjectType]
	if !ok {
		return fmt.Errorf("no handler for subject type %q", row.SubjectType)
	}
	err := handler(ctx, tx, contract.ApprovalResult{
		ApprovalID:  row.ID,
		SubjectType: row.SubjectType,
		SubjectID:   *row.SubjectID,
		RequesterID: row.RequesterID,
		ActorID:     actorID,
		Status:      row.Status,
		Note:        note,
	})
	if err != nil {
		return fmt.Errorf("handle %s approval: %w", row.SubjectType, err)
	}
	return nil
}

func view(row store.Approval) Approval {
	var decidedAt *time.Time
	if row.DecidedAt != nil {
		v := row.DecidedAt.UTC()
		decidedAt = &v
	}
	return Approval{
		ID:                 row.ID,
		RequesterID:        row.RequesterID,
		ApproverID:         row.ApproverID,
		ApproverDivisionID: row.ApproverDivisionID,
		SubjectType:        row.SubjectType,
		SubjectID:          row.SubjectID,
		Title:              row.Title,
		Description:        row.Description,
		Status:             row.Status,
		DecidedBy:          row.DecidedBy,
		DecidedAt:          decidedAt,
		CreatedAt:          row.CreatedAt.UTC(),
	}
}

func cleanText(raw *string, label string, limit int) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	text := strings.TrimSpace(*raw)
	if text == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(text) > limit {
		return nil, platform.Validation(fmt.Sprintf("%s maksimal %d karakter.", label, limit))
	}
	return &text, nil
}
