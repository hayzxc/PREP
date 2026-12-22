package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	EventFileReceived          = "file.received"
	EventFileRevoked           = "file.revoked"
	ActionFileRevoked          = "file.revoked"
	ActionFileRecipientRevoked = "file.recipient_revoked"

	defaultMaxUploadBytes = 100 << 20
	persistTimeout        = 30 * time.Second
	announceTimeout       = 30 * time.Second
	cleanupTimeout        = 30 * time.Second
)

type Config struct {
	MaxUploadBytes int64
	TempDir        string
}

func ConfigFrom(cfg platform.Config) Config {
	return Config{MaxUploadBytes: cfg.MaxUploadMB << 20}
}

type Deps struct {
	Messenger  contract.Messenger
	TaskAccess contract.TaskAccess
	Publisher  contract.Publisher
	Notifier   contract.Notifier
	Auditor    contract.Auditor
}

type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	storage Storage
	scanner Scanner
	cfg     Config
	deps    Deps
}

func NewService(pool *pgxpool.Pool, storage Storage, scanner Scanner, cfg Config, deps Deps) *Service {
	if cfg.MaxUploadBytes <= 0 {
		cfg.MaxUploadBytes = defaultMaxUploadBytes
	}
	return &Service{pool: pool, q: store.New(pool), storage: storage, scanner: scanner, cfg: cfg, deps: deps}
}

func (s *Service) MaxUploadBytes() int64 {
	return s.cfg.MaxUploadBytes
}

type Recipient struct {
	UserID    uuid.UUID  `json:"user_id"`
	RevokedAt *time.Time `json:"revoked_at"`
}

type Download struct {
	UserID       uuid.UUID `json:"user_id"`
	DownloadedAt time.Time `json:"downloaded_at"`
}

type Info struct {
	ID           uuid.UUID    `json:"id"`
	OwnerID      uuid.UUID    `json:"owner_id"`
	OriginalName string       `json:"original_name"`
	SizeBytes    int64        `json:"size_bytes"`
	MimeType     string       `json:"mime_type"`
	CreatedAt    time.Time    `json:"created_at"`
	RevokedAt    *time.Time   `json:"revoked_at"`
	Recipients   *[]Recipient `json:"recipients,omitempty"`
	Downloads    *[]Download  `json:"downloads,omitempty"`
}

type UploadResult struct {
	File       Info    `json:"file"`
	MessageIDs []int64 `json:"message_ids"`
}

type fileEvent struct {
	FileID       uuid.UUID `json:"file_id"`
	SenderID     uuid.UUID `json:"sender_id"`
	OriginalName string    `json:"original_name"`
}

type revokedEvent struct {
	FileID uuid.UUID `json:"file_id"`
}

func (s *Service) Get(ctx context.Context, actor contract.Actor, id uuid.UUID) (Info, error) {
	f, err := s.loadAccessible(ctx, actor, id)
	if err != nil {
		return Info{}, err
	}
	if f.OwnerID != actor.ID {
		return baseInfo(f), nil
	}
	return s.ownerInfo(ctx, s.q, f)
}

type Content struct {
	Name     string
	Size     int64
	MimeType string
	Body     io.ReadCloser
}

func (s *Service) Open(ctx context.Context, actor contract.Actor, id uuid.UUID) (Content, error) {
	f, err := s.loadAccessible(ctx, actor, id)
	if err != nil {
		return Content{}, err
	}
	body, err := s.storage.Get(ctx, f.StorageKey)
	if err != nil {
		return Content{}, fmt.Errorf("open file %s: %w", f.ID, err)
	}
	if err := s.q.InsertFileDownload(ctx, store.InsertFileDownloadParams{FileID: f.ID, UserID: actor.ID}); err != nil {
		return Content{}, errors.Join(fmt.Errorf("record download: %w", err), body.Close())
	}
	return Content{Name: f.OriginalName, Size: f.SizeBytes, MimeType: f.MimeType, Body: body}, nil
}

func (s *Service) Revoke(ctx context.Context, actor contract.Actor, id uuid.UUID) error {
	f, err := s.loadOwned(ctx, actor, id)
	if err != nil {
		return err
	}
	var changed bool
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).RevokeFile(ctx, f.ID)
		if err != nil {
			return fmt.Errorf("update file: %w", err)
		}
		if n == 0 {
			return nil
		}
		changed = true
		if err := s.deps.Auditor.LogTx(ctx, tx, &actor.ID, ActionFileRevoked, "file", f.ID.String(), nil); err != nil {
			return fmt.Errorf("audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke file: %w", err)
	}
	if changed {
		s.announceRevoked(ctx, f)
	}
	return nil
}

