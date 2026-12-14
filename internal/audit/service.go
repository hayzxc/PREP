package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit/store"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const PageSize = 50

type Service struct {
	q *store.Queries
}

var _ contract.Auditor = (*Service)(nil)

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{q: store.New(pool)}
}

func (s *Service) Log(ctx context.Context, actorID *uuid.UUID, action, targetType, targetID string, detail any) error {
	return insert(ctx, s.q, actorID, action, targetType, targetID, detail)
}

func (s *Service) LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error {
	return insert(ctx, s.q.WithTx(tx), actorID, action, targetType, targetID, detail)
}

func insert(ctx context.Context, q *store.Queries, actorID *uuid.UUID, action, targetType, targetID string, detail any) error {
	var raw []byte
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return fmt.Errorf("encode audit detail: %w", err)
		}
		raw = b
	}
	err := q.InsertAuditLog(ctx, store.InsertAuditLogParams{
		ActorID:    actorID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     raw,
	})
	if err != nil {
		return fmt.Errorf("insert audit log %s: %w", action, err)
	}
	return nil
}

type Entry struct {
	ID         int64           `json:"id"`
	ActorID    *uuid.UUID      `json:"actor_id"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Detail     json.RawMessage `json:"detail"`
	CreatedAt  time.Time       `json:"created_at"`
}

type Page struct {
	Items      []Entry `json:"items"`
	NextBefore *int64  `json:"next_before"`
}

func (s *Service) List(ctx context.Context, actor contract.Actor, beforeParam string) (Page, error) {
	if actor.Role != contract.RoleAdmin {
		return Page{}, platform.ErrForbidden
	}
	var before *int64
	if beforeParam != "" {
		v, err := strconv.ParseInt(beforeParam, 10, 64)
		if err != nil || v <= 0 {
			return Page{}, platform.Validation("Parameter before harus bilangan bulat positif.")
		}
		before = &v
	}
	rows, err := s.q.ListAuditLogs(ctx, store.ListAuditLogsParams{Before: before, PageSize: PageSize})
	if err != nil {
		return Page{}, fmt.Errorf("list audit logs: %w", err)
	}
	page := Page{Items: make([]Entry, 0, len(rows))}
	for _, row := range rows {
		page.Items = append(page.Items, Entry{
			ID:         row.ID,
			ActorID:    row.ActorID,
			Action:     row.Action,
			TargetType: row.TargetType,
			TargetID:   row.TargetID,
			Detail:     json.RawMessage(row.Detail),
			CreatedAt:  row.CreatedAt.UTC(),
		})
	}
	if len(rows) == PageSize {
		last := rows[len(rows)-1].ID
		page.NextBefore = &last
	}
	return page, nil
}
