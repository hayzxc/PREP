package hris

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris/store"
	"inventaris-kantor.local/internal/platform"
)

const (
	ActionEmployeeUpdated   = "hris.employee_updated"
	ActionPayrollCreated    = "hris.payroll_created"
	ActionPayrollItemUpdate = "hris.payroll_item_updated"
	ActionPayrollFinalized  = "hris.payroll_finalized"

	maxTextLength = 500
	maxAmount     = 1_000_000_000_000
)

var (
	errAlreadyClockedIn  = platform.NewError(http.StatusConflict, "already_clocked_in", "Anda sudah melakukan clock-in hari ini.")
	errAlreadyClockedOut = platform.NewError(http.StatusConflict, "already_clocked_out", "Anda sudah melakukan clock-out hari ini.")
	errDuplicatePeriod   = platform.NewError(http.StatusConflict, "duplicate_period", "Periode payroll untuk bulan tersebut sudah ada.")
)

var _ contract.EmployeeMutations = (*Service)(nil)

type Service struct {
	pool       *pgxpool.Pool
	q          *store.Store
	channels   contract.DivisionChannels
	approvals  contract.Approvals
	reassigner contract.ApprovalReassigner
	audit      contract.Auditor
	office     *time.Location
	now        func() time.Time
}

func NewService(pool *pgxpool.Pool, channels contract.DivisionChannels, approvals contract.Approvals, reassigner contract.ApprovalReassigner, audit contract.Auditor, office *time.Location) (*Service, error) {
	s := &Service{
		pool:       pool,
		q:          store.New(pool),
		channels:   channels,
		approvals:  approvals,
		reassigner: reassigner,
		audit:      audit,
		office:     office,
		now:        time.Now,
	}
	if err := approvals.Handle(SubjectLeave, s.closeLeave); err != nil {
		return nil, fmt.Errorf("register leave approvals: %w", err)
	}
	return s, nil
}

func managesHR(actor contract.Actor) bool {
	return actor.Role == contract.RoleHR || actor.Role == contract.RoleAdmin
}

func (s *Service) today() time.Time {
	return dateOnly(s.now().In(s.office))
}

type Employee struct {
	UserID           uuid.UUID  `json:"user_id"`
	Name             string     `json:"name"`
	Email            string     `json:"email,omitempty"`
	Role             string     `json:"role"`
	DivisionID       *uuid.UUID `json:"division_id"`
	DivisionName     *string    `json:"division_name,omitempty"`
	EmployeeCode     *string    `json:"employee_code"`
	JobTitle         *string    `json:"job_title"`
	EmploymentStatus string     `json:"employment_status"`
	JoinedAt         *string    `json:"joined_at"`
	Phone            *string    `json:"phone"`
	Address          *string    `json:"address"`
	BankName         *string    `json:"bank_name,omitempty"`
	BankAccount      *string    `json:"bank_account,omitempty"`
	BaseSalary       *int64     `json:"base_salary,omitempty"`
	Allowances       *int64     `json:"allowances,omitempty"`
	AnnualLeaveDays  *int       `json:"annual_leave_days,omitempty"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func toEmployee(r store.EmployeeRow, includeSensitive bool) Employee {
	var joinedAt *string
	if r.JoinedAt != nil {
		s := r.JoinedAt.Format(time.DateOnly)
		joinedAt = &s
	}
	emp := Employee{
		UserID:           r.UserID,
		Name:             r.Name,
		Role:             r.Role,
		DivisionID:       r.DivisionID,
		DivisionName:     r.DivisionName,
		EmployeeCode:     r.EmployeeCode,
		JobTitle:         r.JobTitle,
		EmploymentStatus: r.EmploymentStatus,
		JoinedAt:         joinedAt,
		Phone:            r.Phone,
		Address:          r.Address,
		UpdatedAt:        r.UpdatedAt.UTC(),
	}
	if includeSensitive {
		base := r.BaseSalary
		allow := r.Allowances
		emp.Email = r.Email
		emp.BankName = r.BankName
		emp.BankAccount = r.BankAccount
		emp.BaseSalary = &base
		emp.Allowances = &allow
		days := r.AnnualLeaveDays
		emp.AnnualLeaveDays = &days
	}
	return emp
}

type EmployeeMutation struct {
	ID             uuid.UUID  `json:"id"`
	UserID         uuid.UUID  `json:"user_id"`
	FromDivisionID *uuid.UUID `json:"from_division_id"`
	ToDivisionID   *uuid.UUID `json:"to_division_id"`
	FromJobTitle   *string    `json:"from_job_title"`
	ToJobTitle     *string    `json:"to_job_title"`
	EffectiveDate  string     `json:"effective_date"`
	Reason         *string    `json:"reason"`
	CreatedBy      uuid.UUID  `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
}

