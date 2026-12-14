package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"inventaris-kantor.local/internal/contract"
)

const (
	SessionCookieName = "session"
	SessionTTL        = 7 * 24 * time.Hour
	sessionTokenBytes = 32
)

var ErrNoSession = errors.New("session not found")

type ActorResolver func(ctx context.Context, tokenHash []byte) (contract.Actor, error)

type actorKey struct{}

func WithActor(ctx context.Context, actor contract.Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

func ActorFrom(ctx context.Context) (contract.Actor, bool) {
	actor, ok := ctx.Value(actorKey{}).(contract.Actor)
	return actor, ok
}

func NewSessionToken() (string, []byte, error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, HashSessionToken(token), nil
}

func HashSessionToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func SessionToken(r *http.Request) (string, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

func SetSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires.UTC(),
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func RequireSession(resolve ActorResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := SessionToken(r)
			if !ok {
				WriteError(w, r, ErrUnauthenticated)
				return
			}
			actor, err := resolve(r.Context(), HashSessionToken(token))
			if errors.Is(err, ErrNoSession) {
				ClearSessionCookie(w)
				WriteError(w, r, ErrUnauthenticated)
				return
			}
			if err != nil {
				WriteError(w, r, fmt.Errorf("resolve session: %w", err))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), actor)))
		})
	}
}
