package org

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/auth/password"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/org/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	ActionDivisionCreated = "division.created"
	ActionDivisionRenamed = "division.renamed"
	ActionUserCreated     = "user.created"
	ActionUserUpdated     = "user.updated"
	ActionUserRoleChanged = "user.role_changed"
	ActionUserDeactivated = "user.deactivated"
	ActionUserActivated   = "user.activated"

	maxNameLength  = 100
	maxEmailLength = 254
)

var (
	ErrAdminExists = errors.New("an active admin account already exists")

	errSelfChange = platform.NewError(http.StatusForbidden, "forbidden", "Anda tidak bisa mengubah peran atau menonaktifkan akun sendiri.")
	errLastAdmin  = platform.NewError(http.StatusForbidden, "forbidden", "Harus selalu ada minimal satu admin aktif.")
)

type TxAuditor interface {
	LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
}

type Service struct {
	pool      *pgxpool.Pool
	q         *store.Queries
	channels  contract.DivisionChannels
	mutations contract.EmployeeMutations
	approvals contract.ApprovalReassigner
	publisher contract.Publisher
	audit     TxAuditor
}

func NewService(pool *pgxpool.Pool, channels contract.DivisionChannels, mutations contract.EmployeeMutations, approvals contract.ApprovalReassigner, publisher contract.Publisher, audit TxAuditor) *Service {
	return &Service{pool: pool, q: store.New(pool), channels: channels, mutations: mutations, approvals: approvals, publisher: publisher, audit: audit}
}