func toMutation(r store.MutationRow) EmployeeMutation {
	return EmployeeMutation{
		ID:             r.ID,
		UserID:         r.UserID,
		FromDivisionID: r.FromDivisionID,
		ToDivisionID:   r.ToDivisionID,
		FromJobTitle:   r.FromJobTitle,
		ToJobTitle:     r.ToJobTitle,
		EffectiveDate:  r.EffectiveDate.Format(time.DateOnly),
		Reason:         r.Reason,
		CreatedBy:      r.CreatedBy,
		CreatedAt:      r.CreatedAt.UTC(),
	}
}

type AttendanceRecord struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	UserName   string     `json:"user_name,omitempty"`
	Date       string     `json:"date"`
	ClockInAt  *time.Time `json:"clock_in_at"`
	ClockOutAt *time.Time `json:"clock_out_at"`
	Status     string     `json:"status"`
	Note       *string    `json:"note"`
}

func toAttendance(r store.AttendanceRow) AttendanceRecord {
	return AttendanceRecord{
		ID:         r.ID,
		UserID:     r.UserID,
		UserName:   r.UserName,
		Date:       r.WorkDate.Format(time.DateOnly),
		ClockInAt:  utcPtr(r.ClockInAt),
		ClockOutAt: utcPtr(r.ClockOutAt),
		Status:     r.Status,
		Note:       r.Note,
	}
}

type TodayAttendance struct {
	Date   string            `json:"date"`
	Record *AttendanceRecord `json:"record"`
}

