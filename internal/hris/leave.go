package hris

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	SubjectLeave = "leave_request"

	LeaveAnnual = "annual"
	LeaveSick   = "sick"
	LeaveOther  = "other"

	ActionLeaveCreated = "hris.leave_created"
	ActionLeaveClosed  = "hris.leave_closed"

	maxReasonLength = 2000
	maxLeaveDays    = 365

	maxAnnualLeaveDays = 365
)

var leaveTitles = map[string]string{
	LeaveAnnual: "Cuti",
	LeaveSick:   "Izin sakit",
	LeaveOther:  "Izin tidak masuk",
}

var monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

type LeaveRequest struct {
	ID                 uuid.UUID  `json:"id"`
	UserID             uuid.UUID  `json:"user_id"`
	UserName           string     `json:"user_name"`
	DivisionID         *uuid.UUID `json:"division_id"`
	ApprovalID         *uuid.UUID `json:"approval_id"`
	ApproverID         *uuid.UUID `json:"approver_id"`
	ApproverDivisionID *uuid.UUID `json:"approver_division_id"`
	LeaveType          string     `json:"leave_type"`
	StartDate          string     `json:"start_date"`
	EndDate            string     `json:"end_date"`
	DaysCount          int        `json:"days_count"`
	Reason             string     `json:"reason"`
	Status             string     `json:"status"`
	ReviewedBy         *uuid.UUID `json:"reviewed_by"`
	ReviewedAt         *time.Time `json:"reviewed_at"`
	ReviewNote         *string    `json:"review_note"`
	CreatedAt          time.Time  `json:"created_at"`
}

func toLeaveRequest(r store.LeaveRequestRow) LeaveRequest {
	return LeaveRequest{
		ID:                 r.ID,
		UserID:             r.UserID,
		UserName:           r.UserName,
		DivisionID:         r.DivisionID,
		ApprovalID:         r.ApprovalID,
		ApproverID:         r.ApproverID,
		ApproverDivisionID: r.ApproverDivisionID,
		LeaveType:          r.LeaveType,
		StartDate:          r.StartDate.Format(time.DateOnly),
		EndDate:            r.EndDate.Format(time.DateOnly),
		DaysCount:          r.DaysCount,
		Reason:             r.Reason,
		Status:             r.Status,
		ReviewedBy:         r.ReviewedBy,
		ReviewedAt:         utcPtr(r.ReviewedAt),
		ReviewNote:         r.ReviewNote,
		CreatedAt:          r.CreatedAt.UTC(),
	}
}

func (s *Service) ListLeaves(ctx context.Context, actor contract.Actor, scope string) ([]LeaveRequest, error) {
	var userID *uuid.UUID
	switch scope {
	case "", "mine":
		userID = &actor.ID
	case "all":
		if !managesHR(actor) {
			return nil, platform.ErrForbidden
		}
	default:
		return nil, platform.Validation("Parameter scope harus mine atau all.")
	}
	rows, err := s.q.ListLeaveRequests(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list leaves: %w", err)
	}
	out := make([]LeaveRequest, 0, len(rows))
	for _, r := range rows {
		out = append(out, toLeaveRequest(r))
	}
	return out, nil
}

type CreateLeaveInput struct {
	LeaveType  string     `json:"leave_type"`
	StartDate  string     `json:"start_date"`
	EndDate    string     `json:"end_date"`
	Reason     string     `json:"reason"`
	ApproverID *uuid.UUID `json:"approver_id"`
}