type Division struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type User struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Role       string     `json:"role"`
	DivisionID *uuid.UUID `json:"division_id"`
	IsActive   bool       `json:"is_active"`
	AvatarID   *uuid.UUID `json:"avatar_id"`
	Email      string     `json:"email,omitempty"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
}

type userRecord struct {
	ID         uuid.UUID
	Name       string
	Email      string
	Role       string
	DivisionID *uuid.UUID
	IsActive   bool
	CreatedAt  time.Time
	AvatarID   *uuid.UUID
}

func (u userRecord) adminView() User {
	created := u.CreatedAt.UTC()
	return User{
		ID:         u.ID,
		Name:       u.Name,
		Role:       u.Role,
		DivisionID: u.DivisionID,
		IsActive:   u.IsActive,
		AvatarID:   u.AvatarID,
		Email:      u.Email,
		CreatedAt:  &created,
	}
}

func (u userRecord) directoryView() User {
	return User{ID: u.ID, Name: u.Name, Role: u.Role, DivisionID: u.DivisionID, IsActive: u.IsActive, AvatarID: u.AvatarID}
}

func requireAdmin(actor contract.Actor) error {
	if actor.Role != contract.RoleAdmin {
		return platform.ErrForbidden
	}
	return nil
}

func (s *Service) ListDivisions(ctx context.Context) ([]Division, error) {
	rows, err := s.q.ListDivisions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list divisions: %w", err)
	}
	out := make([]Division, 0, len(rows))
	for _, row := range rows {
		out = append(out, Division(row))
	}
	return out, nil
}

func (s *Service) CreateDivision(ctx context.Context, actor contract.Actor, rawName string) (Division, error) {
	if err := requireAdmin(actor); err != nil {
		return Division{}, err
	}
	name, err := cleanName(rawName, "Nama divisi")
	if err != nil {
		return Division{}, err
	}
	var div Division
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).CreateDivision(ctx, store.CreateDivisionParams{ID: uuid.New(), Name: name})
		if platform.IsUniqueViolation(err, "divisions_name_key") {
			return platform.Validation("Nama divisi sudah dipakai.")
		}
		if err != nil {
			return fmt.Errorf("insert division: %w", err)
		}
		if _, err := s.channels.EnsureChannel(ctx, tx, row.ID, row.Name); err != nil {
			return fmt.Errorf("ensure division channel: %w", err)
		}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionDivisionCreated, "division", row.ID.String(), map[string]string{"name": row.Name}); err != nil {
			return err
		}
		div = Division(row)
		return nil
	})
	if err != nil {
		return Division{}, fmt.Errorf("create division: %w", err)
	}
	return div, nil
}

func (s *Service) RenameDivision(ctx context.Context, actor contract.Actor, id uuid.UUID, rawName string) (Division, error) {
	if err := requireAdmin(actor); err != nil {
		return Division{}, err
	}
	name, err := cleanName(rawName, "Nama divisi")
	if err != nil {
		return Division{}, err
	}
	var div Division
	var channelID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// UpdateUser locks admins before divisions, and the audit row below refers to this actor.
		if err := q.LockActor(ctx, actor.ID); err != nil {
			return fmt.Errorf("lock actor: %w", err)
		}
		cur, err := q.GetDivisionForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get division: %w", err)
		}
		if cur.Name == name {
			div = Division(cur)
			return nil
		}
		row, err := q.RenameDivision(ctx, store.RenameDivisionParams{ID: id, Name: name})
		if platform.IsUniqueViolation(err, "divisions_name_key") {
			return platform.Validation("Nama divisi sudah dipakai.")
		}
		if err != nil {
			return fmt.Errorf("update division: %w", err)
		}
		channelID, err = s.channels.EnsureChannel(ctx, tx, row.ID, row.Name)
		if err != nil {
			return fmt.Errorf("ensure division channel: %w", err)
		}
		detail := map[string]string{"from": cur.Name, "to": row.Name}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionDivisionRenamed, "division", row.ID.String(), detail); err != nil {
			return err
		}
		div = Division(row)
		return nil
	})
	if err != nil {
		return Division{}, fmt.Errorf("rename division: %w", err)
	}
	if channelID != uuid.Nil {
		s.channels.AnnounceChanged(ctx, []uuid.UUID{channelID}, nil)
	}
	return div, nil
}

func (s *Service) ListUsers(ctx context.Context, actor contract.Actor, divisionParam string) ([]User, error) {
	var divisionID *uuid.UUID
	if divisionParam != "" {
		id, err := uuid.Parse(divisionParam)
		if err != nil {
			return nil, platform.Validation("Parameter division_id tidak valid.")
		}
		divisionID = &id
	}
	rows, err := s.q.ListUsers(ctx, divisionID)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, row := range rows {
		rec := userRecord(row)
		if actor.Role == contract.RoleAdmin {
			out = append(out, rec.adminView())
		} else {
			out = append(out, rec.directoryView())
		}
	}
	return out, nil
}

type CreateUserInput struct {
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Password   string     `json:"password"`
	Role       string     `json:"role"`
	DivisionID *uuid.UUID `json:"division_id"`
}

func (s *Service) CreateUser(ctx context.Context, actor contract.Actor, in CreateUserInput) (User, error) {
	if err := requireAdmin(actor); err != nil {
		return User{}, err
	}
	return s.createUser(ctx, &actor.ID, in, nil)
}

func (s *Service) CreateAdmin(ctx context.Context, name, email, plain string) (User, error) {
	in := CreateUserInput{Name: name, Email: email, Password: plain, Role: contract.RoleAdmin}
	return s.createUser(ctx, nil, in, func(q *store.Queries) error {
		exists, err := q.ActiveAdminExists(ctx)
		if err != nil {
			return fmt.Errorf("check admin: %w", err)
		}
		if exists {
			return ErrAdminExists
		}
		return nil
	})
}

func (s *Service) createUser(ctx context.Context, actorID *uuid.UUID, in CreateUserInput, precheck func(*store.Queries) error) (User, error) {
	name, err := cleanName(in.Name, "Nama")
	if err != nil {
		return User{}, err
	}
	email, err := cleanEmail(in.Email)
	if err != nil {
		return User{}, err
	}
	if err := checkRole(in.Role); err != nil {
		return User{}, err
	}
	if err := password.Validate(in.Password); err != nil {
		return User{}, err
	}
	hash, err := password.Hash(in.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}
	var rec userRecord
	var changed []uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if precheck != nil {
			if err := precheck(q); err != nil {
				return err
			}
		}
		if err := checkPlacement(ctx, q, in.Role, in.DivisionID); err != nil {
			return err
		}
		row, err := q.CreateUser(ctx, store.CreateUserParams{
			ID:           uuid.New(),
			DivisionID:   in.DivisionID,
			Name:         name,
			Email:        email,
			PasswordHash: hash,
			Role:         in.Role,
		})
		if platform.IsUniqueViolation(err, "users_email_key") {
			return platform.Validation("Email sudah dipakai.")
		}
		if platform.IsForeignKeyViolation(err, "users_division_id_fkey") {
			return platform.Validation("Divisi tidak ditemukan.")
		}
		if err != nil {
			return fmt.Errorf("insert user: %w", err)
		}
		rec = userRecord(row)
		changed, err = s.channels.SyncMember(ctx, tx, rec.ID, rec.DivisionID)
		if err != nil {
			return fmt.Errorf("sync division channel: %w", err)
		}
		detail := map[string]any{"email": rec.Email, "role": rec.Role, "division_id": rec.DivisionID}
		return s.audit.LogTx(ctx, tx, actorID, ActionUserCreated, "user", rec.ID.String(), detail)
	})
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	s.announce(ctx, changed, rec.ID)
	return rec.adminView(), nil
}

type UpdateUserInput struct {
	Name       platform.Optional[string]    `json:"name"`
	Role       platform.Optional[string]    `json:"role"`
	DivisionID platform.Optional[uuid.UUID] `json:"division_id"`
	IsActive   platform.Optional[bool]      `json:"is_active"`
}

func (s *Service) UpdateUser(ctx context.Context, actor contract.Actor, id uuid.UUID, in UpdateUserInput) (User, error) {
	if err := requireAdmin(actor); err != nil {
		return User{}, err
	}
	if !in.Name.Set && !in.Role.Set && !in.DivisionID.Set && !in.IsActive.Set {
		return User{}, platform.Validation("Tidak ada data yang diubah.")
	}
	var name string
	if in.Name.Set {
		if in.Name.Null {
			return User{}, platform.Validation("Nama wajib diisi.")
		}
		n, err := cleanName(in.Name.Value, "Nama")
		if err != nil {
			return User{}, err
		}
		name = n
	}
	if in.Role.Set {
		if in.Role.Null {
			return User{}, platform.Validation("Peran wajib diisi.")
		}
		if err := checkRole(in.Role.Value); err != nil {
			return User{}, err
		}
	}
	if in.IsActive.Set && in.IsActive.Null {
		return User{}, platform.Validation("Field is_active harus true atau false.")
	}

	var rec userRecord
	var deactivated bool
	var changed []uuid.UUID
	var reassigned []contract.ReassignedApproval
	mayDemote := in.Role.Set || (in.IsActive.Set && !in.IsActive.Value)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// These locks must stay "no key update": two account changes can each insert a notification for the other's user,
		// and "for update" would block that foreign key check until both deadlock.
		var activeAdmins []uuid.UUID
		if mayDemote {
			ids, err := q.LockActiveAdmins(ctx)
			if err != nil {
				return fmt.Errorf("lock active admins: %w", err)
			}
			activeAdmins = ids
		}
		row, err := q.GetUserForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		cur := userRecord(row)
		next := cur
		if in.Name.Set {
			next.Name = name
		}
		if in.Role.Set {
			next.Role = in.Role.Value
		}
		if in.DivisionID.Set {
			next.DivisionID = in.DivisionID.Ptr()
		}
		if in.IsActive.Set {
			next.IsActive = in.IsActive.Value
		}

		roleChanged := next.Role != cur.Role
		divisionChanged := !sameID(next.DivisionID, cur.DivisionID)
		deactivated = cur.IsActive && !next.IsActive
		if id == actor.ID && (roleChanged || deactivated) {
			return errSelfChange
		}
		if isActiveAdmin(cur) && !isActiveAdmin(next) && len(activeAdmins) <= 1 {
			return errLastAdmin
		}
		if roleChanged || divisionChanged {
			if err := checkPlacement(ctx, q, next.Role, next.DivisionID); err != nil {
				return err
			}
		}

		updated, err := q.UpdateUser(ctx, store.UpdateUserParams{
			ID:         id,
			Name:       next.Name,
			Role:       next.Role,
			DivisionID: next.DivisionID,
			IsActive:   next.IsActive,
		})
		if platform.IsForeignKeyViolation(err, "users_division_id_fkey") {
			return platform.Validation("Divisi tidak ditemukan.")
		}
		if err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		rec = userRecord(updated)

		if deactivated {
			if err := q.RevokeUserSessions(ctx, id); err != nil {
				return fmt.Errorf("revoke sessions: %w", err)
			}
		}
		if roleChanged || divisionChanged {
			changed, err = s.channels.SyncMember(ctx, tx, id, rec.DivisionID)
			if err != nil {
				return fmt.Errorf("sync division channel: %w", err)
			}
		}
		if divisionChanged {
			err := s.mutations.RecordDivisionChange(ctx, tx, contract.DivisionChange{
				UserID:         id,
				FromDivisionID: cur.DivisionID,
				ToDivisionID:   rec.DivisionID,
				ActorID:        actor.ID,
			})
			if err != nil {
				return fmt.Errorf("record division change: %w", err)
			}
		}
		if roleChanged || divisionChanged || deactivated {
			reassigned, err = s.approvals.ReassignTx(ctx, tx, id, actor.ID)
			if err != nil {
				return err
			}
		}
		return s.auditUserChanges(ctx, tx, actor.ID, cur, rec)
	})
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	if deactivated {
		s.publisher.Disconnect(id)
	}
	s.announce(ctx, changed, id)
	s.approvals.AnnounceReassigned(ctx, reassigned)
	return rec.adminView(), nil
}

func (s *Service) announce(ctx context.Context, changed []uuid.UUID, userID uuid.UUID) {
	if len(changed) == 0 {
		return
	}
	s.channels.AnnounceChanged(ctx, changed, []uuid.UUID{userID})
}

func isActiveAdmin(u userRecord) bool {
	return u.IsActive && u.Role == contract.RoleAdmin
}

type change[T any] struct {
	From T `json:"from"`
	To   T `json:"to"`
}

func (s *Service) auditUserChanges(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, cur, next userRecord) error {
	target := cur.ID.String()
	updated := map[string]any{}
	if cur.Name != next.Name {
		updated["name"] = change[string]{From: cur.Name, To: next.Name}
	}
	if !sameID(cur.DivisionID, next.DivisionID) {
		updated["division_id"] = change[*uuid.UUID]{From: cur.DivisionID, To: next.DivisionID}
	}
	if len(updated) > 0 {
		if err := s.audit.LogTx(ctx, tx, &actorID, ActionUserUpdated, "user", target, updated); err != nil {
			return err
		}
	}
	if cur.Role != next.Role {
		if err := s.audit.LogTx(ctx, tx, &actorID, ActionUserRoleChanged, "user", target, change[string]{From: cur.Role, To: next.Role}); err != nil {
			return err
		}
	}
	if cur.IsActive != next.IsActive {
		action := ActionUserActivated
		if !next.IsActive {
			action = ActionUserDeactivated
		}
		if err := s.audit.LogTx(ctx, tx, &actorID, action, "user", target, nil); err != nil {
			return err
		}
	}
	return nil
}

func checkPlacement(ctx context.Context, q *store.Queries, role string, divisionID *uuid.UUID) error {
	switch role {
	case contract.RoleAdmin:
		if divisionID != nil {
			return platform.Validation("Admin tidak boleh punya divisi.")
		}
		return nil
	case contract.RoleHR, contract.RoleHead, contract.RoleStaff:
		if divisionID == nil {
			return platform.Validation("HR, kepala divisi, dan staff wajib punya divisi.")
		}
		exists, err := q.DivisionExists(ctx, *divisionID)
		if err != nil {
			return fmt.Errorf("check division: %w", err)
		}
		if !exists {
			return platform.Validation("Divisi tidak ditemukan.")
		}
		return nil
	default:
		return checkRole(role)
	}
}

func checkRole(role string) error {
	switch role {
	case contract.RoleAdmin, contract.RoleHR, contract.RoleHead, contract.RoleStaff:
		return nil
	default:
		return platform.Validation("Peran harus admin, hr, head, atau staff.")
	}
}

func cleanName(raw, label string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", platform.Validation(label + " wajib diisi.")
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return "", platform.Validation(fmt.Sprintf("%s maksimal %d karakter.", label, maxNameLength))
	}
	return name, nil
}

func cleanEmail(raw string) (string, error) {
	email := platform.NormalizeEmail(raw)
	if email == "" {
		return "", platform.Validation("Email wajib diisi.")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" || len(email) > maxEmailLength {
		return "", platform.Validation("Format email tidak valid.")
	}
	return email, nil
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
