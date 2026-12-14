package auth_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/auth/password"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const (
	goodPhrase  = "kata-sandi-benar"
	wrongPhrase = "salah-sekali"
)

type sessionRecorder struct {
	contract.StubPublisher
	mu       sync.Mutex
	sessions []uuid.UUID
}

func (p *sessionRecorder) DisconnectSession(id uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sessions = append(p.sessions, id)
}

func (p *sessionRecorder) disconnected() []uuid.UUID {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]uuid.UUID(nil), p.sessions...)
}

type env struct {
	pool      *pgxpool.Pool
	router    http.Handler
	publisher *sessionRecorder
}

func setup(t *testing.T) env {
	t.Helper()
	pool := testdb.New(t)
	publisher := &sessionRecorder{}
	h := auth.NewHandler(auth.NewService(pool, audit.NewService(pool)), false, publisher)
	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	h.Routes(r)
	return env{pool: pool, router: r, publisher: publisher}
}

func (e env) createUser(t *testing.T, email string, active bool) contract.Actor {
	t.Helper()
	hash, err := password.Hash(goodPhrase)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	div := testdb.CreateDivision(t, e.pool, "Divisi "+uuid.NewString()[:8])
	return testdb.CreateUserWith(t, e.pool, contract.RoleStaff, &div, testdb.UserOptions{
		Email:        email,
		PasswordHash: hash,
		Inactive:     !active,
	})
}

func (e env) login(t *testing.T, email, phrase, ip string) int {
	t.Helper()
	req := apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": email, "password": phrase})
	req.RemoteAddr = ip + ":5000"
	return apitest.Serve(t, e.router, req).Code
}

func TestLogin_Success(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)

	req := apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": "  Budi@Kantor.TEST ", "password": goodPhrase})
	rec := apitest.Serve(t, e.router, req)
	apitest.RequireStatus(t, rec, http.StatusOK)

	profile := apitest.Decode[auth.Profile](t, rec)
	if profile.ID != user.ID || profile.Email != "budi@kantor.test" || profile.Role != contract.RoleStaff {
		t.Fatalf("profile = %+v", profile)
	}
	if body := rec.Body.String(); strings.Contains(body, "password") {
		t.Fatalf("login response leaks password data: %s", body)
	}
	cookie := apitest.CookieFrom(t, rec, platform.SessionCookieName)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes = %+v", cookie)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from sessions where user_id = $1 and token_hash = $2 and expires_at > now() + interval '6 days 23 hours'", user.ID, platform.HashSessionToken(cookie.Value)); n != 1 {
		t.Fatalf("stored session rows = %d, want 1 with hashed token and 7 day expiry", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from sessions where token_hash = convert_to($1, 'UTF8')", cookie.Value); n != 0 {
		t.Fatal("raw token stored in database")
	}

	me := apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie)
	apitest.RequireStatus(t, me, http.StatusOK)
	if got := apitest.Decode[auth.Profile](t, me); got.ID != user.ID || got.DivisionID == nil || *got.DivisionID != *user.DivisionID {
		t.Fatalf("me = %+v", got)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	e := setup(t)
	e.createUser(t, "sari@kantor.test", true)

	rec := apitest.Do(t, e.router, http.MethodPost, "/auth/login", map[string]string{"email": "sari@kantor.test", "password": wrongPhrase})
	apitest.RequireError(t, rec, http.StatusUnauthorized, "unauthenticated")
	if len(rec.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed login set a cookie")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from sessions"); n != 0 {
		t.Fatalf("sessions = %d, want 0", n)
	}
}

func TestLogin_FailedAttemptAudited(t *testing.T) {
	e := setup(t)
	e.createUser(t, "sari@kantor.test", true)

	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodPost, "/auth/login", map[string]string{"email": "sari@kantor.test", "password": wrongPhrase}), http.StatusUnauthorized)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodPost, "/auth/login", map[string]string{"email": "tidak-ada@kantor.test", "password": wrongPhrase}), http.StatusUnauthorized)

	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = 'sari@kantor.test' and detail->>'reason' = 'wrong_password' and detail ? 'ip'", auth.ActionLoginFailed); n != 1 {
		t.Fatalf("wrong password audit rows = %d, want 1", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and target_id = 'tidak-ada@kantor.test' and detail->>'reason' = 'unknown_email'", auth.ActionLoginFailed); n != 1 {
		t.Fatalf("unknown email audit rows = %d, want 1", n)
	}
}

func TestLogin_InactiveUserRejected(t *testing.T) {
	e := setup(t)
	e.createUser(t, "nonaktif@kantor.test", false)

	rec := apitest.Do(t, e.router, http.MethodPost, "/auth/login", map[string]string{"email": "nonaktif@kantor.test", "password": goodPhrase})
	apitest.RequireError(t, rec, http.StatusUnauthorized, "unauthenticated")
	if n := testdb.Count(t, e.pool, "select count(*) from sessions"); n != 0 {
		t.Fatalf("sessions = %d, want 0", n)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where detail->>'reason' = 'inactive'"); n != 1 {
		t.Fatalf("inactive audit rows = %d, want 1", n)
	}
}

func TestLogin_ValidationError(t *testing.T) {
	e := setup(t)
	for _, body := range []any{
		map[string]string{"email": "", "password": "x"},
		map[string]string{"email": "a@b.test", "password": ""},
		`{"email":"a@b.test","password":"x","remember":true}`,
	} {
		apitest.RequireError(t, apitest.Do(t, e.router, http.MethodPost, "/auth/login", body), http.StatusBadRequest, "validation_error")
	}
}

