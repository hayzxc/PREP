package avatar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/avatar/store"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/platform"
)

const (
	MaxBytes    = 2 << 20
	contentType = "image/jpeg"
)

type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	storage file.Storage
	scanner file.Scanner
}

func NewService(pool *pgxpool.Pool, storage file.Storage, scanner file.Scanner) *Service {
	return &Service{pool: pool, q: store.New(pool), storage: storage, scanner: scanner}
}

type Result struct {
	AvatarID *uuid.UUID `json:"avatar_id"`
}

func storageKey(id uuid.UUID) string {
	return "avatar-" + id.String()
}

func (s *Service) Set(ctx context.Context, actor contract.Actor, raw []byte) (Result, error) {
	if err := s.scan(ctx, actor, raw); err != nil {
		return Result{}, err
	}
	photo, err := normalize(raw)
	if err != nil {
		return Result{}, err
	}
	id := uuid.New()
	if err := s.storage.Put(ctx, storageKey(id), bytes.NewReader(photo), int64(len(photo)), contentType); err != nil {
		return Result{}, fmt.Errorf("store avatar: %w", err)
	}
	if err := s.replace(ctx, actor.ID, &id); err != nil {
		s.deleteObject(ctx, id)
		return Result{}, err
	}
	return Result{AvatarID: &id}, nil
}

func (s *Service) Remove(ctx context.Context, actor contract.Actor) error {
	return s.replace(ctx, actor.ID, nil)
}

func (s *Service) replace(ctx context.Context, userID uuid.UUID, next *uuid.UUID) error {
	var previous *uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		previous, err = q.GetAvatarIDForUpdate(ctx, userID)
		if err != nil {
			return fmt.Errorf("lock avatar: %w", err)
		}
		if err := q.SetAvatarID(ctx, store.SetAvatarIDParams{ID: userID, AvatarID: next}); err != nil {
			return fmt.Errorf("save avatar: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("replace avatar: %w", err)
	}
	if previous != nil {
		s.deleteObject(ctx, *previous)
	}
	return nil
}

func (s *Service) Open(ctx context.Context, userID uuid.UUID) (io.ReadCloser, error) {
	id, err := s.q.GetAvatarID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && id == nil) {
		return nil, platform.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get avatar: %w", err)
	}
	body, err := s.storage.Get(ctx, storageKey(*id))
	if errors.Is(err, file.ErrObjectNotFound) {
		return nil, platform.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open avatar: %w", err)
	}
	return body, nil
}

func (s *Service) scan(ctx context.Context, actor contract.Actor, raw []byte) error {
	err := s.scanner.Scan(ctx, bytes.NewReader(raw))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, file.ErrInfected):
		slog.WarnContext(ctx, "avatar rejected by scanner", "user_id", actor.ID, "error", err)
		return platform.ErrFileRejected
	case errors.Is(err, file.ErrScannerUnavailable):
		slog.ErrorContext(ctx, "scanner unavailable", "error", err)
		return platform.ErrScannerUnavailable
	default:
		return fmt.Errorf("scan avatar: %w", err)
	}
}

func (s *Service) deleteObject(ctx context.Context, id uuid.UUID) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), storageKey(id)); err != nil {
		slog.ErrorContext(ctx, "delete avatar object", "avatar_id", id, "error", err)
	}
}
