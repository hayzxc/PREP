package platform_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
)

func TestSessionToken_RandomAndHashed(t *testing.T) {
	a, hashA, err := platform.NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken: %v", err)
	}
	b, hashB, err := platform.NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken: %v", err)
	}
	if a == b || bytes.Equal(hashA, hashB) {
		t.Fatal("tokens are not unique")
	}
	if len(a) < 43 || bytes.Contains(hashA, []byte(a)) {
		t.Fatalf("weak token or hash contains token: %q", a)
	}
	if !bytes.Equal(platform.HashSessionToken(a), hashA) {
		t.Fatal("hash is not deterministic")
	}
}

func TestSetSessionCookie_Attributes(t *testing.T) {
	rec := httptest.NewRecorder()
	platform.SetSessionCookie(rec, "tok", time.Now().Add(platform.SessionTTL))
	c := apitest.CookieFrom(t, rec, platform.SessionCookieName)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("cookie attributes = %+v", c)
	}
	if c.MaxAge < int((7*24*time.Hour-time.Minute).Seconds()) || c.MaxAge > int((7*24*time.Hour).Seconds()) {
		t.Fatalf("MaxAge = %d, want about 7 days", c.MaxAge)
	}
}

func TestRequireSession(t *testing.T) {
	want := contract.Actor{ID: uuid.New(), Role: contract.RoleAdmin}
	resolver := func(_ context.Context, hash []byte) (contract.Actor, error) {
		switch {
		case bytes.Equal(hash, platform.HashSessionToken("good")):
			return want, nil
		case bytes.Equal(hash, platform.HashSessionToken("broken")):
			return contract.Actor{}, errors.New("db down")
		default:
			return contract.Actor{}, platform.ErrNoSession
		}
	}
	var got contract.Actor
	h := platform.RequireSession(resolver)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := platform.ActorFrom(r.Context())
		if !ok {
			t.Error("actor missing from context")
		}
		got = actor
		w.WriteHeader(http.StatusNoContent)
	}))
	cookie := func(v string) *http.Cookie {
		return &http.Cookie{Name: platform.SessionCookieName, Value: v, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	}

	apitest.RequireError(t, apitest.Do(t, h, http.MethodGet, "/", nil), http.StatusUnauthorized, "unauthenticated")
	apitest.RequireError(t, apitest.Do(t, h, http.MethodGet, "/", nil, cookie("unknown")), http.StatusUnauthorized, "unauthenticated")
	apitest.RequireError(t, apitest.Do(t, h, http.MethodGet, "/", nil, cookie("broken")), http.StatusInternalServerError, "internal_error")
	apitest.RequireStatus(t, apitest.Do(t, h, http.MethodGet, "/", nil, cookie("good")), http.StatusNoContent)
	if got.ID != want.ID || got.Role != want.Role {
		t.Fatalf("actor = %+v, want %+v", got, want)
	}
}