type PayrollPeriod struct {
	ID          uuid.UUID  `json:"id"`
	PeriodMonth string     `json:"period_month"`
	Status      string     `json:"status"`
	TotalGross  int64      `json:"total_gross"`
	TotalNet    int64      `json:"total_net"`
	ItemCount   int        `json:"item_count"`
	FinalizedBy *uuid.UUID `json:"finalized_by"`
	FinalizedAt *time.Time `json:"finalized_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toPayrollPeriod(r store.PayrollPeriodRow) PayrollPeriod {
	return PayrollPeriod{
		ID:          r.ID,
		PeriodMonth: r.PeriodMonth,
		Status:      r.Status,
		TotalGross:  r.TotalGross,
		TotalNet:    r.TotalNet,
		ItemCount:   r.ItemCount,
		FinalizedBy: r.FinalizedBy,
		FinalizedAt: utcPtr(r.FinalizedAt),
		CreatedAt:   r.CreatedAt.UTC(),
	}
}

type PayrollItem struct {
	ID           uuid.UUID `json:"id"`
	PeriodID     uuid.UUID `json:"period_id"`
	UserID       uuid.UUID `json:"user_id"`
	UserName     string    `json:"user_name,omitempty"`
	DivisionName *string   `json:"division_name,omitempty"`
	EmployeeCode *string   `json:"employee_code,omitempty"`
	JobTitle     *string   `json:"job_title,omitempty"`
	BaseSalary   int64     `json:"base_salary"`
	Allowances   int64     `json:"allowances"`
	OvertimePay  int64     `json:"overtime_pay"`
	Deductions   int64     `json:"deductions"`
	NetSalary    int64     `json:"net_salary"`
	Note         *string   `json:"note"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func toPayrollItem(r store.PayrollItemRow) PayrollItem {
	return PayrollItem{
		ID:           r.ID,
		PeriodID:     r.PeriodID,
		UserID:       r.UserID,
		UserName:     r.UserName,
		DivisionName: r.DivisionName,
		EmployeeCode: r.EmployeeCode,
		JobTitle:     r.JobTitle,
		BaseSalary:   r.BaseSalary,
		Allowances:   r.Allowances,
		OvertimePay:  r.OvertimePay,
		Deductions:   r.Deductions,
		NetSalary:    r.NetSalary,
		Note:         r.Note,
		UpdatedAt:    r.UpdatedAt.UTC(),
	}
}

type PayrollPeriodDetail struct {
	PayrollPeriod
	Items []PayrollItem `json:"items"`
}

type Payslip struct {
	ID           uuid.UUID `json:"id"`
	PeriodID     uuid.UUID `json:"period_id"`
	PeriodMonth  string    `json:"period_month"`
	UserID       uuid.UUID `json:"user_id"`
	EmployeeName string    `json:"employee_name"`
	EmployeeCode *string   `json:"employee_code"`
	JobTitle     *string   `json:"job_title"`
	DivisionName *string   `json:"division_name"`
	BankName     *string   `json:"bank_name"`
	BankAccount  *string   `json:"bank_account"`
	BaseSalary   int64     `json:"base_salary"`
	Allowances   int64     `json:"allowances"`
	OvertimePay  int64     `json:"overtime_pay"`
	Deductions   int64     `json:"deductions"`
	NetSalary    int64     `json:"net_salary"`
	Note         *string   `json:"note"`
	FinalizedAt  time.Time `json:"finalized_at"`
}

func toPayslip(r store.PayslipRow) Payslip {
	return Payslip{
		ID:           r.ID,
		PeriodID:     r.PeriodID,
		PeriodMonth:  r.PeriodMonth,
		UserID:       r.UserID,
		EmployeeName: r.EmployeeName,
		EmployeeCode: r.EmployeeCode,
		JobTitle:     r.JobTitle,
		DivisionName: r.DivisionName,
		BankName:     r.BankName,
		BankAccount:  r.BankAccount,
		BaseSalary:   r.BaseSalary,
		Allowances:   r.Allowances,
		OvertimePay:  r.OvertimePay,
		Deductions:   r.Deductions,
		NetSalary:    r.NetSalary,
		Note:         r.Note,
		FinalizedAt:  r.FinalizedAt.UTC(),
	}
}

func (s *Service) ListEmployees(ctx context.Context, actor contract.Actor, divisionParam string) ([]Employee, error) {
	var divisionID *uuid.UUID
	if divisionParam != "" {
		id, err := uuid.Parse(divisionParam)
		if err != nil {
			return nil, platform.Validation("Parameter division_id tidak valid.")
		}
		divisionID = &id
	}

	var includeSensitive bool
	switch actor.Role {
	case contract.RoleHR, contract.RoleAdmin:
		includeSensitive = true
	case contract.RoleHead:
		if actor.DivisionID == nil {
			return nil, platform.ErrForbidden
		}
		if divisionID != nil && *divisionID != *actor.DivisionID {
			return nil, platform.ErrForbidden
		}
		divisionID = actor.DivisionID
		includeSensitive = false
	default:
		return nil, platform.ErrForbidden
	}

	rows, err := s.q.ListEmployees(ctx, divisionID)
	if err != nil {
		return nil, fmt.Errorf("list employees: %w", err)
	}
	out := make([]Employee, 0, len(rows))
	for _, r := range rows {
		out = append(out, toEmployee(r, includeSensitive))
	}
	return out, nil
}

func (s *Service) GetMyProfile(ctx context.Context, actor contract.Actor) (Employee, error) {
	row, err := s.q.GetEmployee(ctx, actor.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, platform.ErrNotFound
	}
	if err != nil {
		return Employee{}, fmt.Errorf("get my profile: %w", err)
	}
	return toEmployee(row, true), nil
}

type UpdateEmployeeInput struct {
	EmployeeCode     platform.Optional[string]    `json:"employee_code"`
	JobTitle         platform.Optional[string]    `json:"job_title"`
	EmploymentStatus platform.Optional[string]    `json:"employment_status"`
	JoinedAt         platform.Optional[string]    `json:"joined_at"`
	Phone            platform.Optional[string]    `json:"phone"`
	Address          platform.Optional[string]    `json:"address"`
	BankName         platform.Optional[string]    `json:"bank_name"`
	BankAccount      platform.Optional[string]    `json:"bank_account"`
	BaseSalary       platform.Optional[int64]     `json:"base_salary"`
	Allowances       platform.Optional[int64]     `json:"allowances"`
	AnnualLeaveDays  platform.Optional[int]       `json:"annual_leave_days"`
	DivisionID       platform.Optional[uuid.UUID] `json:"division_id"`
	MutationReason   platform.Optional[string]    `json:"mutation_reason"`
	EffectiveDate    platform.Optional[string]    `json:"effective_date"`
}

func (s *Service) UpdateEmployee(ctx context.Context, actor contract.Actor, userID uuid.UUID, in UpdateEmployeeInput) (Employee, error) {
	if !managesHR(actor) {
		return Employee{}, platform.ErrForbidden
	}
	if userID == uuid.Nil {
		return Employee{}, platform.ErrNotFound
	}
	if err := validateEmployeeInput(in); err != nil {
		return Employee{}, err
	}

	effectiveDate := s.today()
	if in.EffectiveDate.Set && !in.EffectiveDate.Null {
		parsed, err := parseDate(in.EffectiveDate.Value, "effective_date")
		if err != nil {
			return Employee{}, err
		}
		effectiveDate = parsed
	}

	var joinedAtParsed *time.Time
	if in.JoinedAt.Set && !in.JoinedAt.Null {
		parsed, err := parseDate(in.JoinedAt.Value, "joined_at")
		if err != nil {
			return Employee{}, err
		}
		joinedAtParsed = &parsed
	}

	var updated store.EmployeeRow
	var changedChannels []uuid.UUID
	var reassigned []contract.ReassignedApproval
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetEmployeeForUpdate(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}

		next := cur
		applyOptionalText(&next.EmployeeCode, in.EmployeeCode)
		applyOptionalText(&next.JobTitle, in.JobTitle)
		if in.EmploymentStatus.Set {
			next.EmploymentStatus = in.EmploymentStatus.Value
		}
		if in.JoinedAt.Set {
			next.JoinedAt = joinedAtParsed
		}
		applyOptionalText(&next.Phone, in.Phone)
		applyOptionalText(&next.Address, in.Address)
		applyOptionalText(&next.BankName, in.BankName)
		applyOptionalText(&next.BankAccount, in.BankAccount)
		if in.BaseSalary.Set {
			if in.BaseSalary.Null {
				next.BaseSalary = 0
			} else {
				next.BaseSalary = in.BaseSalary.Value
			}
		}
		if in.Allowances.Set {
			if in.Allowances.Null {
				next.Allowances = 0
			} else {
				next.Allowances = in.Allowances.Value
			}
		}
		if in.AnnualLeaveDays.Set {
			next.AnnualLeaveDays = in.AnnualLeaveDays.Value
		}
		if in.DivisionID.Set {
			next.DivisionID = in.DivisionID.Ptr()
		}

		changed := changedFields(cur, next)
		if len(changed) == 0 {
			updated = cur
			return nil
		}
		divisionChanged := !sameUUIDPtr(cur.DivisionID, next.DivisionID)
		jobTitleChanged := !sameStrPtr(cur.JobTitle, next.JobTitle)

		if divisionChanged {
			if err := validateDivisionPlacement(ctx, q, cur.Role, next.DivisionID); err != nil {
				return err
			}
			if err := q.UpdateUserDivision(ctx, userID, next.DivisionID); err != nil {
				return fmt.Errorf("update user division: %w", err)
			}
			changedChannels, err = s.channels.SyncMember(ctx, tx, userID, next.DivisionID)
			if err != nil {
				return fmt.Errorf("sync division channel: %w", err)
			}
			reassigned, err = s.reassigner.ReassignTx(ctx, tx, userID, actor.ID)
			if err != nil {
				return err
			}
		}

		err = q.UpsertEmployeeProfile(ctx, store.UpsertProfileParams{
			UserID:           userID,
			EmployeeCode:     next.EmployeeCode,
			JobTitle:         next.JobTitle,
			EmploymentStatus: next.EmploymentStatus,
			JoinedAt:         next.JoinedAt,
			Phone:            next.Phone,
			Address:          next.Address,
			BankName:         next.BankName,
			BankAccount:      next.BankAccount,
			BaseSalary:       next.BaseSalary,
			Allowances:       next.Allowances,
			AnnualLeaveDays:  next.AnnualLeaveDays,
		})
		if platform.IsUniqueViolation(err, "employee_profiles_employee_code_key") {
			return platform.Validation("Kode karyawan sudah dipakai.")
		}
		if err != nil {
			return fmt.Errorf("upsert employee profile: %w", err)
		}

		if divisionChanged || jobTitleChanged {
			var reason *string
			applyOptionalText(&reason, in.MutationReason)
			if err := q.InsertMutation(ctx, store.MutationRow{
				ID:             uuid.New(),
				UserID:         userID,
				FromDivisionID: cur.DivisionID,
				ToDivisionID:   next.DivisionID,
				FromJobTitle:   cur.JobTitle,
				ToJobTitle:     next.JobTitle,
				EffectiveDate:  effectiveDate,
				Reason:         reason,
				CreatedBy:      actor.ID,
			}); err != nil {
				return err
			}
		}

		detail := map[string]any{
			"division_changed":  divisionChanged,
			"job_title_changed": jobTitleChanged,
			"changed_fields":    changed,
		}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionEmployeeUpdated, "employee", userID.String(), detail); err != nil {
			return err
		}

		updated, err = q.GetEmployee(ctx, userID)
		if err != nil {
			return fmt.Errorf("reload employee: %w", err)
		}
		return nil
	})
	if err != nil {
		return Employee{}, err
	}

	if len(changedChannels) > 0 {
		s.channels.AnnounceChanged(ctx, changedChannels, []uuid.UUID{userID})
	}
	s.reassigner.AnnounceReassigned(ctx, reassigned)
	return toEmployee(updated, true), nil
}

