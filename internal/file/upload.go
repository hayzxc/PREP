package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	maxBodyLength     = 4000
	maxFileNameLength = 255

	taskStatusDone      = "done"
	taskStatusCancelled = "cancelled"
	conversationTypeDM  = "dm"
)

type UploadRequest struct {
	RecipientIDs   []uuid.UUID
	ConversationID *uuid.UUID
	TaskID         *uuid.UUID
	ClientMsgID    *uuid.UUID
	Body           string
}

type destination int

const (
	toUsers destination = iota + 1
	toChannel
	toTask
)

type Upload struct {
	svc   *Service
	actor contract.Actor
	req   UploadRequest
	dest  destination
	tmp   *os.File
	name  string
	size  int64
	mime  string
}

type replayError struct {
	messageID int64
}

func (e *replayError) Error() string {
	return fmt.Sprintf("message %d already exists for client_msg_id", e.messageID)
}

func (s *Service) Prepare(ctx context.Context, actor contract.Actor, req UploadRequest) (*Upload, error) {
	dest, err := validateRequest(actor, req)
	if err != nil {
		return nil, err
	}
	if err := s.authorize(ctx, actor, dest, req); err != nil {
		return nil, err
	}
	return &Upload{svc: s, actor: actor, req: req, dest: dest}, nil
}

func validateRequest(actor contract.Actor, req UploadRequest) (destination, error) {
	var dest destination
	count := 0
	if len(req.RecipientIDs) > 0 {
		dest = toUsers
		count++
	}
	if req.ConversationID != nil {
		dest = toChannel
		count++
	}
	if req.TaskID != nil {
		dest = toTask
		count++
	}
	if count != 1 {
		return 0, platform.Validation("Isi tepat satu tujuan: recipient_ids, conversation_id, atau task_id.")
	}
	if dest != toTask && (req.ClientMsgID == nil || *req.ClientMsgID == uuid.Nil) {
		return 0, platform.Validation("client_msg_id wajib untuk kiriman ke user atau channel.")
	}
	if !utf8.ValidString(req.Body) || utf8.RuneCountInString(req.Body) > maxBodyLength {
		return 0, platform.Validation(fmt.Sprintf("Teks pendamping maksimal %d karakter.", maxBodyLength))
	}
	if dest == toTask && req.Body != "" {
		return 0, platform.Validation("Teks pendamping hanya untuk kiriman ke user atau channel.")
	}
	if dest == toUsers {
		seen := make(map[uuid.UUID]struct{}, len(req.RecipientIDs))
		for _, id := range req.RecipientIDs {
			if id == actor.ID {
				return 0, platform.Validation("Tidak bisa mengirim file ke diri sendiri.")
			}
			if _, dup := seen[id]; dup {
				return 0, platform.Validation("Penerima tidak boleh duplikat.")
			}
			seen[id] = struct{}{}
		}
	}
	return dest, nil
}

func (s *Service) authorize(ctx context.Context, actor contract.Actor, dest destination, req UploadRequest) error {
	switch dest {
	case toUsers:
		active, err := s.q.ListActiveUserIDs(ctx, req.RecipientIDs)
		if err != nil {
			return fmt.Errorf("list recipients: %w", err)
		}
		if len(active) != len(req.RecipientIDs) {
			return platform.Validation("Penerima harus user aktif.")
		}
		return nil
	case toChannel:
		return s.authorizeChannel(ctx, actor, *req.ConversationID)
	case toTask:
		return s.authorizeTask(ctx, actor, *req.TaskID)
	default:
		return platform.Validation("Tujuan tidak valid.")
	}
}

func (s *Service) authorizeChannel(ctx context.Context, actor contract.Actor, conversationID uuid.UUID) error {
	ok, err := s.deps.Messenger.CanPost(ctx, actor.ID, conversationID)
	if err != nil {
		return fmt.Errorf("check conversation access: %w", err)
	}
	if !ok {
		return platform.ErrNotFound
	}
	typ, err := s.q.GetConversationType(ctx, conversationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get conversation: %w", err)
	}
	if typ == conversationTypeDM {
		return platform.Validation("conversation_id harus channel. Untuk DM, pakai recipient_ids.")
	}
	return nil
}

