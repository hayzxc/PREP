package contract

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ApprovalRequest struct {
	Requester  Actor
	ApproverID *uuid.UUID
	// ApproverInOwnDivision limits a division head approver to the requester's division. Admins are always accepted.
	// The approval then stays with that division: ApprovalReassigner releases it when the approver no longer qualifies.
	ApproverInOwnDivision bool
	SubjectType           string
	SubjectID             uuid.UUID
	Title                 string
	Description           *string
}

type ApprovalResult struct {
	ApprovalID  uuid.UUID
	SubjectType string
	SubjectID   uuid.UUID
	RequesterID uuid.UUID
	ActorID     uuid.UUID
	Status      string
	Note        *string
}

// ApprovalHandler runs inside the transaction that closes the approval, so returning an error undoes the decision.
type ApprovalHandler func(ctx context.Context, tx pgx.Tx, result ApprovalResult) error

type Approvals interface {
	// Handle must be called while wiring services, before requests are served.
	Handle(subjectType string, handler ApprovalHandler) error
	RequestTx(ctx context.Context, tx pgx.Tx, req ApprovalRequest) (uuid.UUID, error)
	// Announce sends the realtime event and must be called after the transaction commits.
	Announce(ctx context.Context, approvalID uuid.UUID) error
}

type ReassignedApproval struct {
	ApprovalID       uuid.UUID
	RequesterID      uuid.UUID
	FormerApproverID uuid.UUID
	ActorID          uuid.UUID
	ApproverIDs      []uuid.UUID
}

type ApprovalReassigner interface {
	// ReassignTx must be called after the user's division, role, or active status changed in the same transaction.
	ReassignTx(ctx context.Context, tx pgx.Tx, userID, actorID uuid.UUID) ([]ReassignedApproval, error)
	// AnnounceReassigned sends the realtime events and must be called after the transaction commits.
	AnnounceReassigned(ctx context.Context, reassigned []ReassignedApproval)
}