func changedFields(cur, next store.EmployeeRow) []string {
	var names []string
	for _, field := range []struct {
		name string
		same bool
	}{
		{"employee_code", sameStrPtr(cur.EmployeeCode, next.EmployeeCode)},
		{"job_title", sameStrPtr(cur.JobTitle, next.JobTitle)},
		{"employment_status", cur.EmploymentStatus == next.EmploymentStatus},
		{"joined_at", sameTimePtr(cur.JoinedAt, next.JoinedAt)},
		{"phone", sameStrPtr(cur.Phone, next.Phone)},
		{"address", sameStrPtr(cur.Address, next.Address)},
		{"bank_name", sameStrPtr(cur.BankName, next.BankName)},
		{"bank_account", sameStrPtr(cur.BankAccount, next.BankAccount)},
		{"base_salary", cur.BaseSalary == next.BaseSalary},
		{"allowances", cur.Allowances == next.Allowances},
		{"annual_leave_days", cur.AnnualLeaveDays == next.AnnualLeaveDays},
		{"division_id", sameUUIDPtr(cur.DivisionID, next.DivisionID)},
	} {
		if !field.same {
			names = append(names, field.name)
		}
	}
	return names
}

func (s *Service) RecordDivisionChange(ctx context.Context, tx pgx.Tx, change contract.DivisionChange) error {
	q := s.q.WithTx(tx)
	employee, err := q.GetEmployee(ctx, change.UserID)
	if err != nil {
		return fmt.Errorf("record division change: get employee: %w", err)
	}
	if err := q.InsertMutation(ctx, store.MutationRow{
		ID:             uuid.New(),
		UserID:         change.UserID,
		FromDivisionID: change.FromDivisionID,
		ToDivisionID:   change.ToDivisionID,
		FromJobTitle:   employee.JobTitle,
		ToJobTitle:     employee.JobTitle,
		EffectiveDate:  s.today(),
		CreatedBy:      change.ActorID,
	}); err != nil {
		return fmt.Errorf("record division change: %w", err)
	}
	return nil
}