func (s *Service) authorizeTask(ctx context.Context, actor contract.Actor, taskID uuid.UUID) error {
	ok, err := s.deps.TaskAccess.CanView(ctx, actor.ID, taskID)
	if err != nil {
		return fmt.Errorf("check task access: %w", err)
	}
	if !ok {
		return platform.ErrNotFound
	}
	return checkTaskAttach(ctx, s.q, actor.ID, taskID)
}

func checkTaskAttach(ctx context.Context, q *store.Queries, userID, taskID uuid.UUID) error {
	divisionID, err := q.LockTaskDivision(ctx, taskID)
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock task: %w", err)
	}
	assignees, err := q.LockTaskAssignees(ctx, taskID)
	if err != nil {
		return fmt.Errorf("lock task assignees: %w", err)
	}
	open := false
	ownStatus := ""
	for _, a := range assignees {
		if isOpenStatus(a.Status) {
			open = true
		}
		if a.UserID == userID {
			ownStatus = a.Status
		}
	}
	if !open {
		return platform.ErrForbidden
	}
	manages, err := q.ManagesTasksOf(ctx, store.ManagesTasksOfParams{UserID: userID, DivisionID: &divisionID})
	if err != nil {
		return fmt.Errorf("check task manager: %w", err)
	}
	if manages || isOpenStatus(ownStatus) {
		return nil
	}
	return platform.ErrForbidden
}

func isOpenStatus(status string) bool {
	switch status {
	case "", taskStatusDone, taskStatusCancelled:
		return false
	default:
		return true
	}
}

func (u *Upload) Stage(name string, r io.Reader) error {
	if u.tmp != nil {
		return platform.Validation("Hanya satu file per upload.")
	}
	clean, err := cleanFileName(name)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(u.svc.cfg.TempDir, "upload-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	u.tmp = tmp
	limit := u.svc.cfg.MaxUploadBytes
	n, err := io.Copy(tmp, io.LimitReader(r, limit+1))
	if err != nil {
		return stageError(err)
	}
	if n > limit {
		return platform.ErrFileTooLarge
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind temp file: %w", err)
	}
	mt, err := mimetype.DetectReader(tmp)
	if err != nil {
		return fmt.Errorf("detect mime type: %w", err)
	}
	u.name = clean
	u.size = n
	u.mime = mt.String()
	return nil
}

func stageError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return platform.ErrFileTooLarge
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return platform.Validation("Upload terputus sebelum selesai.")
	}
	return fmt.Errorf("stage upload: %w", err)
}

