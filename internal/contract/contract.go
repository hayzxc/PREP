package contract

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	RoleAdmin = "admin"
	RoleHR    = "hr"
	RoleHead  = "head"
	RoleStaff = "staff"
)

type Actor struct {
	ID         uuid.UUID
	DivisionID *uuid.UUID
	Role       string
	SessionID  uuid.UUID
}

type Publisher interface {
	ToUsers(ctx context.Context, userIDs []uuid.UUID, eventType string, data any)
	Disconnect(userID uuid.UUID)
	DisconnectSession(sessionID uuid.UUID)
}

type Messenger interface {
	EnsureDM(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) (uuid.UUID, error)
	CanPost(ctx context.Context, userID, conversationID uuid.UUID) (bool, error)
	PostMessage(ctx context.Context, tx pgx.Tx, m NewMessage) (id int64, created bool, err error)
	Announce(ctx context.Context, messageID int64) error
}

type NewMessage struct {
	ConversationID, SenderID, ClientMsgID uuid.UUID
	Body                                  string
}

type DivisionChannels interface {
	EnsureChannel(ctx context.Context, tx pgx.Tx, divisionID uuid.UUID, name string) (conversationID uuid.UUID, err error)
	SyncMember(ctx context.Context, tx pgx.Tx, userID uuid.UUID, divisionID *uuid.UUID) (changed []uuid.UUID, err error)
	AnnounceChanged(ctx context.Context, conversationIDs, alsoNotify []uuid.UUID)
}

type DivisionChange struct {
	UserID         uuid.UUID
	FromDivisionID *uuid.UUID
	ToDivisionID   *uuid.UUID
	ActorID        uuid.UUID
}

type EmployeeMutations interface {
	RecordDivisionChange(ctx context.Context, tx pgx.Tx, change DivisionChange) error
}

type Notifier interface {
	Notify(ctx context.Context, userIDs []uuid.UUID, kind string, payload any) error
	NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error
}

type TaskAccess interface {
	CanView(ctx context.Context, userID, taskID uuid.UUID) (bool, error)
}

type Auditor interface {
	Log(ctx context.Context, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
	LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
}