func (s *Service) ListMutations(ctx context.Context, actor contract.Actor, userID uuid.UUID) ([]EmployeeMutation, error) {
	if userID == uuid.Nil {
		return nil, platform.ErrNotFound
	}
	target, err := s.q.GetEmployee(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, platform.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get target employee: %w", err)
	}

	allowed := managesHR(actor) ||
		actor.ID == userID ||
		(actor.Role == contract.RoleHead && actor.DivisionID != nil && target.DivisionID != nil && *actor.DivisionID == *target.DivisionID)
	if !allowed {
		return nil, platform.ErrForbidden
	}

	rows, err := s.q.ListMutations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list mutations: %w", err)
	}
	out := make([]EmployeeMutation, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMutation(r))
	}
	return out, nil
}

func (s *Service) GetTodayAttendance(ctx context.Context, actor contract.Actor) (TodayAttendance, error) {
	today := s.today()
	res := TodayAttendance{Date: today.Format(time.DateOnly)}
	row, err := s.q.GetAttendanceByDate(ctx, actor.ID, today, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return res, nil
	}
	if err != nil {
		return TodayAttendance{}, fmt.Errorf("get today attendance: %w", err)
	}
	rec := toAttendance(row)
	res.Record = &rec
	return res, nil
}

func (s *Service) ClockIn(ctx context.Context, actor contract.Actor, rawNote string) (AttendanceRecord, error) {
	note, err := cleanOptionalNote(rawNote)
	if err != nil {
		return AttendanceRecord{}, err
	}
	now := s.now()
	today := s.today()

	var rec store.AttendanceRow
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		_, err := q.GetAttendanceByDate(ctx, actor.ID, today, true)
		if err == nil {
			return errAlreadyClockedIn
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check today attendance: %w", err)
		}

		rec, err = q.InsertAttendanceClockIn(ctx, uuid.New(), actor.ID, today, now, "present", note)
		if platform.IsUniqueViolation(err, "attendance_logs_user_id_work_date_key") {
			return errAlreadyClockedIn
		}
		if err != nil {
			return fmt.Errorf("insert clock in: %w", err)
		}
		return nil
	})
	if err != nil {
		return AttendanceRecord{}, err
	}
	return toAttendance(rec), nil
}