func (s *Service) announceRevoked(ctx context.Context, f store.File) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), announceTimeout)
	defer cancel()
	userIDs, err := s.q.ListFileAudience(ctx, store.ListFileAudienceParams{FileID: f.ID, OwnerID: f.OwnerID})
	if err != nil {
		slog.ErrorContext(ctx, "announce file revocation", "file_id", f.ID, "error", err)
		return
	}
	if len(userIDs) > 0 {
		s.deps.Publisher.ToUsers(ctx, userIDs, EventFileRevoked, revokedEvent{FileID: f.ID})
	}
}

func (s *Service) RevokeRecipient(ctx context.Context, actor contract.Actor, id, userID uuid.UUID) error {
	f, err := s.loadOwned(ctx, actor, id)
	if err != nil {
		return err
	}
	_, err = s.q.GetFileRecipient(ctx, store.GetFileRecipientParams{FileID: f.ID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get file recipient: %w", err)
	}
	var changed bool
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).RevokeFileRecipient(ctx, store.RevokeFileRecipientParams{FileID: f.ID, UserID: userID})
		if err != nil {
			return fmt.Errorf("update file recipient: %w", err)
		}
		if n == 0 {
			return nil
		}
		changed = true
		detail := map[string]string{"user_id": userID.String()}
		if err := s.deps.Auditor.LogTx(ctx, tx, &actor.ID, ActionFileRecipientRevoked, "file", f.ID.String(), detail); err != nil {
			return fmt.Errorf("audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke file recipient: %w", err)
	}
	if changed {
		s.deps.Publisher.ToUsers(context.WithoutCancel(ctx), []uuid.UUID{userID}, EventFileRevoked, revokedEvent{FileID: f.ID})
	}
	return nil
}

func (s *Service) loadOwned(ctx context.Context, actor contract.Actor, id uuid.UUID) (store.File, error) {
	f, err := s.loadAccessible(ctx, actor, id)
	if err != nil {
		return store.File{}, err
	}
	if f.OwnerID != actor.ID {
		return store.File{}, platform.ErrForbidden
	}
	return f, nil
}

func (s *Service) loadAccessible(ctx context.Context, actor contract.Actor, id uuid.UUID) (store.File, error) {
	f, err := s.q.GetFile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.File{}, platform.ErrNotFound
	}
	if err != nil {
		return store.File{}, fmt.Errorf("get file: %w", err)
	}
	ok, err := s.canDownload(ctx, actor, f)
	if err != nil {
		return store.File{}, err
	}
	if !ok {
		return store.File{}, platform.ErrNotFound
	}
	return f, nil
}

func (s *Service) canDownload(ctx context.Context, actor contract.Actor, f store.File) (bool, error) {
	if f.OwnerID == actor.ID {
		return true, nil
	}
	if f.RevokedAt != nil {
		return false, nil
	}
	ok, err := s.q.HasRecipientOrChannelAccess(ctx, store.HasRecipientOrChannelAccessParams{FileID: f.ID, UserID: actor.ID})
	if err != nil {
		return false, fmt.Errorf("check file access: %w", err)
	}
	if ok {
		return true, nil
	}
	taskIDs, err := s.q.ListFileTaskIDs(ctx, f.ID)
	if err != nil {
		return false, fmt.Errorf("list file tasks: %w", err)
	}
	for _, taskID := range taskIDs {
		ok, err := s.deps.TaskAccess.CanView(ctx, actor.ID, taskID)
		if err != nil {
			return false, fmt.Errorf("check task access: %w", err)
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func baseInfo(f store.File) Info {
	return Info{
		ID:           f.ID,
		OwnerID:      f.OwnerID,
		OriginalName: f.OriginalName,
		SizeBytes:    f.SizeBytes,
		MimeType:     f.MimeType,
		CreatedAt:    f.CreatedAt.UTC(),
		RevokedAt:    utcPtr(f.RevokedAt),
	}
}

func (s *Service) ownerInfo(ctx context.Context, q *store.Queries, f store.File) (Info, error) {
	info := baseInfo(f)
	recipientRows, err := q.ListFileRecipients(ctx, f.ID)
	if err != nil {
		return Info{}, fmt.Errorf("list file recipients: %w", err)
	}
	recipients := make([]Recipient, 0, len(recipientRows))
	for _, row := range recipientRows {
		recipients = append(recipients, Recipient{UserID: row.UserID, RevokedAt: utcPtr(row.RevokedAt)})
	}
	downloadRows, err := q.ListFileDownloads(ctx, f.ID)
	if err != nil {
		return Info{}, fmt.Errorf("list file downloads: %w", err)
	}
	downloads := make([]Download, 0, len(downloadRows))
	for _, row := range downloadRows {
		downloads = append(downloads, Download{UserID: row.UserID, DownloadedAt: row.DownloadedAt.UTC()})
	}
	info.Recipients = &recipients
	info.Downloads = &downloads
	return info, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func (s *Service) deleteObject(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.storage.Delete(ctx, key); err != nil {
		slog.ErrorContext(ctx, "delete orphan upload object", "key", key, "error", err)
	}
}