func parseLeave(in CreateLeaveInput, today time.Time) (store.LeaveRequestRow, error) {
	if _, ok := leaveTitles[in.LeaveType]; !ok {
		return store.LeaveRequestRow{}, platform.Validation("Jenis pengajuan harus annual, sick, atau other.")
	}
	start, err := parseDate(in.StartDate, "start_date")
	if err != nil {
		return store.LeaveRequestRow{}, err
	}
	end, err := parseDate(in.EndDate, "end_date")
	if err != nil {
		return store.LeaveRequestRow{}, err
	}
	if end.Before(start) {
		return store.LeaveRequestRow{}, platform.Validation("Tanggal selesai harus sama atau setelah tanggal mulai.")
	}
	if end.After(start.AddDate(0, 0, maxLeaveDays-1)) {
		return store.LeaveRequestRow{}, platform.Validation(fmt.Sprintf("Durasi maksimal %d hari.", maxLeaveDays))
	}
	if start.Before(today.AddDate(-1, 0, 0)) || end.After(today.AddDate(1, 0, 0)) {
		return store.LeaveRequestRow{}, platform.Validation("Tanggal paling jauh 1 tahun ke belakang atau 1 tahun ke depan.")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return store.LeaveRequestRow{}, platform.Validation("Alasan wajib diisi.")
	}
	if utf8.RuneCountInString(reason) > maxReasonLength {
		return store.LeaveRequestRow{}, platform.Validation(fmt.Sprintf("Alasan maksimal %d karakter.", maxReasonLength))
	}
	return store.LeaveRequestRow{
		ID:        uuid.New(),
		LeaveType: in.LeaveType,
		StartDate: start,
		EndDate:   end,
		DaysCount: inclusiveDays(start, end),
		Reason:    reason,
	}, nil
}

func (s *Service) CreateLeave(ctx context.Context, actor contract.Actor, in CreateLeaveInput) (LeaveRequest, error) {
	if actor.Role == contract.RoleAdmin {
		return LeaveRequest{}, platform.ErrForbidden
	}
	leave, err := parseLeave(in, s.today())
	if err != nil {
		return LeaveRequest{}, err
	}
	var created store.LeaveRequestRow
	var approvalID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		requester, err := q.LockRequester(ctx, actor.ID, in.ApproverID)
		if err != nil {
			return err
		}
		if !requester.IsActive {
			return platform.ErrUnauthenticated
		}
		if requester.Role == contract.RoleAdmin {
			return platform.ErrForbidden
		}
		actor.Role, actor.DivisionID = requester.Role, requester.DivisionID
		leave.UserID, leave.DivisionID = actor.ID, actor.DivisionID
		overlaps, err := q.HasOverlappingLeave(ctx, actor.ID, leave.StartDate, leave.EndDate)
		if err != nil {
			return err
		}
		if overlaps {
			return platform.Validation("Anda sudah punya cuti atau izin di tanggal itu.")
		}
		if err := checkAnnualQuota(ctx, q, leave); err != nil {
			return err
		}
		if err := q.InsertLeaveRequest(ctx, leave); err != nil {
			return err
		}
		approvalID, err = s.approvals.RequestTx(ctx, tx, contract.ApprovalRequest{
			Requester:             actor,
			ApproverID:            in.ApproverID,
			ApproverInOwnDivision: true,
			SubjectType:           SubjectLeave,
			SubjectID:             leave.ID,
			Title:                 leaveTitle(leave),
			Description:           &leave.Reason,
		})
		if err != nil {
			return err
		}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionLeaveCreated, SubjectLeave, leave.ID.String(), map[string]any{
			"leave_type": leave.LeaveType,
			"days_count": leave.DaysCount,
		}); err != nil {
			return err
		}
		created, err = q.GetLeaveRequest(ctx, leave.ID)
		if err != nil {
			return fmt.Errorf("reload leave request: %w", err)
		}
		return nil
	})
	if err != nil {
		return LeaveRequest{}, fmt.Errorf("create leave: %w", err)
	}
	if err := s.approvals.Announce(ctx, approvalID); err != nil {
		slog.ErrorContext(ctx, "announce leave approval", "approval_id", approvalID, "error", err)
	}
	return toLeaveRequest(created), nil
}

func checkAnnualQuota(ctx context.Context, q *store.Store, leave store.LeaveRequestRow) error {
	if leave.LeaveType != LeaveAnnual {
		return nil
	}
	employee, err := q.GetEmployee(ctx, leave.UserID)
	if err != nil {
		return fmt.Errorf("read annual leave quota: %w", err)
	}
	quota := employee.AnnualLeaveDays
	for year := leave.StartDate.Year(); year <= leave.EndDate.Year(); year++ {
		used, err := q.CountAnnualLeaveDays(ctx, leave.UserID, year)
		if err != nil {
			return err
		}
		requested := daysInYear(leave.StartDate, leave.EndDate, year)
		if used+requested > quota {
			return platform.Validation(fmt.Sprintf("Jatah cuti %d tidak cukup: diajukan %d hari, sisa %d hari.", year, requested, remainingAnnualDays(quota, used)))
		}
	}
	return nil
}

