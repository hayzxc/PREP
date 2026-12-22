package file_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/file/commitfault"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
	"inventaris-kantor.local/internal/task"
)

func requireEnv(t *testing.T, name string) string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		t.Fatalf("%s belum di-set. Muat deploy/.env dan jalankan docker compose -f deploy/docker-compose.dev.yml up -d.", name)
	}
	return v
}

func newS3Storage(t *testing.T, bucket string) *file.S3Storage {
	t.Helper()
	st, err := file.NewS3Storage(file.S3Config{
		Endpoint:  requireEnv(t, "S3_ENDPOINT"),
		Bucket:    bucket,
		AccessKey: requireEnv(t, "S3_ACCESS_KEY"),
		SecretKey: requireEnv(t, "S3_SECRET_KEY"),
	})
	if err != nil {
		t.Fatalf("new s3 storage: %v", err)
	}
	if err := st.EnsureBucket(t.Context()); err != nil {
		t.Fatalf("ensure bucket: %v", err)
	}
	return st
}

func eicar() []byte {
	parts := []string{
		"X5O!P%@AP[4", `\PZX54(P^)`, "7CC)7}$", "EICAR-", "STANDARD-", "ANTIVIRUS-", "TEST-", "FILE!", "$H+H*",
	}
	return []byte(strings.Join(parts, ""))
}

type fakeMessenger struct {
	pool      *pgxpool.Pool
	failPost  bool
	onPost    func()
	mu        sync.Mutex
	announced []int64
}

func dmKey(a, b uuid.UUID) string {
	x, y := a.String(), b.String()
	if y < x {
		x, y = y, x
	}
	return x + ":" + y
}

func (m *fakeMessenger) EnsureDM(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) (uuid.UUID, error) {
	key := dmKey(a, b)
	var id uuid.UUID
	err := tx.QueryRow(ctx, "select id from conversations where dm_key = $1", key).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	id = uuid.New()
	if _, err := tx.Exec(ctx, "insert into conversations (id, type, dm_key) values ($1, 'dm', $2)", id, key); err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, "insert into conversation_members (conversation_id, user_id) values ($1, $2), ($1, $3)", id, a, b); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (m *fakeMessenger) CanPost(ctx context.Context, userID, conversationID uuid.UUID) (bool, error) {
	var ok bool
	err := m.pool.QueryRow(ctx,
		"select exists (select 1 from conversation_members where conversation_id = $1 and user_id = $2)",
		conversationID, userID).Scan(&ok)
	return ok, err
}

func (m *fakeMessenger) PostMessage(ctx context.Context, tx pgx.Tx, msg contract.NewMessage) (int64, bool, error) {
	if m.failPost {
		return 0, false, errors.New("post message failed")
	}
	if m.onPost != nil {
		m.onPost()
	}
	var id int64
	err := tx.QueryRow(ctx,
		`insert into messages (conversation_id, sender_id, body, client_msg_id) values ($1, $2, $3, $4)
		 on conflict (sender_id, conversation_id, client_msg_id) do nothing returning id`,
		msg.ConversationID, msg.SenderID, msg.Body, msg.ClientMsgID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx,
			"select id from messages where sender_id = $1 and conversation_id = $2 and client_msg_id = $3",
			msg.SenderID, msg.ConversationID, msg.ClientMsgID).Scan(&id)
		return id, false, err
	}
	return id, err == nil, err
}

func (m *fakeMessenger) Announce(ctx context.Context, messageID int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.announced = append(m.announced, messageID)
	return nil
}

func (m *fakeMessenger) announcedIDs() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]int64(nil), m.announced...)
}

type event struct {
	userIDs []uuid.UUID
	kind    string
	data    any
}

type spyPublisher struct {
	contract.StubPublisher
	mu     sync.Mutex
	events []event
	onSend func()
}

func (p *spyPublisher) ToUsers(_ context.Context, userIDs []uuid.UUID, eventType string, data any) {
	if p.onSend != nil {
		p.onSend()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, event{userIDs: userIDs, kind: eventType, data: data})
}

func (p *spyPublisher) all() []event {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]event(nil), p.events...)
}

type spyNotifier struct {
	fail    atomic.Bool
	mu      sync.Mutex
	events  []event
	nonTxed int
}

func (n *spyNotifier) Notify(context.Context, []uuid.UUID, string, any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.nonTxed++
	return errors.New("notify outside transaction")
}

