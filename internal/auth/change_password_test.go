package auth_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/auth/password"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const newPhrase = "kata-sandi-baru"

func changeBody(current, next string) map[string]string {
	return map[string]string{"current_password": current, "new_password": next}
}

func (e env) changePassword(t *testing.T, cookie *http.Cookie, current, next string) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, http.MethodPost, "/me/password", changeBody(current, next), cookie)
}

func TestPROF05_EveryRoleChangesOwnPassword(t *testing.T) {
	e := setup(t)
	hash, err := password.Hash(goodPhrase)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	div := testdb.CreateDivision(t, e.pool, "Operasional")
	e.createUser(t, "lain@kantor.test", true)
	for i, role := range []string{contract.RoleAdmin, contract.RoleHR, contract.RoleHead, contract.RoleStaff} {
		email, ip := role+"@kantor.test", "192.0.2."+string(rune('1'+i))
		division := &div
		if role == contract.RoleAdmin {
			division = nil
		}
		user := testdb.CreateUserWith(t, e.pool, role, division, testdb.UserOptions{Email: email, PasswordHash: hash})
		cookie := testdb.SessionCookie(t, e.pool, user.ID)
		apitest.RequireStatus(t, e.changePassword(t, cookie, goodPhrase, newPhrase), http.StatusNoContent)
		apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie), http.StatusOK)
		if code := e.login(t, email, goodPhrase, ip); code != http.StatusUnauthorized {
			t.Fatalf("%s: login with old password = %d, want 401", role, code)
		}
		if code := e.login(t, email, newPhrase, ip); code != http.StatusOK {
			t.Fatalf("%s: login with new password = %d, want 200", role, code)
		}
	}
	if code := e.login(t, "lain@kantor.test", goodPhrase, "192.0.2.9"); code != http.StatusOK {
		t.Fatalf("another user's login = %d, want 200", code)
	}
}

func TestPROF05_InvalidNewPasswordRejected(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	for _, next := range []string{"", "1234567", strings.Repeat("a", 129), goodPhrase} {
		apitest.RequireError(t, e.changePassword(t, cookie, goodPhrase, next), http.StatusBadRequest, "validation_error")
	}
	apitest.RequireError(t, e.changePassword(t, cookie, "", newPhrase), http.StatusBadRequest, "validation_error")
	if code := e.login(t, "budi@kantor.test", goodPhrase, "192.0.2.1"); code != http.StatusOK {
		t.Fatalf("login = %d, want 200", code)
	}
}

func TestPROF05_RequiresSessionAndOrigin(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	apitest.RequireError(t, e.changePasswordAnonymous(t), http.StatusUnauthorized, "unauthenticated")
	req := apitest.NewRequest(t, http.MethodPost, "/me/password", changeBody(goodPhrase, newPhrase), testdb.SessionCookie(t, e.pool, user.ID))
	req.Header.Set("Origin", "https://jahat.example")
	apitest.RequireError(t, apitest.Serve(t, e.router, req), http.StatusForbidden, "forbidden")
	if code := e.login(t, "budi@kantor.test", goodPhrase, "192.0.2.1"); code != http.StatusOK {
		t.Fatalf("login = %d, want 200", code)
	}
}

func (e env) changePasswordAnonymous(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, http.MethodPost, "/me/password", changeBody(goodPhrase, newPhrase))
}

func TestPROF05_ConcurrentChangesStoreOne(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	phrases := []string{"kata-sandi-satu", "kata-sandi-dua"}
	codes := make([]int, len(phrases))
	tx := e.begin(t)
	if _, err := tx.Exec(t.Context(), "select id from users where id = $1 for no key update", user.ID); err != nil {
		t.Fatalf("lock user: %v", err)
	}
	var wg sync.WaitGroup
	for i, phrase := range phrases {
		req := apitest.NewRequest(t, http.MethodPost, "/me/password", changeBody(goodPhrase, phrase), cookie)
		wg.Go(func() {
			rec := httptest.NewRecorder()
			e.router.ServeHTTP(rec, req)
			codes[i] = rec.Code
		})
	}
	waitBlocked(t, e, len(phrases))
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	wg.Wait()
	winner := slices.Index(codes, http.StatusNoContent)
	if winner < 0 || codes[1-winner] != http.StatusBadRequest {
		t.Fatalf("codes = %v, want one 204 and one 400", codes)
	}
	if code := e.login(t, "budi@kantor.test", phrases[winner], "192.0.2.1"); code != http.StatusOK {
		t.Fatalf("login with stored password = %d, want 200", code)
	}
}

