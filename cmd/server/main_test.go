package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const headPhrase = "kepala-rahasia"

type app struct {
	db     testdb.DB
	router http.Handler
	env    map[string]string
}

func newApp(t *testing.T) app {
	t.Helper()
	db := testdb.NewDB(t)
	env := map[string]string{"DATABASE_URL": db.URL, "APP_ORIGIN": apitest.Origin}
	for _, k := range []string{"S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY", "CLAMAV_ADDR"} {
		env[k] = os.Getenv(k)
	}
	cfg, err := platform.LoadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if err := cfg.ValidateServe(); err != nil {
		t.Fatalf("test environment incomplete (load deploy/.env): %v", err)
	}
	storage, err := newStorage(cfg)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	if err := storage.EnsureBucket(t.Context()); err != nil {
		t.Fatalf("ensure bucket: %v", err)
	}
	router, err := newRouter(cfg, db.Pool, storage, file.NewClamAV(cfg.ClamAVAddr))
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	return app{db: db, router: router, env: env}
}

func (a app) run(t *testing.T, stdin string, extraEnv map[string]string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	getenv := func(k string) string {
		if v, ok := extraEnv[k]; ok {
			return v
		}
		return a.env[k]
	}
	err := run(t.Context(), args, strings.NewReader(stdin), &out, getenv)
	return out.String(), err
}

func (a app) login(t *testing.T, email, phrase string) *http.Cookie {
	t.Helper()
	rec := apitest.Do(t, a.router, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": phrase})
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.CookieFrom(t, rec, platform.SessionCookieName)
}

func TestAdminCreatesDivisionThenAccount(t *testing.T) {
	a := newApp(t)

	out, err := a.run(t, "", map[string]string{"ADMIN_PASSWORD": "admin-rahasia-1"}, "create-admin", "-name", "Admin Kantor", "-email", "admin@kantor.test")
	if err != nil {
		t.Fatalf("create-admin: %v", err)
	}
	if !strings.Contains(out, "admin@kantor.test") {
		t.Fatalf("create-admin output = %q", out)
	}

	adminCookie := a.login(t, "admin@kantor.test", "admin-rahasia-1")

	rec := apitest.Do(t, a.router, http.MethodPost, "/api/v1/divisions", map[string]string{"name": "Pemasaran"}, adminCookie)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	div := apitest.Decode[org.Division](t, rec)

	rec = apitest.Do(t, a.router, http.MethodPost, "/api/v1/users", map[string]any{
		"name": "Kepala Pemasaran", "email": "kepala@kantor.test", "password": headPhrase, "role": "head", "division_id": div.ID,
	}, adminCookie)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	head := apitest.Decode[org.User](t, rec)

	headCookie := a.login(t, "kepala@kantor.test", headPhrase)
	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/me", nil, headCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	me := apitest.Decode[auth.Profile](t, rec)
	if me.ID != head.ID || me.Role != "head" || me.DivisionID == nil || *me.DivisionID != div.ID {
		t.Fatalf("me = %+v", me)
	}

	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodPost, "/api/v1/divisions", map[string]string{"name": "Liar"}, headCookie), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/api/v1/audit-logs", nil, headCookie), http.StatusForbidden, "forbidden")

	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/audit-logs", nil, adminCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), org.ActionUserCreated) || !strings.Contains(rec.Body.String(), org.ActionDivisionCreated) {
		t.Fatalf("audit log misses events: %s", rec.Body.String())
	}

	apitest.RequireStatus(t, apitest.Do(t, a.router, http.MethodPost, "/api/v1/auth/logout", nil, headCookie), http.StatusNoContent)
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/api/v1/me", nil, headCookie), http.StatusUnauthorized, "unauthenticated")
}

func TestMutationWithWrongOriginRejected(t *testing.T) {
	a := newApp(t)
	if _, err := a.run(t, "admin-rahasia-1\n", nil, "create-admin", "-name", "Admin", "-email", "admin@kantor.test"); err != nil {
		t.Fatalf("create-admin: %v", err)
	}
	cookie := a.login(t, "admin@kantor.test", "admin-rahasia-1")

	for _, origin := range []string{"https://evil.test", ""} {
		req := apitest.NewRequest(t, http.MethodPost, "/api/v1/divisions", map[string]string{"name": "Dari Luar"}, cookie)
		req.Header.Del("Origin")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		apitest.RequireError(t, apitest.Serve(t, a.router, req), http.StatusForbidden, "forbidden")

		req = apitest.NewRequest(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "admin@kantor.test", "password": "admin-rahasia-1"})
		req.Header.Set("Origin", "https://evil.test")
		apitest.RequireError(t, apitest.Serve(t, a.router, req), http.StatusForbidden, "forbidden")
	}

	req := apitest.NewRequest(t, http.MethodGet, "/api/v1/ws", nil, cookie)
	req.Header.Set("Origin", "https://evil.test")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	apitest.RequireError(t, apitest.Serve(t, a.router, req), http.StatusForbidden, "forbidden")

	if n := testdb.Count(t, a.db.Pool, "select count(*) from divisions"); n != 0 {
		t.Fatalf("divisions = %d, want 0", n)
	}
}

func TestCreateAdmin_Rules(t *testing.T) {
	a := newApp(t)
	if _, err := a.run(t, "", nil, "create-admin", "-name", "Admin", "-email", "admin@kantor.test"); err == nil {
		t.Fatal("create-admin without password succeeded")
	}
	if _, err := a.run(t, "pendek\n", nil, "create-admin", "-name", "Admin", "-email", "admin@kantor.test"); err == nil {
		t.Fatal("create-admin with short password succeeded")
	}
	if _, err := a.run(t, "admin-rahasia-1\n", nil, "create-admin", "-email", "admin@kantor.test"); err == nil {
		t.Fatal("create-admin without name succeeded")
	}
	if _, err := a.run(t, "admin-rahasia-1\r\n", nil, "create-admin", "-name", "Admin", "-email", "admin@kantor.test"); err != nil {
		t.Fatalf("create-admin: %v", err)
	}
	a.login(t, "admin@kantor.test", "admin-rahasia-1")
	if _, err := a.run(t, "admin-rahasia-2\n", nil, "create-admin", "-name", "Admin 2", "-email", "admin2@kantor.test"); err == nil {
		t.Fatal("second admin created while an active admin exists")
	}
	if n := testdb.Count(t, a.db.Pool, "select count(*) from users where role = 'admin'"); n != 1 {
		t.Fatalf("admins = %d, want 1", n)
	}
}

func TestMigrate_Idempotent(t *testing.T) {
	a := newApp(t)
	out, err := a.run(t, "", nil, "migrate")
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !strings.Contains(out, "tidak ada perubahan") {
		t.Fatalf("migrate output = %q", out)
	}
}

func TestRun_UnknownCommand(t *testing.T) {
	a := newApp(t)
	for _, args := range [][]string{{}, {"hapus-semua"}} {
		if _, err := a.run(t, "", nil, args...); err == nil {
			t.Fatalf("run(%v) succeeded", args)
		}
	}
}

func TestUnknownRoute_JSON404(t *testing.T) {
	a := newApp(t)
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/api/v1/"+uuid.NewString(), nil), http.StatusNotFound, "not_found")
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodDelete, "/api/v1/me", nil), http.StatusMethodNotAllowed, "method_not_allowed")
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/tidak-ada", nil), http.StatusNotFound, "not_found")
}
