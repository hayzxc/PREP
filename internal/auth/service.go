package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/auth/password"
	"inventaris-kantor.local/internal/auth/store"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const (
	maxFailedLogins   = 5
	failedLoginWindow = 15 * time.Minute

	maxFailedPasswordChanges   = 5
	failedPasswordChangeWindow = 15 * time.Minute

	ActionLoginFailed          = "auth.login_failed"
	ActionPasswordChanged      = "auth.password_changed"
	ActionPasswordChangeFailed = "auth.password_change_failed"
)

var errInvalidCredentials = platform.NewError(http.StatusUnauthorized, "unauthenticated", "Email atau password salah.")

var errWrongCurrentPassword = platform.Validation("Password saat ini salah.")

type Service struct {
	pool          *pgxpool.Pool
	q             *store.Queries
	auditor       contract.Auditor
	limiter       *limiter
	changeLimiter *limiter
	now           func() time.Time
	dummy         func() (string, error)
}

func NewService(pool *pgxpool.Pool, auditor contract.Auditor) *Service {
	return &Service{
		pool:          pool,
		q:             store.New(pool),
		auditor:       auditor,
		limiter:       newLimiter(maxFailedLogins, failedLoginWindow, time.Now),
		changeLimiter: newLimiter(maxFailedPasswordChanges, failedPasswordChangeWindow, time.Now),
		now:           time.Now,
		dummy: sync.OnceValues(func() (string, error) {
			return password.Hash(uuid.NewString())
		}),
	}
}

type Profile struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	DivisionID *uuid.UUID `json:"division_id"`
	AvatarID   *uuid.UUID `json:"avatar_id"`
}

type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	Profile   Profile
}

