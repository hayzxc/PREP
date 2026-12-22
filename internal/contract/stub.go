package contract

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrNotImplemented = errors.New("contract: implementation not available yet")

type StubPublisher struct{}

func (StubPublisher) ToUsers(context.Context, []uuid.UUID, string, any) {}

func (StubPublisher) Disconnect(uuid.UUID) {}

func (StubPublisher) DisconnectSession(uuid.UUID) {}

type StubMessenger struct{}

func (StubMessenger) EnsureDM(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, ErrNotImplemented
}

func (StubMessenger) CanPost(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (StubMessenger) PostMessage(context.Context, pgx.Tx, NewMessage) (int64, bool, error) {
	return 0, false, ErrNotImplemented
}

func (StubMessenger) Announce(context.Context, int64) error {
	return nil
}

type StubDivisionChannels struct{}

func (StubDivisionChannels) EnsureChannel(context.Context, pgx.Tx, uuid.UUID, string) (uuid.UUID, error) {
	return uuid.Nil, nil
}

func (StubDivisionChannels) SyncMember(context.Context, pgx.Tx, uuid.UUID, *uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func (StubDivisionChannels) AnnounceChanged(context.Context, []uuid.UUID, []uuid.UUID) {}

type StubEmployeeMutations struct{}

func (StubEmployeeMutations) RecordDivisionChange(context.Context, pgx.Tx, DivisionChange) error {
	return nil
}

type StubApprovalReassigner struct{}

func (StubApprovalReassigner) ReassignTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) ([]ReassignedApproval, error) {
	return nil, nil
}

func (StubApprovalReassigner) AnnounceReassigned(context.Context, []ReassignedApproval) {}

type StubNotifier struct{}

func (StubNotifier) Notify(context.Context, []uuid.UUID, string, any) error {
	return nil
}

func (StubNotifier) NotifyTx(context.Context, pgx.Tx, []uuid.UUID, string, any) error {
	return nil
}

type StubTaskAccess struct{}

func (StubTaskAccess) CanView(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

type StubAuditor struct{}

func (StubAuditor) Log(context.Context, *uuid.UUID, string, string, string, any) error {
	return nil
}

func (StubAuditor) LogTx(context.Context, pgx.Tx, *uuid.UUID, string, string, string, any) error {
	return nil
}

var (
	_ Publisher          = StubPublisher{}
	_ Messenger          = StubMessenger{}
	_ DivisionChannels   = StubDivisionChannels{}
	_ EmployeeMutations  = StubEmployeeMutations{}
	_ ApprovalReassigner = StubApprovalReassigner{}
	_ Notifier           = StubNotifier{}
	_ TaskAccess         = StubTaskAccess{}
	_ Auditor            = StubAuditor{}
)