func TestPROF06_WrongCurrentPasswordLimitedWithoutLogout(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	for range 5 {
		apitest.RequireError(t, e.changePassword(t, cookie, wrongPhrase, newPhrase), http.StatusBadRequest, "validation_error")
	}
	apitest.RequireError(t, e.changePassword(t, cookie, goodPhrase, newPhrase), http.StatusTooManyRequests, "rate_limited")
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, cookie), http.StatusOK)
	if code := e.login(t, "budi@kantor.test", goodPhrase, "192.0.2.1"); code != http.StatusOK {
		t.Fatalf("login = %d, want 200", code)
	}

	other := e.createUser(t, "sari@kantor.test", true)
	apitest.RequireStatus(t, e.changePassword(t, testdb.SessionCookie(t, e.pool, other.ID), goodPhrase, newPhrase), http.StatusNoContent)
}

func TestPROF06_SuccessfulChangesAreNotLimited(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "rajin@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	current, next := goodPhrase, newPhrase
	for range 7 {
		apitest.RequireStatus(t, e.changePassword(t, cookie, current, next), http.StatusNoContent)
		current, next = next, current
	}
}

func TestPROF06_ChangesAuditedWithoutPasswords(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	cookie := testdb.SessionCookie(t, e.pool, user.ID)
	apitest.RequireStatus(t, e.changePassword(t, cookie, wrongPhrase, newPhrase), http.StatusBadRequest)
	apitest.RequireStatus(t, e.changePassword(t, cookie, goodPhrase, newPhrase), http.StatusNoContent)
	for _, action := range []string{auth.ActionPasswordChangeFailed, auth.ActionPasswordChanged} {
		if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where action = $1 and actor_id = $2 and target_type = 'user' and target_id = $2::text", action, user.ID); n != 1 {
			t.Errorf("%s rows = %d, want 1", action, n)
		}
	}
	const leaks = "select count(*) from audit_logs where detail::text ~ $1"
	if n := testdb.Count(t, e.pool, leaks, strings.Join([]string{goodPhrase, wrongPhrase, newPhrase, "argon2id"}, "|")); n != 0 {
		t.Fatalf("audit rows containing a password = %d", n)
	}
}

func TestPROF07_ChangeSignsOutOtherDevices(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	used := testdb.SessionCookie(t, e.pool, user.ID)
	laptop := testdb.SessionCookie(t, e.pool, user.ID)
	phone := testdb.SessionCookie(t, e.pool, user.ID)
	stranger := testdb.SessionCookie(t, e.pool, e.createUser(t, "sari@kantor.test", true).ID)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodPost, "/auth/logout", nil, phone), http.StatusNoContent)
	before := len(e.publisher.disconnected())

	apitest.RequireStatus(t, e.changePassword(t, used, goodPhrase, newPhrase), http.StatusNoContent)

	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, used), http.StatusOK)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, stranger), http.StatusOK)
	apitest.RequireError(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, laptop), http.StatusUnauthorized, "unauthenticated")
	if got, want := e.publisher.disconnected()[before:], []uuid.UUID{e.sessionID(t, laptop)}; !slices.Equal(got, want) {
		t.Fatalf("disconnected = %v, want %v", got, want)
	}
}

func TestPROF07_FailedChangeKeepsOtherDevices(t *testing.T) {
	e := setup(t)
	user := e.createUser(t, "budi@kantor.test", true)
	used := testdb.SessionCookie(t, e.pool, user.ID)
	laptop := testdb.SessionCookie(t, e.pool, user.ID)
	apitest.RequireStatus(t, e.changePassword(t, used, wrongPhrase, newPhrase), http.StatusBadRequest)
	apitest.RequireStatus(t, apitest.Do(t, e.router, http.MethodGet, "/me", nil, laptop), http.StatusOK)
	if got := e.publisher.disconnected(); len(got) != 0 {
		t.Fatalf("disconnected = %v, want none", got)
	}
}

func (e env) sessionID(t *testing.T, cookie *http.Cookie) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), "select id from sessions where token_hash = $1", platform.HashSessionToken(cookie.Value)).Scan(&id); err != nil {
		t.Fatalf("session id: %v", err)
	}
	return id
}
