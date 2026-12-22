package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type LeaveRequestRow struct {
	ID                 uuid.UUID
	UserID             uuid.UUID
	UserName           string
	DivisionID         *uuid.UUID
	ApprovalID         *uuid.UUID
	ApproverID         *uuid.UUID
	ApproverDivisionID *uuid.UUID
	LeaveType          string
	StartDate          time.Time
	EndDate            time.Time
	DaysCount          int
	Reason             string
	Status             string
	ReviewedBy         *uuid.UUID
	ReviewedAt         *time.Time
	ReviewNote         *string
	CreatedAt          time.Time
}

const selectLeaveBase = `
select
	lr.id, lr.user_id, u.name, lr.division_id, a.id, a.approver_id, a.approver_division_id,
	lr.leave_type, lr.start_date, lr.end_date, lr.days_count, lr.reason,
	lr.status, lr.reviewed_by, lr.reviewed_at, lr.review_note, lr.created_at
from leave_requests lr
join users u on u.id = lr.user_id
left join approvals a on a.subject_type = 'leave_request' and a.subject_id = lr.id
`

func scanLeaveRequest(row pgx.Row) (LeaveRequestRow, error) {
	var lr LeaveRequestRow
	err := row.Scan(
		&lr.ID, &lr.UserID, &lr.UserName, &lr.DivisionID, &lr.ApprovalID, &lr.ApproverID, &lr.ApproverDivisionID,
		&lr.LeaveType, &lr.StartDate, &lr.EndDate, &lr.DaysCount, &lr.Reason,
		&lr.Status, &lr.ReviewedBy, &lr.ReviewedAt, &lr.ReviewNote, &lr.CreatedAt,
	)
	return lr, err
}

type RequesterRow struct {
	Role       string
	DivisionID *uuid.UUID
	IsActive   bool
}

// LockRequester also locks the approver, active admins first, because account changes lock users in that order.
func (s *Store) LockRequester(ctx context.Context, userID uuid.UUID, approverID *uuid.UUID) (RequesterRow, error) {
	rows, err := s.db.Query(ctx, `
select id, role, division_id, is_active
from users
where id = $1 or id = $2
order by (role = 'admin' and is_active) desc, id
for no key update
`, userID, approverID)
	if err != nil {
		return RequesterRow{}, fmt.Errorf("lock requester: %w", err)
	}
	defer rows.Close()

	var requester RequesterRow
	found := false
	for rows.Next() {
		var id uuid.UUID
		var r RequesterRow
		if err := rows.Scan(&id, &r.Role, &r.DivisionID, &r.IsActive); err != nil {
			return RequesterRow{}, fmt.Errorf("scan requester: %w", err)
		}
		if id == userID {
			requester, found = r, true
		}
	}
	if err := rows.Err(); err != nil {
		return RequesterRow{}, fmt.Errorf("lock requester: %w", err)
	}
	if !found {
		return RequesterRow{}, fmt.Errorf("lock requester: %w", pgx.ErrNoRows)
	}
	return requester, nil
}

func (s *Store) HasOverlappingLeave(ctx context.Context, userID uuid.UUID, start, end time.Time) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx, `
select exists(
	select 1
	from leave_requests
	where user_id = $1 and status in ('pending', 'approved') and start_date <= $3 and end_date >= $2
)`, userID, start, end).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check overlapping leave: %w", err)
	}
	return exists, nil
}

func (s *Store) InsertLeaveRequest(ctx context.Context, lr LeaveRequestRow) error {
	_, err := s.db.Exec(ctx, `
insert into leave_requests (id, user_id, division_id, leave_type, start_date, end_date, days_count, reason)
values ($1, $2, $3, $4, $5, $6, $7, $8)
`, lr.ID, lr.UserID, lr.DivisionID, lr.LeaveType, lr.StartDate, lr.EndDate, lr.DaysCount, lr.Reason)
	if err != nil {
		return fmt.Errorf("insert leave request: %w", err)
	}
	return nil
}

func (s *Store) GetLeaveRequest(ctx context.Context, id uuid.UUID) (LeaveRequestRow, error) {
	return scanLeaveRequest(s.db.QueryRow(ctx, selectLeaveBase+`where lr.id = $1`, id))
}

func (s *Store) ListLeaveRequests(ctx context.Context, userID *uuid.UUID) ([]LeaveRequestRow, error) {
	rows, err := s.db.Query(ctx, selectLeaveBase+`
where $1::uuid is null or lr.user_id = $1
order by lr.created_at desc, lr.id desc
`, userID)
	if err != nil {
		return nil, fmt.Errorf("query leave requests: %w", err)
	}
	defer rows.Close()

	var items []LeaveRequestRow
	for rows.Next() {
		item, err := scanLeaveRequest(rows)
		if err != nil {
			return nil, fmt.Errorf("scan leave request: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate leave requests: %w", err)
	}
	return items, nil
}

func (s *Store) CloseLeaveRequest(ctx context.Context, id uuid.UUID, status string, reviewerID *uuid.UUID, note *string) (bool, error) {
	tag, err := s.db.Exec(ctx, `
update leave_requests
set status = $2,
    reviewed_by = $3,
    reviewed_at = case when $3::uuid is null then null else now() end,
    review_note = $4
where id = $1 and status = 'pending'
`, id, status, reviewerID, note)
	if err != nil {
		return false, fmt.Errorf("close leave request: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

type AbsenceRow struct {
	UserID       uuid.UUID
	UserName     string
	DivisionName *string
	LeaveType    string
	EndDate      time.Time
}

func (s *Store) ListAbsences(ctx context.Context, day time.Time) ([]AbsenceRow, error) {
	rows, err := s.db.Query(ctx, `
select lr.user_id, u.name, d.name, lr.leave_type, lr.end_date
from leave_requests lr
join users u on u.id = lr.user_id
left join divisions d on d.id = u.division_id
where lr.status = 'approved' and u.is_active and $1 between lr.start_date and lr.end_date
order by u.name, lr.id
`, day)
	if err != nil {
		return nil, fmt.Errorf("query absences: %w", err)
	}
	defer rows.Close()

	var items []AbsenceRow
	for rows.Next() {
		var a AbsenceRow
		if err := rows.Scan(&a.UserID, &a.UserName, &a.DivisionName, &a.LeaveType, &a.EndDate); err != nil {
			return nil, fmt.Errorf("scan absence: %w", err)
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate absences: %w", err)
	}
	return items, nil
}

func (s *Store) CountActiveEmployees(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `
select count(*)
from users u
left join employee_profiles ep on ep.user_id = u.id
where u.is_active and coalesce(ep.employment_status, 'active') in ('active', 'probation')
`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count active employees: %w", err)
	}
	return n, nil
}

func (s *Store) CountAnnualLeaveDays(ctx context.Context, userID uuid.UUID, year int) (int, error) {
	var days int
	err := s.db.QueryRow(ctx, `
select coalesce(sum(least(end_date, make_date($2, 12, 31)) - greatest(start_date, make_date($2, 1, 1)) + 1), 0)
from leave_requests
where user_id = $1 and leave_type = 'annual' and status in ('pending', 'approved')
  and start_date <= make_date($2, 12, 31) and end_date >= make_date($2, 1, 1)
`, userID, year).Scan(&days)
	if err != nil {
		return 0, fmt.Errorf("count annual leave days: %w", err)
	}
	return days, nil
}