func daysInYear(start, end time.Time, year int) int {
	first := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	if start.Before(first) {
		start = first
	}
	if end.After(last) {
		end = last
	}
	return inclusiveDays(start, end)
}

func inclusiveDays(start, end time.Time) int {
	return int(end.Sub(start)/(24*time.Hour)) + 1
}

func remainingAnnualDays(quota, used int) int {
	return max(quota-used, 0)
}

type LeaveBalance struct {
	Year          int `json:"year"`
	TotalDays     int `json:"total_days"`
	UsedDays      int `json:"used_days"`
	RemainingDays int `json:"remaining_days"`
}

func (s *Service) GetLeaveBalance(ctx context.Context, actor contract.Actor) (LeaveBalance, error) {
	if actor.Role == contract.RoleAdmin {
		return LeaveBalance{}, platform.ErrForbidden
	}
	employee, err := s.q.GetEmployee(ctx, actor.ID)
	if err != nil {
		return LeaveBalance{}, fmt.Errorf("leave balance: %w", err)
	}
	year := s.today().Year()
	used, err := s.q.CountAnnualLeaveDays(ctx, actor.ID, year)
	if err != nil {
		return LeaveBalance{}, fmt.Errorf("leave balance: %w", err)
	}
	return LeaveBalance{Year: year, TotalDays: employee.AnnualLeaveDays, UsedDays: used, RemainingDays: remainingAnnualDays(employee.AnnualLeaveDays, used)}, nil
}

func (s *Service) closeLeave(ctx context.Context, tx pgx.Tx, result contract.ApprovalResult) error {
	var reviewer *uuid.UUID
	if result.Status != "cancelled" {
		reviewer = &result.ActorID
	}
	closed, err := s.q.WithTx(tx).CloseLeaveRequest(ctx, result.SubjectID, result.Status, reviewer, result.Note)
	if err != nil {
		return err
	}
	if !closed {
		return platform.ErrInvalidTransition
	}
	return s.audit.LogTx(ctx, tx, &result.ActorID, ActionLeaveClosed, SubjectLeave, result.SubjectID.String(), map[string]any{
		"status": result.Status,
	})
}

func leaveTitle(leave store.LeaveRequestRow) string {
	title := leaveTitles[leave.LeaveType] + ": " + dateLabel(leave.StartDate)
	if !leave.EndDate.Equal(leave.StartDate) {
		title += " - " + dateLabel(leave.EndDate)
	}
	return fmt.Sprintf("%s (%d hari)", title, leave.DaysCount)
}

func dateLabel(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), monthNames[t.Month()-1], t.Year())
}

type Absence struct {
	UserID       uuid.UUID `json:"user_id"`
	UserName     string    `json:"user_name"`
	DivisionName *string   `json:"division_name"`
	LeaveType    string    `json:"leave_type"`
	EndDate      string    `json:"end_date"`
}

type Summary struct {
	Date            string    `json:"date"`
	ActiveEmployees int       `json:"active_employees"`
	AbsentToday     []Absence `json:"absent_today"`
}

func (s *Service) GetSummary(ctx context.Context, actor contract.Actor) (Summary, error) {
	if !managesHR(actor) {
		return Summary{}, platform.ErrForbidden
	}
	today := s.today()
	active, err := s.q.CountActiveEmployees(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("hris summary: %w", err)
	}
	rows, err := s.q.ListAbsences(ctx, today)
	if err != nil {
		return Summary{}, fmt.Errorf("hris summary: %w", err)
	}
	out := Summary{Date: today.Format(time.DateOnly), ActiveEmployees: active, AbsentToday: make([]Absence, 0, len(rows))}
	for _, r := range rows {
		out.AbsentToday = append(out.AbsentToday, Absence{
			UserID:       r.UserID,
			UserName:     r.UserName,
			DivisionName: r.DivisionName,
			LeaveType:    r.LeaveType,
			EndDate:      r.EndDate.Format(time.DateOnly),
		})
	}
	return out, nil
}