func cleanFileName(raw string) (string, error) {
	if i := strings.LastIndexAny(raw, `/\`); i >= 0 {
		raw = raw[i+1:]
	}
	if !utf8.ValidString(raw) {
		return "", platform.Validation("Nama file tidak valid.")
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, raw))
	if name == "" || name == "." || name == ".." {
		return "", platform.Validation("Nama file wajib diisi.")
	}
	if utf8.RuneCountInString(name) > maxFileNameLength {
		return "", platform.Validation(fmt.Sprintf("Nama file maksimal %d karakter.", maxFileNameLength))
	}
	return name, nil
}

func (u *Upload) Discard() error {
	if u.tmp == nil {
		return nil
	}
	path := u.tmp.Name()
	cerr := u.tmp.Close()
	u.tmp = nil
	if err := os.Remove(path); err != nil {
		return errors.Join(cerr, fmt.Errorf("remove temp file: %w", err))
	}
	if cerr != nil {
		return fmt.Errorf("close temp file: %w", cerr)
	}
	return nil
}

func (u *Upload) Commit(ctx context.Context) (UploadResult, bool, error) {
	s := u.svc
	if u.tmp == nil {
		return UploadResult{}, false, platform.Validation("File wajib diisi.")
	}
	if err := u.scan(ctx); err != nil {
		return UploadResult{}, false, err
	}
	if err := s.authorize(ctx, u.actor, u.dest, u.req); err != nil {
		return UploadResult{}, false, err
	}
	if _, err := u.tmp.Seek(0, io.SeekStart); err != nil {
		return UploadResult{}, false, fmt.Errorf("rewind temp file: %w", err)
	}
	key := uuid.NewString()
	if err := s.storage.Put(ctx, key, u.tmp, u.size, u.mime); err != nil {
		return UploadResult{}, false, fmt.Errorf("store upload: %w", err)
	}
	result, err := u.persist(ctx, key)
	var replay *replayError
	if errors.As(err, &replay) {
		result, err := s.replayResult(ctx, u.actor, replay.messageID)
		return result, false, err
	}
	if err != nil {
		return UploadResult{}, false, err
	}
	u.announce(ctx, result)
	return result, true, nil
}

func (u *Upload) scan(ctx context.Context) error {
	if _, err := u.tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind temp file: %w", err)
	}
	err := u.svc.scanner.Scan(ctx, u.tmp)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInfected):
		slog.WarnContext(ctx, "upload rejected by scanner", "user_id", u.actor.ID, "error", err)
		return platform.ErrFileRejected
	case errors.Is(err, ErrScannerUnavailable):
		slog.ErrorContext(ctx, "scanner unavailable", "error", err)
		return platform.ErrScannerUnavailable
	default:
		return fmt.Errorf("scan upload: %w", err)
	}
}

func (u *Upload) persist(ctx context.Context, key string) (UploadResult, error) {
	s := u.svc
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
	defer cancel()
	result := UploadResult{MessageIDs: []int64{}}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockStorageKey(ctx, key); err != nil {
			return fmt.Errorf("lock storage key: %w", err)
		}
		if u.dest == toTask {
			if err := checkTaskAttach(ctx, q, u.actor.ID, *u.req.TaskID); err != nil {
				return err
			}
		}
		f, err := q.InsertFile(ctx, store.InsertFileParams{
			ID:           uuid.New(),
			OwnerID:      u.actor.ID,
			OriginalName: u.name,
			StorageKey:   key,
			SizeBytes:    u.size,
			MimeType:     u.mime,
		})
		if err != nil {
			return fmt.Errorf("insert file: %w", err)
		}
		switch u.dest {
		case toUsers:
			err = u.sendToUsers(ctx, tx, q, f, &result)
		case toChannel:
			err = u.postWithFile(ctx, tx, q, *u.req.ConversationID, f.ID, &result)
		case toTask:
			err = q.InsertTaskFile(ctx, store.InsertTaskFileParams{TaskID: *u.req.TaskID, FileID: f.ID})
			if err != nil {
				err = fmt.Errorf("insert task file: %w", err)
			}
		}
		if err != nil {
			return err
		}
		result.File, err = s.ownerInfo(ctx, q, f)
		return err
	})
	if err != nil && !s.savedDespiteError(ctx, key) {
		return UploadResult{}, fmt.Errorf("persist upload: %w", err)
	}
	return result, nil
}

// savedDespiteError resolves a failed transaction whose COMMIT may still have reached the database,
// and deletes the stored object only when no row refers to it.
func (s *Service) savedDespiteError(ctx context.Context, key string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	saved, err := s.storageKeySaved(ctx, key)
	if err != nil {
		slog.ErrorContext(ctx, "upload state unknown, object kept", "key", key, "error", err)
		return false
	}
	if !saved {
		s.deleteObject(ctx, key)
	}
	return saved
}

func (s *Service) storageKeySaved(ctx context.Context, key string) (bool, error) {
	// The lock waits for a COMMIT the server may still be processing after the connection was lost.
	if err := s.q.LockStorageKey(ctx, key); err != nil {
		return false, fmt.Errorf("wait for upload transaction: %w", err)
	}
	saved, err := s.q.StorageKeyExists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("check storage key: %w", err)
	}
	return saved, nil
}

func (u *Upload) sendToUsers(ctx context.Context, tx pgx.Tx, q *store.Queries, f store.File, result *UploadResult) error {
	for _, userID := range u.req.RecipientIDs {
		if err := q.InsertFileRecipient(ctx, store.InsertFileRecipientParams{FileID: f.ID, UserID: userID}); err != nil {
			return fmt.Errorf("insert file recipient: %w", err)
		}
	}
	for _, userID := range u.req.RecipientIDs {
		conversationID, err := u.svc.deps.Messenger.EnsureDM(ctx, tx, u.actor.ID, userID)
		if err != nil {
			return fmt.Errorf("ensure dm: %w", err)
		}
		if err := u.postWithFile(ctx, tx, q, conversationID, f.ID, result); err != nil {
			return err
		}
	}
	if err := u.svc.deps.Notifier.NotifyTx(ctx, tx, u.req.RecipientIDs, EventFileReceived, receivedEvent(u.actor.ID, f)); err != nil {
		return fmt.Errorf("notify recipients: %w", err)
	}
	return nil
}

func receivedEvent(senderID uuid.UUID, f store.File) fileEvent {
	return fileEvent{FileID: f.ID, SenderID: senderID, OriginalName: f.OriginalName}
}

func (u *Upload) postWithFile(ctx context.Context, tx pgx.Tx, q *store.Queries, conversationID, fileID uuid.UUID, result *UploadResult) error {
	messageID, created, err := u.svc.deps.Messenger.PostMessage(ctx, tx, contract.NewMessage{
		ConversationID: conversationID,
		SenderID:       u.actor.ID,
		ClientMsgID:    *u.req.ClientMsgID,
		Body:           u.req.Body,
	})
	if err != nil {
		return fmt.Errorf("post message: %w", err)
	}
	if !created {
		return &replayError{messageID: messageID}
	}
	if err := q.InsertMessageFile(ctx, store.InsertMessageFileParams{MessageID: messageID, FileID: fileID}); err != nil {
		return fmt.Errorf("insert message file: %w", err)
	}
	result.MessageIDs = append(result.MessageIDs, messageID)
	return nil
}

func (s *Service) replayResult(ctx context.Context, actor contract.Actor, messageID int64) (UploadResult, error) {
	fileID, err := s.q.GetMessageFileID(ctx, messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return UploadResult{}, platform.Validation("client_msg_id sudah dipakai untuk pesan lain.")
	}
	if err != nil {
		return UploadResult{}, fmt.Errorf("get replayed message file: %w", err)
	}
	f, err := s.q.GetFile(ctx, fileID)
	if err != nil {
		return UploadResult{}, fmt.Errorf("get replayed file: %w", err)
	}
	if f.OwnerID != actor.ID {
		return UploadResult{}, platform.Validation("client_msg_id sudah dipakai untuk pesan lain.")
	}
	info, err := s.ownerInfo(ctx, s.q, f)
	if err != nil {
		return UploadResult{}, err
	}
	messageIDs, err := s.q.ListFileMessageIDs(ctx, f.ID)
	if err != nil {
		return UploadResult{}, fmt.Errorf("list replayed messages: %w", err)
	}
	if messageIDs == nil {
		messageIDs = []int64{}
	}
	return UploadResult{File: info, MessageIDs: messageIDs}, nil
}

func (u *Upload) announce(ctx context.Context, result UploadResult) {
	s := u.svc
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), announceTimeout)
	defer cancel()
	for _, messageID := range result.MessageIDs {
		if err := s.deps.Messenger.Announce(ctx, messageID); err != nil {
			slog.ErrorContext(ctx, "announce file message", "message_id", messageID, "error", err)
		}
	}
	if u.dest != toUsers {
		return
	}
	event := fileEvent{FileID: result.File.ID, SenderID: u.actor.ID, OriginalName: result.File.OriginalName}
	s.deps.Publisher.ToUsers(ctx, u.req.RecipientIDs, EventFileReceived, event)
}