func (s *Service) ClockOut(ctx context.Context, actor contract.Actor, rawNote string) (AttendanceRecord, error) {
	note, err := cleanOptionalNote(rawNote)
	if err != nil {
		return AttendanceRecord{}, err
	}
	now := s.now()
	today := s.today()

	var rec store.AttendanceRow
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetAttendanceByDate(ctx, actor.ID, today, true)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock today attendance: %w", err)
		}
		if err != nil || cur.ClockInAt == nil {
			return platform.Validation("Anda belum melakukan clock-in hari ini.")
		}
		if cur.ClockOutAt != nil {
			return errAlreadyClockedOut
		}

		rec, err = q.UpdateAttendanceClockOut(ctx, cur.ID, now, note)
		if err != nil {
			return fmt.Errorf("update clock out: %w", err)
		}
		return nil
	})
	if err != nil {
		return AttendanceRecord{}, err
	}
	return toAttendance(rec), nil
}

func (s *Service) ListAttendance(ctx context.Context, actor contract.Actor, scope, monthParam string) ([]AttendanceRecord, error) {
	if scope == "" {
		scope = "mine"
	}
	var userID, divisionID *uuid.UUID
	switch scope {
	case "mine":
		userID = &actor.ID
	case "division":
		if actor.Role != contract.RoleHead && actor.Role != contract.RoleHR {
			return nil, platform.ErrForbidden
		}
		if actor.DivisionID == nil {
			return nil, platform.ErrForbidden
		}
		divisionID = actor.DivisionID
	case "all":
		if !managesHR(actor) {
			return nil, platform.ErrForbidden
		}
	default:
		return nil, platform.Validation("Parameter scope harus mine, division, atau all.")
	}

	if monthParam == "" {
		monthParam = s.today().Format("2006-01")
	}
	monthStart, err := parseYearMonth(monthParam)
	if err != nil {
		return nil, err
	}
	monthEnd := monthStart.AddDate(0, 1, 0)

	rows, err := s.q.ListAttendance(ctx, userID, divisionID, monthStart, monthEnd)
	if err != nil {
		return nil, fmt.Errorf("list attendance: %w", err)
	}
	out := make([]AttendanceRecord, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAttendance(r))
	}
	return out, nil
}

func (s *Service) ListPayrolls(ctx context.Context, actor contract.Actor) ([]PayrollPeriod, error) {
	if !managesHR(actor) {
		return nil, platform.ErrForbidden
	}
	rows, err := s.q.ListPayrollPeriods(ctx)
	if err != nil {
		return nil, fmt.Errorf("list payrolls: %w", err)
	}
	out := make([]PayrollPeriod, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPayrollPeriod(r))
	}
	return out, nil
}

type CreatePayrollInput struct {
	PeriodMonth string `json:"period_month"`
}

func (s *Service) CreatePayroll(ctx context.Context, actor contract.Actor, in CreatePayrollInput) (PayrollPeriodDetail, error) {
	if !managesHR(actor) {
		return PayrollPeriodDetail{}, platform.ErrForbidden
	}
	if _, err := parseYearMonth(in.PeriodMonth); err != nil {
		return PayrollPeriodDetail{}, err
	}

	periodID := uuid.New()
	var detail PayrollPeriodDetail
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		err := q.InsertPayrollPeriod(ctx, periodID, in.PeriodMonth, actor.ID)
		if platform.IsUniqueViolation(err, "payroll_periods_period_month_key") {
			return errDuplicatePeriod
		}
		if err != nil {
			return fmt.Errorf("insert payroll period: %w", err)
		}
		if err := q.GeneratePayrollItems(ctx, periodID); err != nil {
			return err
		}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionPayrollCreated, "payroll_period", periodID.String(), map[string]string{
			"period_month": in.PeriodMonth,
		}); err != nil {
			return err
		}
		detail, err = loadPayrollDetail(ctx, q, periodID)
		return err
	})
	if err != nil {
		return PayrollPeriodDetail{}, err
	}
	return detail, nil
}

func (s *Service) GetPayroll(ctx context.Context, actor contract.Actor, periodID uuid.UUID) (PayrollPeriodDetail, error) {
	if !managesHR(actor) {
		return PayrollPeriodDetail{}, platform.ErrForbidden
	}
	if periodID == uuid.Nil {
		return PayrollPeriodDetail{}, platform.ErrNotFound
	}
	return loadPayrollDetail(ctx, s.q, periodID)
}

type UpdatePayrollItemInput struct {
	BaseSalary  platform.Optional[int64]  `json:"base_salary"`
	Allowances  platform.Optional[int64]  `json:"allowances"`
	OvertimePay platform.Optional[int64]  `json:"overtime_pay"`
	Deductions  platform.Optional[int64]  `json:"deductions"`
	Note        platform.Optional[string] `json:"note"`
}