func TestLogin_RateLimitedPerAccount(t *testing.T) {
	e := setup(t)
	e.createUser(t, "target@kantor.test", true)

	for i := range 5 {
		code := e.login(t, "target@kantor.test", wrongPhrase, fmt.Sprintf("198.51.100.%d", i+1))
		if code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, code)
		}
	}
	rec := apitest.Serve(t, e.router, withIP(apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": "target@kantor.test", "password": goodPhrase}), "198.51.100.77"))
	apitest.RequireError(t, rec, http.StatusTooManyRequests, "rate_limited")
	if n := testdb.Count(t, e.pool, "select count(*) from sessions"); n != 0 {
		t.Fatalf("sessions = %d, want 0", n)
	}
}

func TestLogin_RateLimitedPerIP(t *testing.T) {
	e := setup(t)
	e.createUser(t, "lain@kantor.test", true)

	for i := range 5 {
		code := e.login(t, fmt.Sprintf("tebak%d@kantor.test", i), wrongPhrase, "203.0.113.50")
		if code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, code)
		}
	}
	rec := apitest.Serve(t, e.router, withIP(apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": "lain@kantor.test", "password": goodPhrase}), "203.0.113.50"))
	apitest.RequireError(t, rec, http.StatusTooManyRequests, "rate_limited")

	if code := e.login(t, "lain@kantor.test", goodPhrase, "203.0.113.51"); code != http.StatusOK {
		t.Fatalf("login from another IP status = %d, want 200", code)
	}
}

func TestLogin_SuccessDoesNotCountAsFailure(t *testing.T) {
	e := setup(t)
	e.createUser(t, "rajin@kantor.test", true)
	for i := range 8 {
		if code := e.login(t, "rajin@kantor.test", goodPhrase, "192.0.2.10"); code != http.StatusOK {
			t.Fatalf("login %d status = %d, want 200", i+1, code)
		}
	}
}

func TestLogout_RevokesSession(t *testing.T) {
	e := setup(t)
	e.createUser(t, "keluar@kantor.test", true)
	rec := apitest.Do(t, e.router, http.MethodPost, "/auth/login", map[string]string{"email": "keluar@kantor.test", "password": goodPhrase})
	apitest.RequireStatus(t, rec, http.StatusOK)
	cookie := apitest.CookieFrom(t, rec, platform.SessionCookieName)

	out := apitest.Do(t, e.router, http.MethodPost, "/auth/logout", nil, cookie)
	apitest.RequireStatus(t, out, http.StatusNoContent)
	if cleared := apitest.CookieFrom(t, out, platform.SessionCookieName); cleared.MaxAge >= 0 {
		t.Fatalf("logout did not clear cookie: %+v", cleared)
	}
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie), http.StatusUnauthorized, "unauthenticated")
}

func TestLogout_DisconnectsOnlyThatSession(t *testing.T) {
	e := setup(t)
	e.createUser(t, "dua-perangkat@kantor.test", true)
	creds := map[string]string{"email": "dua-perangkat@kantor.test", "password": goodPhrase}
	first := apitest.CookieFrom(t, apitest.Do(t, e.router, http.MethodPost, "/auth/login", creds), platform.SessionCookieName)
	second := apitest.CookieFrom(t, apitest.Do(t, e.router, http.MethodPost, "/auth/login", creds), platform.SessionCookieName)

	var firstID uuid.UUID
	if err := e.pool.QueryRow(t.Context(), "select id from sessions where token_hash = $1", platform.HashSessionToken(first.Value)).Scan(&firstID); err != nil {
		t.Fatalf("lookup session: %v", err)
	}

	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodPost, "/auth/logout", nil, first), http.StatusNoContent)

	got := e.publisher.disconnected()
	if len(got) != 1 || got[0] != firstID {
		t.Fatalf("disconnected sessions = %v, want [%s]", got, firstID)
	}
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, second), http.StatusOK)
}

func TestMe_RequiresSession(t *testing.T) {
	e := setup(t)
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil), http.StatusUnauthorized, "unauthenticated")
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodPost, "/auth/logout", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestSession_ExpiredOrInactiveRejected(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "lama@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie), http.StatusOK)

	if _, err := e.pool.Exec(t.Context(), "update sessions set expires_at = now() - interval '1 second'"); err != nil {
		t.Fatalf("expire session: %v", err)
	}
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie), http.StatusUnauthorized, "unauthenticated")

	fresh := testdb.SessionCookie(t, e.pool, user.ID)
	if _, err := e.pool.Exec(t.Context(), "update users set is_active = false where id = $1", user.ID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, fresh), http.StatusUnauthorized, "unauthenticated")
}

func TestLogin_WrongOriginRejected(t *testing.T) {
	e := setup(t)
	e.createUser(t, "asal@kantor.test", true)
	req := apitest.NewRequest(t, http.MethodPost, "/auth/login", map[string]string{"email": "asal@kantor.test", "password": goodPhrase})
	req.Header.Set("Origin", "https://evil.test")
	apitest.RequireError(t, apitest.Serve(t, e.router, req), http.StatusForbidden, "forbidden")
	if n := testdb.Count(t, e.pool, "select count(*) from sessions"); n != 0 {
		t.Fatalf("sessions = %d, want 0", n)
	}
}

func withIP(req *http.Request, ip string) *http.Request {
	req.RemoteAddr = ip + ":6000"
	return req
}