func (n *spyNotifier) NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error {
	if n.fail.Load() {
		return errors.New("notify failed")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		if _, err := tx.Exec(ctx, "insert into notifications (id, user_id, type, payload) values ($1, $2, $3, $4)",
			uuid.New(), userID, kind, raw); err != nil {
			return err
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, event{userIDs: userIDs, kind: kind, data: payload})
	return nil
}

func (n *spyNotifier) all() []event {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]event(nil), n.events...)
}

func (n *spyNotifier) nonTxCalls() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.nonTxed
}

type spyAuditor struct {
	inner *audit.Service
	fail  atomic.Bool
	onLog func(context.Context, pgx.Tx) error
}

func (a *spyAuditor) Log(context.Context, *uuid.UUID, string, string, string, any) error {
	return errors.New("audit outside transaction")
}

func (a *spyAuditor) LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error {
	if a.fail.Load() {
		return errors.New("audit failed")
	}
	if a.onLog != nil {
		if err := a.onLog(ctx, tx); err != nil {
			return err
		}
	}
	return a.inner.LogTx(ctx, tx, actorID, action, targetType, targetID, detail)
}

type spyStorage struct {
	inner     file.Storage
	mu        sync.Mutex
	puts      []string
	deletes   []string
	beforePut func()
}

func (s *spyStorage) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, contentType string) error {
	s.mu.Lock()
	s.puts = append(s.puts, key)
	hook := s.beforePut
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	return s.inner.Put(ctx, key, body, size, contentType)
}

func (s *spyStorage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.inner.Get(ctx, key)
}

func (s *spyStorage) Delete(ctx context.Context, key string) error {
	s.mu.Lock()
	s.deletes = append(s.deletes, key)
	s.mu.Unlock()
	return s.inner.Delete(ctx, key)
}

func (s *spyStorage) putKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.puts...)
}

type options struct {
	maxUploadBytes int64
	clamAddr       string
	failPost       bool
	commitFault    commitfault.Mode
}

type env struct {
	pool      *pgxpool.Pool
	router    http.Handler
	storage   *spyStorage
	messenger *fakeMessenger
	publisher *spyPublisher
	notifier  *spyNotifier
	auditor   *spyAuditor
	tempDir   string
	division  uuid.UUID
	admin     contract.Actor
	head      contract.Actor
	staff     contract.Actor
}

func setup(t *testing.T, opts options) *env {
	t.Helper()
	pool := testdb.New(t)
	if opts.clamAddr == "" {
		opts.clamAddr = requireEnv(t, "CLAMAV_ADDR")
	}
	if opts.maxUploadBytes == 0 {
		opts.maxUploadBytes = 1 << 20
	}
	e := &env{
		pool:      pool,
		storage:   &spyStorage{inner: newS3Storage(t, requireEnv(t, "S3_BUCKET"))},
		messenger: &fakeMessenger{pool: pool, failPost: opts.failPost},
		publisher: &spyPublisher{},
		notifier:  &spyNotifier{},
		tempDir:   t.TempDir(),
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		puts := e.storage.putKeys()
		for _, key := range puts {
			if err := e.storage.inner.Delete(ctx, key); err != nil {
				t.Errorf("cleanup object %s: %v", key, err)
			}
		}
	})

	auditSvc := audit.NewService(pool)
	authSvc := auth.NewService(pool, auditSvc)
	e.auditor = &spyAuditor{inner: auditSvc}
	svcPool := pool
	if opts.commitFault != commitfault.Off {
		svcPool = commitfault.New(opts.commitFault).Pool(t, pool)
	}
	svc := file.NewService(svcPool, e.storage, file.NewClamAV(opts.clamAddr),
		file.Config{MaxUploadBytes: opts.maxUploadBytes, TempDir: e.tempDir},
		file.Deps{
			Messenger:  e.messenger,
			TaskAccess: task.NewService(pool, e.publisher, e.notifier),
			Publisher:  e.publisher,
			Notifier:   e.notifier,
			Auditor:    e.auditor,
		})

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	file.NewHandler(svc).Routes(r)
	e.router = r

	e.division = testdb.CreateDivision(t, pool, "Operasional")
	e.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.head = testdb.CreateUser(t, pool, contract.RoleHead, &e.division)
	e.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &e.division)
	return e
}

func (e *env) newStaff(t *testing.T) contract.Actor {
	t.Helper()
	return testdb.CreateUser(t, e.pool, contract.RoleStaff, &e.division)
}

type field struct {
	name, value string
}

type filePart struct {
	name    string
	content []byte
}