func (s *Service) UpdatePayrollItem(ctx context.Context, actor contract.Actor, periodID, itemID uuid.UUID, in UpdatePayrollItemInput) (PayrollItem, error) {
	if !managesHR(actor) {
		return PayrollItem{}, platform.ErrForbidden
	}
	if periodID == uuid.Nil || itemID == uuid.Nil {
		return PayrollItem{}, platform.ErrNotFound
	}
	if err := validatePayrollItemInput(in); err != nil {
		return PayrollItem{}, err
	}

	var updated store.PayrollItemRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		status, err := q.LockPayrollPeriod(ctx, periodID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock payroll period: %w", err)
		}
		if status == "finalized" {
			return platform.ErrInvalidTransition
		}

		cur, err := q.GetPayrollItemForUpdate(ctx, periodID, itemID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock payroll item: %w", err)
		}

		if in.BaseSalary.Set && !in.BaseSalary.Null {
			cur.BaseSalary = in.BaseSalary.Value
		}
		if in.Allowances.Set && !in.Allowances.Null {
			cur.Allowances = in.Allowances.Value
		}
		if in.OvertimePay.Set && !in.OvertimePay.Null {
			cur.OvertimePay = in.OvertimePay.Value
		}
		if in.Deductions.Set && !in.Deductions.Null {
			cur.Deductions = in.Deductions.Value
		}
		applyOptionalText(&cur.Note, in.Note)

		gross := cur.BaseSalary + cur.Allowances + cur.OvertimePay
		if cur.Deductions > gross {
			return platform.Validation("Potongan tidak boleh melebihi total gaji kotor.")
		}
		cur.NetSalary = gross - cur.Deductions

		updated, err = q.UpdatePayrollItem(ctx, cur)
		if err != nil {
			return err
		}
		return s.audit.LogTx(ctx, tx, &actor.ID, ActionPayrollItemUpdate, "payroll_item", itemID.String(), map[string]any{
			"period_id":  periodID,
			"net_salary": cur.NetSalary,
		})
	})
	if err != nil {
		return PayrollItem{}, err
	}
	return toPayrollItem(updated), nil
}

func (s *Service) FinalizePayroll(ctx context.Context, actor contract.Actor, periodID uuid.UUID) (PayrollPeriod, error) {
	if !managesHR(actor) {
		return PayrollPeriod{}, platform.ErrForbidden
	}
	if periodID == uuid.Nil {
		return PayrollPeriod{}, platform.ErrNotFound
	}

	var period store.PayrollPeriodRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		status, err := q.LockPayrollPeriod(ctx, periodID)
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock payroll period: %w", err)
		}
		if status == "finalized" {
			return platform.ErrInvalidTransition
		}
		if err := q.SnapshotPayrollItems(ctx, periodID); err != nil {
			return err
		}
		if err := q.FinalizePayrollPeriod(ctx, periodID, actor.ID); err != nil {
			return err
		}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionPayrollFinalized, "payroll_period", periodID.String(), nil); err != nil {
			return err
		}
		period, err = q.GetPayrollPeriod(ctx, periodID)
		return err
	})
	if err != nil {
		return PayrollPeriod{}, err
	}
	return toPayrollPeriod(period), nil
}

func (s *Service) ListMyPayslips(ctx context.Context, actor contract.Actor) ([]Payslip, error) {
	rows, err := s.q.ListMyPayslips(ctx, actor.ID)
	if err != nil {
		return nil, fmt.Errorf("list my payslips: %w", err)
	}
	out := make([]Payslip, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPayslip(r))
	}
	return out, nil
}

func (s *Service) GetMyPayslip(ctx context.Context, actor contract.Actor, payslipID uuid.UUID) (Payslip, error) {
	if payslipID == uuid.Nil {
		return Payslip{}, platform.ErrNotFound
	}
	row, err := s.q.GetMyPayslip(ctx, actor.ID, payslipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payslip{}, platform.ErrNotFound
	}
	if err != nil {
		return Payslip{}, fmt.Errorf("get my payslip: %w", err)
	}
	return toPayslip(row), nil
}

func loadPayrollDetail(ctx context.Context, q *store.Store, periodID uuid.UUID) (PayrollPeriodDetail, error) {
	p, err := q.GetPayrollPeriod(ctx, periodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PayrollPeriodDetail{}, platform.ErrNotFound
	}
	if err != nil {
		return PayrollPeriodDetail{}, fmt.Errorf("get payroll period: %w", err)
	}
	rows, err := q.ListPayrollItems(ctx, periodID)
	if err != nil {
		return PayrollPeriodDetail{}, err
	}
	items := make([]PayrollItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, toPayrollItem(r))
	}
	return PayrollPeriodDetail{
		PayrollPeriod: toPayrollPeriod(p),
		Items:         items,
	}, nil
}

