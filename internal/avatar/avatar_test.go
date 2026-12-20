package avatar_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/avatar"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type memoryStorage struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (s *memoryStorage) Put(_ context.Context, key string, body io.ReadSeeker, _ int64, _ string) error {
	raw, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = raw
	return nil
}

func (s *memoryStorage) Get(_ context.Context, key string) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, ok := s.objects[key]
	if !ok {
		return nil, file.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}

func (s *memoryStorage) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func (s *memoryStorage) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.objects)
}

type fakeScanner struct {
	err error
}

func (s *fakeScanner) Scan(context.Context, io.Reader) error {
	return s.err
}

type env struct {
	pool    *pgxpool.Pool
	router  http.Handler
	storage *memoryStorage
	scanner *fakeScanner
	staff   contract.Actor
	other   contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{pool: pool, storage: &memoryStorage{objects: map[string][]byte{}}, scanner: &fakeScanner{}}
	authSvc := auth.NewService(pool, audit.NewService(pool))
	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	avatar.NewHandler(avatar.NewService(pool, e.storage, e.scanner)).Routes(r)
	e.router = r
	division := testdb.CreateDivision(t, pool, "Operasional")
	e.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &division)
	e.other = testdb.CreateUser(t, pool, contract.RoleStaff, &division)
	return e
}

func (e *env) upload(t *testing.T, actor contract.Actor, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "foto.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/me/avatar", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Origin", apitest.Origin)
	req.AddCookie(testdb.SessionCookie(t, e.pool, actor.ID))
	return apitest.Serve(t, e.router, req)
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, nil, testdb.SessionCookie(t, e.pool, actor.ID))
}

func photo(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return out.Bytes()
}

func avatarPath(actor contract.Actor) string {
	return "/users/" + actor.ID.String() + "/avatar"
}

func TestPROF01_UserReplacesOwnPhoto(t *testing.T) {
	e := setup(t)
	apitest.RequireError(t, e.do(t, e.other, http.MethodGet, avatarPath(e.staff)), http.StatusNotFound, "not_found")

	apitest.RequireStatus(t, e.upload(t, e.staff, photo(t, 600, 300)), http.StatusOK)
	first := apitest.Decode[avatar.Result](t, e.upload(t, e.staff, photo(t, 80, 120)))
	if first.AvatarID == nil || e.storage.count() != 1 {
		t.Fatalf("result = %+v, objects = %d", first, e.storage.count())
	}

	rec := e.do(t, e.other, http.MethodGet, avatarPath(e.staff))
	apitest.RequireStatus(t, rec, http.StatusOK)
	img, format, err := image.Decode(rec.Body)
	if err != nil || format != "jpeg" || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("avatar format = %s, err = %v", format, err)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from users where avatar_id is not null"); n != 1 {
		t.Fatalf("users with avatar = %d, want 1", n)
	}
}

func TestPROF02_UserRemovesOwnPhoto(t *testing.T) {
	e := setup(t)
	apitest.RequireStatus(t, e.upload(t, e.staff, photo(t, 50, 50)), http.StatusOK)
	apitest.RequireStatus(t, e.do(t, e.other, http.MethodDelete, "/me/avatar"), http.StatusNoContent)
	apitest.RequireStatus(t, e.do(t, e.other, http.MethodGet, avatarPath(e.staff)), http.StatusOK)

	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/me/avatar"), http.StatusNoContent)
	apitest.RequireError(t, e.do(t, e.staff, http.MethodGet, avatarPath(e.staff)), http.StatusNotFound, "not_found")
	if e.storage.count() != 0 {
		t.Fatalf("objects = %d, want 0", e.storage.count())
	}
}

func TestPROF03_UnsafePhotosRejected(t *testing.T) {
	e := setup(t)
	apitest.RequireError(t, e.upload(t, e.staff, []byte("<svg onload=alert(1)>")), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.upload(t, e.staff, photo(t, 5000, 4000)), http.StatusBadRequest, "validation_error")
	apitest.RequireError(t, e.upload(t, e.staff, bytes.Repeat([]byte{0}, avatar.MaxBytes+1)), http.StatusRequestEntityTooLarge, "file_too_large")

	e.scanner.err = fmt.Errorf("%w: test", file.ErrInfected)
	apitest.RequireError(t, e.upload(t, e.staff, photo(t, 50, 50)), http.StatusUnprocessableEntity, "file_rejected")
	e.scanner.err = file.ErrScannerUnavailable
	apitest.RequireError(t, e.upload(t, e.staff, photo(t, 50, 50)), http.StatusServiceUnavailable, "scanner_unavailable")
	if e.storage.count() != 0 {
		t.Fatalf("objects = %d, want 0", e.storage.count())
	}
}

func TestPROF04_PhotoRequiresLogin(t *testing.T) {
	e := setup(t)
	for method, path := range map[string]string{http.MethodGet: avatarPath(e.staff), http.MethodDelete: "/me/avatar", http.MethodPost: "/me/avatar"} {
		apitest.RequireError(t, apitest.Do(t, e.router, method, path, nil), http.StatusUnauthorized, "unauthenticated")
	}
}