func multipartBody(t *testing.T, before []field, f *filePart, after []field) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	write := func(fields []field) {
		for _, fl := range fields {
			if err := mw.WriteField(fl.name, fl.value); err != nil {
				t.Fatalf("write field %s: %v", fl.name, err)
			}
		}
	}
	write(before)
	if f != nil {
		w, err := mw.CreateFormFile("file", f.name)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := w.Write(f.content); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}
	write(after)
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buf, mw.FormDataContentType()
}

func (e *env) uploadParts(t *testing.T, actor contract.Actor, before []field, f *filePart, after []field) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartBody(t, before, f, after)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/files", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", apitest.Origin)
	req.AddCookie(testdb.SessionCookie(t, e.pool, actor.ID))
	return apitest.Serve(t, e.router, req)
}

func (e *env) upload(t *testing.T, actor contract.Actor, fields []field, name string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	return e.uploadParts(t, actor, fields, &filePart{name: name, content: content}, nil)
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, nil, testdb.SessionCookie(t, e.pool, actor.ID))
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	return testdb.Count(t, e.pool, sql, args...)
}

func (e *env) requireNothingStored(t *testing.T) {
	t.Helper()
	if n := e.count(t, "select count(*) from files"); n != 0 {
		t.Fatalf("files = %d, want 0", n)
	}
	if n := e.count(t, "select count(*) from messages"); n != 0 {
		t.Fatalf("messages = %d, want 0", n)
	}
	puts := e.storage.putKeys()
	if len(puts) != 0 {
		t.Fatalf("storage puts = %v, want none", puts)
	}
	e.requireTempDirEmpty(t)
}

func (e *env) requireTempDirEmpty(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(e.tempDir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp dir has %d leftover files", len(entries))
	}
}

func (e *env) createChannel(t *testing.T, members ...contract.Actor) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := e.pool.Exec(t.Context(), "insert into conversations (id, type, name) values ($1, 'cross', 'Proyek')", id); err != nil {
		t.Fatalf("create channel: %v", err)
	}
	for _, m := range members {
		if _, err := e.pool.Exec(t.Context(), "insert into conversation_members (conversation_id, user_id) values ($1, $2)", id, m.ID); err != nil {
			t.Fatalf("add channel member: %v", err)
		}
	}
	return id
}

func (e *env) createTask(t *testing.T, assignees map[uuid.UUID]string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := e.pool.Exec(t.Context(),
		"insert into tasks (id, created_by, division_id, title) values ($1, $2, $3, 'Laporan')",
		id, e.head.ID, e.division); err != nil {
		t.Fatalf("create task: %v", err)
	}
	for userID, status := range assignees {
		if _, err := e.pool.Exec(t.Context(),
			"insert into task_assignees (task_id, user_id, status) values ($1, $2, $3)", id, userID, status); err != nil {
			t.Fatalf("assign task: %v", err)
		}
	}
	return id
}

type uploadResponse struct {
	File       fileInfo `json:"file"`
	MessageIDs []int64  `json:"message_ids"`
}

type fileInfo struct {
	ID           uuid.UUID  `json:"id"`
	OwnerID      uuid.UUID  `json:"owner_id"`
	OriginalName string     `json:"original_name"`
	SizeBytes    int64      `json:"size_bytes"`
	MimeType     string     `json:"mime_type"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
	Recipients   *[]struct {
		UserID    uuid.UUID  `json:"user_id"`
		RevokedAt *time.Time `json:"revoked_at"`
	} `json:"recipients"`
	Downloads *[]struct {
		UserID       uuid.UUID `json:"user_id"`
		DownloadedAt time.Time `json:"downloaded_at"`
	} `json:"downloads"`
}

func (e *env) sendToUsers(t *testing.T, sender contract.Actor, recipients ...contract.Actor) uploadResponse {
	t.Helper()
	ids := make([]string, 0, len(recipients))
	for _, r := range recipients {
		ids = append(ids, r.ID.String())
	}
	rec := e.upload(t, sender, []field{
		{"recipient_ids", strings.Join(ids, ",")},
		{"client_msg_id", uuid.NewString()},
		{"body", "laporan terlampir"},
	}, "laporan.txt", []byte("isi laporan bulanan"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[uploadResponse](t, rec)
}

func (e *env) downloadPath(id uuid.UUID) string {
	return "/files/" + id.String() + "/download"
}

func (s *spyStorage) deleteKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deletes...)
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(raw)
}

func (s *spyStorage) setBeforePut(hook func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beforePut = hook
}

func (p *spyPublisher) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = nil
}