func validateEmployeeInput(in UpdateEmployeeInput) error {
	if in.EmploymentStatus.Set {
		if in.EmploymentStatus.Null {
			return platform.Validation("Status kepegawaian wajib diisi.")
		}
		switch in.EmploymentStatus.Value {
		case "active", "probation", "resigned", "terminated":
		default:
			return platform.Validation("Status kepegawaian tidak valid.")
		}
	}
	if err := validateAmount(in.BaseSalary, "Gaji pokok"); err != nil {
		return err
	}
	if err := validateAmount(in.Allowances, "Tunjangan"); err != nil {
		return err
	}
	if in.AnnualLeaveDays.Set && (in.AnnualLeaveDays.Null || in.AnnualLeaveDays.Value < 0 || in.AnnualLeaveDays.Value > maxAnnualLeaveDays) {
		return platform.Validation(fmt.Sprintf("Jatah cuti harus 0 sampai %d hari.", maxAnnualLeaveDays))
	}
	for _, opt := range []platform.Optional[string]{in.EmployeeCode, in.JobTitle, in.Phone, in.Address, in.BankName, in.BankAccount, in.MutationReason} {
		if opt.Set && !opt.Null && utf8.RuneCountInString(strings.TrimSpace(opt.Value)) > maxTextLength {
			return platform.Validation(fmt.Sprintf("Panjang teks maksimal %d karakter.", maxTextLength))
		}
	}
	return nil
}

func validateAmount(amount platform.Optional[int64], label string) error {
	if !amount.Set || amount.Null {
		return nil
	}
	if amount.Value < 0 {
		return platform.Validation(label + " tidak boleh negatif.")
	}
	if amount.Value > maxAmount {
		return platform.Validation(label + " maksimal Rp1.000.000.000.000.")
	}
	return nil
}

func validatePayrollItemInput(in UpdatePayrollItemInput) error {
	for _, opt := range []struct {
		v     platform.Optional[int64]
		label string
	}{
		{in.BaseSalary, "Gaji pokok"},
		{in.Allowances, "Tunjangan"},
		{in.OvertimePay, "Lembur"},
		{in.Deductions, "Potongan"},
	} {
		if err := validateAmount(opt.v, opt.label); err != nil {
			return err
		}
	}
	if in.Note.Set && !in.Note.Null && utf8.RuneCountInString(strings.TrimSpace(in.Note.Value)) > maxTextLength {
		return platform.Validation(fmt.Sprintf("Catatan maksimal %d karakter.", maxTextLength))
	}
	return nil
}

func validateDivisionPlacement(ctx context.Context, q *store.Store, role string, divisionID *uuid.UUID) error {
	if role == contract.RoleAdmin {
		if divisionID != nil {
			return platform.Validation("Admin tidak boleh punya divisi.")
		}
		return nil
	}
	if divisionID == nil {
		return platform.Validation("HR, kepala divisi, dan staff wajib punya divisi.")
	}
	exists, err := q.DivisionExists(ctx, *divisionID)
	if err != nil {
		return err
	}
	if !exists {
		return platform.Validation("Divisi tidak ditemukan.")
	}
	return nil
}

func applyOptionalText(dst **string, opt platform.Optional[string]) {
	if !opt.Set {
		return
	}
	if opt.Null {
		*dst = nil
		return
	}
	trimmed := strings.TrimSpace(opt.Value)
	if trimmed == "" {
		*dst = nil
		return
	}
	*dst = &trimmed
}

func cleanOptionalNote(raw string) (*string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxTextLength {
		return nil, platform.Validation(fmt.Sprintf("Catatan maksimal %d karakter.", maxTextLength))
	}
	return &trimmed, nil
}

func parseDate(raw, field string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, platform.Validation(fmt.Sprintf("Format %s harus YYYY-MM-DD.", field))
	}
	return t.UTC(), nil
}

func parseYearMonth(raw string) (time.Time, error) {
	if len(raw) != 7 {
		return time.Time{}, platform.Validation("Format bulan harus YYYY-MM.")
	}
	t, err := time.Parse("2006-01", raw)
	if err != nil {
		return time.Time{}, platform.Validation("Format bulan harus YYYY-MM.")
	}
	return t.UTC(), nil
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func sameStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
