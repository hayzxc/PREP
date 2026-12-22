package avatar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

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

	maxConcurrentDecodes = 2
	saveTimeout          = 30 * time.Second
	cleanupTimeout       = 30 * time.Second
)

type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	storage file.Storage
	scanner file.Scanner
	decodes chan struct{}
}

func NewService(pool *pgxpool.Pool, storage file.Storage, scanner file.Scanner) *Service {
	return &Service{
		pool:    pool,
		q:       store.New(pool),
		storage: storage,
		scanner: scanner,
		decodes: make(chan struct{}, maxConcurrentDecodes),
	}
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
	photo, err := s.normalize(ctx, raw)
	if err != nil {
		return Result{}, err
	}
	id := uuid.New()
	if err := s.storage.Put(ctx, storageKey(id), bytes.NewReader(photo), int64(len(photo)), contentType); err != nil {
		return Result{}, fmt.Errorf("store avatar: %w", err)
	}
	if err := s.replace(ctx, actor.ID, &id); err != nil {
		return Result{}, err
	}
	return Result{AvatarID: &id}, nil
}

// normalize limits parallel decodes because one 16 megapixel photo can take over 100 MB of memory.
func (s *Service) normalize(ctx context.Context, raw []byte) ([]byte, error) {
	select {
	case s.decodes <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("wait to decode avatar: %w", ctx.Err())
	}
	defer func() { <-s.decodes }()
	return normalize(raw)
}

func (s *Service) Remove(ctx context.Context, actor contract.Actor) error {
	return s.replace(ctx, actor.ID, nil)
}

func (s *Service) replace(ctx context.Context, userID uuid.UUID, next *uuid.UUID) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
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
		if s.savedDespiteError(ctx, userID, previous, next) {
			return nil
		}
		return fmt.Errorf("replace avatar: %w", err)
	}
	if previous != nil {
		s.deleteObject(ctx, *previous)
	}
	return nil
}

// savedDespiteError resolves a failed transaction whose COMMIT may still have reached the database,
// and deletes only the photos the user no longer refers to.
func (s *Service) savedDespiteError(ctx context.Context, userID uuid.UUID, previous, next *uuid.UUID) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	// The row lock waits for a COMMIT the server may still be processing after the connection was lost.
	current, err := s.q.GetAvatarIDForUpdate(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "avatar state unknown, objects kept",
			"user_id", userID, "previous_avatar_id", previous, "next_avatar_id", next, "error", err)
		return false
	}
	for _, id := range []*uuid.UUID{previous, next} {
		if id != nil && !sameID(id, current) {
			s.deleteObject(ctx, *id)
		}
	}
	return sameID(next, current)
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) CurrentID(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	id, err := s.q.GetAvatarID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && id == nil) {
		return uuid.Nil, platform.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get avatar: %w", err)
	}
	return *id, nil
}

func (s *Service) Open(ctx context.Context, id uuid.UUID) (io.ReadCloser, error) {
	body, err := s.storage.Get(ctx, storageKey(id))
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
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.storage.Delete(ctx, storageKey(id)); err != nil {
		slog.ErrorContext(ctx, "delete avatar object", "avatar_id", id, "error", err)
	}
}
