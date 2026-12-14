package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	neturl "net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const EnvURL = "TEST_DATABASE_URL"

const setupTimeout = 30 * time.Second

func URL(t testing.TB) string {
	t.Helper()
	url := strings.TrimSpace(os.Getenv(EnvURL))
	if url == "" {
		t.Fatalf("%s belum di-set. Jalankan docker compose -f deploy/docker-compose.dev.yml up -d, lalu set %s ke URL PostgreSQL dev (lihat .env.example).", EnvURL, EnvURL)
	}
	return url
}

type DB struct {
	Pool   *pgxpool.Pool
	Schema string
	URL    string
}

func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return NewDB(t).Pool
}

func NewDB(t testing.TB) DB {
	t.Helper()
	url := URL(t)
	schema := "test_" + randomHex(t, 8)

	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()

	execAdmin(ctx, t, url, "create schema "+pgx.Identifier{schema}.Sanitize())

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", EnvURL, err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := platform.OpenDBWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), setupTimeout)
		defer cleanupCancel()
		execAdmin(cleanupCtx, t, url, "drop schema "+pgx.Identifier{schema}.Sanitize()+" cascade")
	})
	if _, err := platform.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate test schema %s: %v", schema, err)
	}
	return DB{Pool: pool, Schema: schema, URL: withSearchPath(t, url, schema)}
}

func withSearchPath(t testing.TB, raw, schema string) string {
	t.Helper()
	if !strings.HasPrefix(raw, "postgres://") && !strings.HasPrefix(raw, "postgresql://") {
		return raw + " search_path=" + schema
	}
	u, err := neturl.Parse(raw)
	if err != nil {
		t.Fatalf("parse %s: %v", EnvURL, err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func execAdmin(ctx context.Context, t testing.TB, url, sql string) {
	t.Helper()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	defer func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close admin connection: %v", err)
		}
	}()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func randomHex(t testing.TB, n int) string {
	t.Helper()
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("random: %v", err)
	}
	return hex.EncodeToString(buf)
}

func CreateDivision(t testing.TB, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(t.Context(), "insert into divisions (id, name) values ($1, $2)", id, name); err != nil {
		t.Fatalf("create division %q: %v", name, err)
	}
	return id
}

type UserOptions struct {
	Name         string
	Email        string
	PasswordHash string
	Inactive     bool
}

func CreateUser(t testing.TB, pool *pgxpool.Pool, role string, divisionID *uuid.UUID) contract.Actor {
	t.Helper()
	return CreateUserWith(t, pool, role, divisionID, UserOptions{})
}

func CreateUserWith(t testing.TB, pool *pgxpool.Pool, role string, divisionID *uuid.UUID, opts UserOptions) contract.Actor {
	t.Helper()
	id := uuid.New()
	if opts.Name == "" {
		opts.Name = role + " " + id.String()[:8]
	}
	if opts.Email == "" {
		opts.Email = id.String() + "@test.local"
	}
	if opts.PasswordHash == "" {
		opts.PasswordHash = "!"
	}
	_, err := pool.Exec(t.Context(),
		"insert into users (id, division_id, name, email, password_hash, role, is_active) values ($1, $2, $3, $4, $5, $6, $7)",
		id, divisionID, opts.Name, opts.Email, opts.PasswordHash, role, !opts.Inactive)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return contract.Actor{ID: id, DivisionID: divisionID, Role: role}
}

func SessionCookie(t testing.TB, pool *pgxpool.Pool, userID uuid.UUID) *http.Cookie {
	t.Helper()
	token, hash, err := platform.NewSessionToken()
	if err != nil {
		t.Fatalf("session token: %v", err)
	}
	_, err = pool.Exec(t.Context(),
		"insert into sessions (id, user_id, token_hash, expires_at) values ($1, $2, $3, $4)",
		uuid.New(), userID, hash, time.Now().Add(platform.SessionTTL))
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return &http.Cookie{Name: platform.SessionCookieName, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
}

func Count(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}
