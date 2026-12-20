package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/notify/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	KindMention           = "mention"
	KindFileReceived      = "file.received"
	KindTaskAssigned      = "task.assigned"
	KindTaskUpdated       = "task.updated"
	KindApprovalRequested = "approval.requested"
	KindApprovalUpdated   = "approval.updated"

	PageSize       = 50
	MaxReadIDs     = 200
	maxPayloadSize = 16 << 10
)

var _ contract.Notifier = (*Service)(nil)

type Service struct {
	q *store.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{q: store.New(pool)}
}

func knownKind(kind string) bool {
	switch kind {
	case KindMention, KindFileReceived, KindTaskAssigned, KindTaskUpdated, KindApprovalRequested, KindApprovalUpdated:
		return true
	default:
		return false
	}
}

func (s *Service) Notify(ctx context.Context, userIDs []uuid.UUID, kind string, payload any) error {
	return insert(ctx, s.q, userIDs, kind, payload)
}

func (s *Service) NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error {
	if tx == nil {
		return fmt.Errorf("notify %s: transaction is required", kind)
	}
	return insert(ctx, s.q.WithTx(tx), userIDs, kind, payload)
}

func insert(ctx context.Context, q *store.Queries, userIDs []uuid.UUID, kind string, payload any) error {
	if !knownKind(kind) {
		return fmt.Errorf("notify: unknown kind %q", kind)
	}
	recipients := unique(userIDs)
	if len(recipients) == 0 {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("notify %s: encode payload: %w", kind, err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		return fmt.Errorf("notify %s: payload must be a JSON object", kind)
	}
	if len(raw) > maxPayloadSize {
		return fmt.Errorf("notify %s: payload too large (%d bytes)", kind, len(raw))
	}
	ids := make([]uuid.UUID, len(recipients))
	for i := range ids {
		ids[i] = uuid.New()
	}
	err = q.InsertNotifications(ctx, store.InsertNotificationsParams{
		Ids:     ids,
		UserIds: recipients,
		Type:    kind,
		Payload: raw,
	})
	if err != nil {
		return fmt.Errorf("notify %s: insert: %w", kind, err)
	}
	return nil
}

type Notification struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

type Page struct {
	Items      []Notification `json:"items"`
	NextBefore *uuid.UUID     `json:"next_before"`
}

func (s *Service) List(ctx context.Context, actor contract.Actor, beforeParam string) (Page, error) {
	params := store.ListNotificationsParams{UserID: actor.ID, PageSize: PageSize}
	if beforeParam != "" {
		before, err := uuid.Parse(beforeParam)
		if err != nil {
			return Page{}, platform.Validation("Parameter before tidak valid.")
		}
		cursor, err := s.q.GetNotificationCursor(ctx, store.GetNotificationCursorParams{ID: before, UserID: actor.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return Page{}, platform.Validation("Parameter before tidak valid.")
		}
		if err != nil {
			return Page{}, fmt.Errorf("list notifications: cursor: %w", err)
		}
		params.BeforeCreatedAt = &cursor.CreatedAt
		params.BeforeID = &cursor.ID
	}
	rows, err := s.q.ListNotifications(ctx, params)
	if err != nil {
		return Page{}, fmt.Errorf("list notifications: %w", err)
	}
	page := Page{Items: make([]Notification, 0, len(rows))}
	for _, row := range rows {
		page.Items = append(page.Items, Notification{
			ID:        row.ID,
			Type:      row.Type,
			Payload:   json.RawMessage(row.Payload),
			ReadAt:    utcPtr(row.ReadAt),
			CreatedAt: row.CreatedAt.UTC(),
		})
	}
	if len(rows) == PageSize {
		last := rows[len(rows)-1].ID
		page.NextBefore = &last
	}
	return page, nil
}

func (s *Service) MarkRead(ctx context.Context, actor contract.Actor, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return platform.Validation("Daftar ids wajib diisi.")
	}
	if len(ids) > MaxReadIDs {
		return platform.Validation(fmt.Sprintf("Maksimal %d notifikasi sekaligus.", MaxReadIDs))
	}
	if _, err := s.q.MarkNotificationsRead(ctx, store.MarkNotificationsReadParams{UserID: actor.ID, Ids: unique(ids)}); err != nil {
		return fmt.Errorf("mark notifications read: %w", err)
	}
	return nil
}

func unique(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok || id == uuid.Nil {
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