func (s *Service) Login(ctx context.Context, email, plain, ip string) (LoginResult, error) {
	email = platform.NormalizeEmail(email)
	if email == "" || plain == "" {
		return LoginResult{}, platform.Validation("Email dan password wajib diisi.")
	}
	keys := []string{"account:" + email, "ip:" + ip}
	reservedAt, ok := s.limiter.reserve(keys...)
	if !ok {
		return LoginResult{}, platform.ErrRateLimited
	}

	user, err := s.q.GetLoginUser(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := s.burnDummyHash(plain); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{}, s.failLogin(ctx, email, ip, "unknown_email")
	}
	if err != nil {
		s.limiter.release(reservedAt, keys...)
		return LoginResult{}, fmt.Errorf("get login user: %w", err)
	}

	match, err := password.Verify(plain, user.PasswordHash)
	if err != nil {
		slog.WarnContext(ctx, "stored password hash is unusable", "user_id", user.ID, "error", err)
		return LoginResult{}, s.failLogin(ctx, email, ip, "unusable_hash")
	}
	if !match {
		return LoginResult{}, s.failLogin(ctx, email, ip, "wrong_password")
	}
	if !user.IsActive {
		return LoginResult{}, s.failLogin(ctx, email, ip, "inactive")
	}
	s.limiter.release(reservedAt, keys...)

	token, hash, err := platform.NewSessionToken()
	if err != nil {
		return LoginResult{}, err
	}
	expiresAt := s.now().Add(platform.SessionTTL).UTC()
	created, err := s.q.CreateSession(ctx, store.CreateSessionParams{
		ID:           uuid.New(),
		UserID:       user.ID,
		PasswordHash: user.PasswordHash,
		TokenHash:    hash,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}
	if created == 0 {
		return LoginResult{}, s.failLogin(ctx, email, ip, "account_changed")
	}
	profile, err := s.profile(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: token, ExpiresAt: expiresAt, Profile: profile}, nil
}

func (s *Service) burnDummyHash(plain string) error {
	encoded, err := s.dummy()
	if err != nil {
		return fmt.Errorf("dummy password hash: %w", err)
	}
	if _, err := password.Verify(plain, encoded); err != nil {
		return fmt.Errorf("verify dummy password hash: %w", err)
	}
	return nil
}

func (s *Service) failLogin(ctx context.Context, email, ip, reason string) error {
	detail := map[string]string{"ip": ip, "reason": reason}
	if err := s.auditor.Log(ctx, nil, ActionLoginFailed, "email", email, detail); err != nil {
		return fmt.Errorf("audit failed login: %w", err)
	}
	return errInvalidCredentials
}

func (s *Service) ChangePassword(ctx context.Context, actor contract.Actor, current, next, ip string) ([]uuid.UUID, error) {
	if current == "" {
		return nil, platform.Validation("Password saat ini wajib diisi.")
	}
	if err := password.Validate(next); err != nil {
		return nil, err
	}
	if next == current {
		return nil, platform.Validation("Password baru harus berbeda dari password saat ini.")
	}
	key := actor.ID.String()
	reservedAt, ok := s.changeLimiter.reserve(key)
	if !ok {
		return nil, platform.ErrRateLimited
	}
	revoked, err := s.replacePassword(ctx, actor, current, next, ip)
	if errors.Is(err, errWrongCurrentPassword) {
		if err := s.auditor.Log(ctx, &actor.ID, ActionPasswordChangeFailed, "user", key, map[string]string{"ip": ip}); err != nil {
			return nil, fmt.Errorf("audit failed password change: %w", err)
		}
		return nil, errWrongCurrentPassword
	}
	s.changeLimiter.release(reservedAt, key)
	return revoked, err
}

func (s *Service) replacePassword(ctx context.Context, actor contract.Actor, current, next, ip string) ([]uuid.UUID, error) {
	currentHash, err := s.q.GetPasswordHash(ctx, actor.ID)
	if err != nil {
		return nil, fmt.Errorf("get password hash: %w", err)
	}
	match, err := password.Verify(current, currentHash)
	if err != nil {
		slog.WarnContext(ctx, "stored password hash is unusable", "user_id", actor.ID, "error", err)
		return nil, errWrongCurrentPassword
	}
	if !match {
		return nil, errWrongCurrentPassword
	}
	newHash, err := password.Hash(next)
	if err != nil {
		return nil, fmt.Errorf("hash new password: %w", err)
	}
	var revoked []uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		rows, err := q.ChangePassword(ctx, store.ChangePasswordParams{
			ID:          actor.ID,
			CurrentHash: currentHash,
			NewHash:     newHash,
		})
		if err != nil {
			return fmt.Errorf("change password: %w", err)
		}
		if rows == 0 {
			return errWrongCurrentPassword
		}
		revoked, err = q.RevokeOtherSessions(ctx, store.RevokeOtherSessionsParams{UserID: actor.ID, CurrentID: actor.SessionID})
		if err != nil {
			return fmt.Errorf("revoke other sessions: %w", err)
		}
		if err := s.auditor.LogTx(ctx, tx, &actor.ID, ActionPasswordChanged, "user", actor.ID.String(), map[string]string{"ip": ip}); err != nil {
			return fmt.Errorf("audit password change: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return revoked, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.q.RevokeSession(ctx, platform.HashSessionToken(token)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *Service) ResolveSession(ctx context.Context, tokenHash []byte) (contract.Actor, error) {
	row, err := s.q.GetSessionActor(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.Actor{}, platform.ErrNoSession
	}
	if err != nil {
		return contract.Actor{}, fmt.Errorf("get session actor: %w", err)
	}
	return contract.Actor{ID: row.ID, DivisionID: row.DivisionID, Role: row.Role, SessionID: row.SessionID}, nil
}

func (s *Service) Me(ctx context.Context, actor contract.Actor) (Profile, error) {
	return s.profile(ctx, actor.ID)
}

func (s *Service) profile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	row, err := s.q.GetProfile(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("get profile: %w", err)
	}
	return Profile(row), nil
}
