package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Store struct {
	db DBTX
}

func New(db DBTX) *Store {
	return &Store{db: db}
}

func (s *Store) WithTx(tx pgx.Tx) *Store {
	return &Store{db: tx}
}

type EmployeeRow struct {
	UserID           uuid.UUID
	Name             string
	Email            string
	Role             string
	DivisionID       *uuid.UUID
	DivisionName     *string
	EmployeeCode     *string
	JobTitle         *string
	EmploymentStatus string
	JoinedAt         *time.Time
	Phone            *string
	Address          *string
	BankName         *string
	BankAccount      *string
	BaseSalary       int64
	Allowances       int64
	AnnualLeaveDays  int
	UpdatedAt        time.Time
}

const selectEmployeeBase = `
select
	u.id,
	u.name,
	u.email,
	u.role,
	u.division_id,
	d.name as division_name,
	ep.employee_code,
	ep.job_title,
	coalesce(ep.employment_status, 'active') as employment_status,
	ep.joined_at,
	ep.phone,
	ep.address,
	ep.bank_name,
	ep.bank_account,
	coalesce(ep.base_salary, 0) as base_salary,
	coalesce(ep.allowances, 0) as allowances,
	coalesce(ep.annual_leave_days, 12) as annual_leave_days,
	coalesce(ep.updated_at, u.created_at) as updated_at
from users u
left join divisions d on d.id = u.division_id
left join employee_profiles ep on ep.user_id = u.id
`

func scanEmployee(row pgx.Row) (EmployeeRow, error) {
	var e EmployeeRow
	err := row.Scan(
		&e.UserID,
		&e.Name,
		&e.Email,
		&e.Role,
		&e.DivisionID,
		&e.DivisionName,
		&e.EmployeeCode,
		&e.JobTitle,
		&e.EmploymentStatus,
		&e.JoinedAt,
		&e.Phone,
		&e.Address,
		&e.BankName,
		&e.BankAccount,
		&e.BaseSalary,
		&e.Allowances,
		&e.AnnualLeaveDays,
		&e.UpdatedAt,
	)
	return e, err
}

func (s *Store) ListEmployees(ctx context.Context, divisionID *uuid.UUID) ([]EmployeeRow, error) {
	query := selectEmployeeBase + `
where ($1::uuid is null or u.division_id = $1)
order by u.name asc, u.id asc
`
	rows, err := s.db.Query(ctx, query, divisionID)
	if err != nil {
		return nil, fmt.Errorf("query employees: %w", err)
	}
	defer rows.Close()

	var items []EmployeeRow
	for rows.Next() {
		item, err := scanEmployee(rows)
		if err != nil {
			return nil, fmt.Errorf("scan employee: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate employees: %w", err)
	}
	return items, nil
}

func (s *Store) GetEmployee(ctx context.Context, userID uuid.UUID) (EmployeeRow, error) {
	return scanEmployee(s.db.QueryRow(ctx, selectEmployeeBase+`where u.id = $1`, userID))
}

func (s *Store) GetEmployeeForUpdate(ctx context.Context, userID uuid.UUID) (EmployeeRow, error) {
	// The profile is read in a second statement: after waiting for the lock, the first one still sees joined rows from its old snapshot.
	var locked uuid.UUID
	if err := s.db.QueryRow(ctx, `select id from users where id = $1 for no key update`, userID).Scan(&locked); err != nil {
		return EmployeeRow{}, err
	}
	return s.GetEmployee(ctx, locked)
}

func (s *Store) DivisionExists(ctx context.Context, divisionID uuid.UUID) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx, `select exists(select 1 from divisions where id = $1)`, divisionID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check division exists: %w", err)
	}
	return exists, nil
}

type UpsertProfileParams struct {
	UserID           uuid.UUID
	EmployeeCode     *string
	JobTitle         *string
	EmploymentStatus string
	JoinedAt         *time.Time
	Phone            *string
	Address          *string
	BankName         *string
	BankAccount      *string
	BaseSalary       int64
	Allowances       int64
	AnnualLeaveDays  int
}

func (s *Store) UpsertEmployeeProfile(ctx context.Context, p UpsertProfileParams) error {
	_, err := s.db.Exec(ctx, `
insert into employee_profiles (
	user_id, employee_code, job_title, employment_status, joined_at,
	phone, address, bank_name, bank_account, base_salary, allowances, annual_leave_days, updated_at
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now())
on conflict (user_id) do update set
	employee_code = excluded.employee_code,
	job_title = excluded.job_title,
	employment_status = excluded.employment_status,
	joined_at = excluded.joined_at,
	phone = excluded.phone,
	address = excluded.address,
	bank_name = excluded.bank_name,
	bank_account = excluded.bank_account,
	base_salary = excluded.base_salary,
	allowances = excluded.allowances,
	annual_leave_days = excluded.annual_leave_days,
	updated_at = now()
`, p.UserID, p.EmployeeCode, p.JobTitle, p.EmploymentStatus, p.JoinedAt,
		p.Phone, p.Address, p.BankName, p.BankAccount, p.BaseSalary, p.Allowances, p.AnnualLeaveDays)
	return err
}

func (s *Store) UpdateUserDivision(ctx context.Context, userID uuid.UUID, divisionID *uuid.UUID) error {
	_, err := s.db.Exec(ctx, `update users set division_id = $2 where id = $1`, userID, divisionID)
	return err
}

type MutationRow struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	FromDivisionID *uuid.UUID
	ToDivisionID   *uuid.UUID
	FromJobTitle   *string
	ToJobTitle     *string
	EffectiveDate  time.Time
	Reason         *string
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
}

func (s *Store) InsertMutation(ctx context.Context, m MutationRow) error {
	_, err := s.db.Exec(ctx, `
insert into employee_mutations (
	id, user_id, from_division_id, to_division_id,
	from_job_title, to_job_title, effective_date, reason, created_by
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
`, m.ID, m.UserID, m.FromDivisionID, m.ToDivisionID,
		m.FromJobTitle, m.ToJobTitle, m.EffectiveDate, m.Reason, m.CreatedBy)
	if err != nil {
		return fmt.Errorf("insert employee mutation: %w", err)
	}
	return nil
}

func (s *Store) ListMutations(ctx context.Context, userID uuid.UUID) ([]MutationRow, error) {
	rows, err := s.db.Query(ctx, `
select id, user_id, from_division_id, to_division_id,
       from_job_title, to_job_title, effective_date, reason, created_by, created_at
from employee_mutations
where user_id = $1
order by effective_date desc, created_at desc
`, userID)
	if err != nil {
		return nil, fmt.Errorf("query employee mutations: %w", err)
	}
	defer rows.Close()

	var items []MutationRow
	for rows.Next() {
		var m MutationRow
		if err := rows.Scan(
			&m.ID, &m.UserID, &m.FromDivisionID, &m.ToDivisionID,
			&m.FromJobTitle, &m.ToJobTitle, &m.EffectiveDate, &m.Reason, &m.CreatedBy, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan employee mutation: %w", err)
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate employee mutations: %w", err)
	}
	return items, nil
}

type AttendanceRow struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	UserName   string
	WorkDate   time.Time
	ClockInAt  *time.Time
	ClockOutAt *time.Time
	Status     string
	Note       *string
}

func scanAttendance(row pgx.Row) (AttendanceRow, error) {
	var a AttendanceRow
	err := row.Scan(
		&a.ID, &a.UserID, &a.UserName, &a.WorkDate,
		&a.ClockInAt, &a.ClockOutAt, &a.Status, &a.Note,
	)
	return a, err
}

func (s *Store) GetAttendanceByDate(ctx context.Context, userID uuid.UUID, workDate time.Time, forUpdate bool) (AttendanceRow, error) {
	query := `
select al.id, al.user_id, u.name, al.work_date, al.clock_in_at, al.clock_out_at, al.status, al.note
from attendance_logs al
join users u on u.id = al.user_id
where al.user_id = $1 and al.work_date = $2
`
	if forUpdate {
		query += "for update of al"
	}
	return scanAttendance(s.db.QueryRow(ctx, query, userID, workDate))
}

func (s *Store) InsertAttendanceClockIn(ctx context.Context, id, userID uuid.UUID, workDate, clockInAt time.Time, status string, note *string) (AttendanceRow, error) {
	query := `
with inserted as (
	insert into attendance_logs (id, user_id, work_date, clock_in_at, status, note)
	values ($1, $2, $3, $4, $5, $6)
	returning id, user_id, work_date, clock_in_at, clock_out_at, status, note
)
select i.id, i.user_id, u.name, i.work_date, i.clock_in_at, i.clock_out_at, i.status, i.note
from inserted i
join users u on u.id = i.user_id
`
	return scanAttendance(s.db.QueryRow(ctx, query, id, userID, workDate, clockInAt, status, note))
}

func (s *Store) UpdateAttendanceClockOut(ctx context.Context, id uuid.UUID, clockOutAt time.Time, note *string) (AttendanceRow, error) {
	query := `
with updated as (
	update attendance_logs
	set clock_out_at = $2,
	    note = coalesce($3, note)
	where id = $1
	returning id, user_id, work_date, clock_in_at, clock_out_at, status, note
)
select up.id, up.user_id, u.name, up.work_date, up.clock_in_at, up.clock_out_at, up.status, up.note
from updated up
join users u on u.id = up.user_id
`
	return scanAttendance(s.db.QueryRow(ctx, query, id, clockOutAt, note))
}

func (s *Store) ListAttendance(ctx context.Context, userID, divisionID *uuid.UUID, monthStart, monthEnd time.Time) ([]AttendanceRow, error) {
	rows, err := s.db.Query(ctx, `
select al.id, al.user_id, u.name, al.work_date, al.clock_in_at, al.clock_out_at, al.status, al.note
from attendance_logs al
join users u on u.id = al.user_id
where al.work_date >= $1 and al.work_date < $2
  and ($3::uuid is null or al.user_id = $3)
  and ($4::uuid is null or u.division_id = $4)
order by al.work_date desc, u.name asc
`, monthStart, monthEnd, userID, divisionID)
	if err != nil {
		return nil, fmt.Errorf("query attendance: %w", err)
	}
	defer rows.Close()

	var items []AttendanceRow
	for rows.Next() {
		item, err := scanAttendance(rows)
		if err != nil {
			return nil, fmt.Errorf("scan attendance: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate attendance: %w", err)
	}
	return items, nil
}

type PayrollPeriodRow struct {
	ID          uuid.UUID
	PeriodMonth string
	Status      string
	TotalGross  int64
	TotalNet    int64
	ItemCount   int
	FinalizedBy *uuid.UUID
	FinalizedAt *time.Time
	CreatedAt   time.Time
}

const selectPayrollPeriodBase = `
select
	pp.id,
	pp.period_month,
	pp.status,
	coalesce(sum(pi.base_salary + pi.allowances + pi.overtime_pay), 0)::bigint as total_gross,
	coalesce(sum(pi.net_salary), 0)::bigint as total_net,
	count(pi.id)::int as item_count,
	pp.finalized_by,
	pp.finalized_at,
	pp.created_at
from payroll_periods pp
left join payroll_items pi on pi.period_id = pp.id
`

func scanPayrollPeriod(row pgx.Row) (PayrollPeriodRow, error) {
	var p PayrollPeriodRow
	err := row.Scan(
		&p.ID, &p.PeriodMonth, &p.Status,
		&p.TotalGross, &p.TotalNet, &p.ItemCount,
		&p.FinalizedBy, &p.FinalizedAt, &p.CreatedAt,
	)
	return p, err
}

func (s *Store) ListPayrollPeriods(ctx context.Context) ([]PayrollPeriodRow, error) {
	rows, err := s.db.Query(ctx, selectPayrollPeriodBase+`
group by pp.id
order by pp.period_month desc, pp.created_at desc
`)
	if err != nil {
		return nil, fmt.Errorf("query payroll periods: %w", err)
	}
	defer rows.Close()

	var items []PayrollPeriodRow
	for rows.Next() {
		item, err := scanPayrollPeriod(rows)
		if err != nil {
			return nil, fmt.Errorf("scan payroll period: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payroll periods: %w", err)
	}
	return items, nil
}

func (s *Store) GetPayrollPeriod(ctx context.Context, periodID uuid.UUID) (PayrollPeriodRow, error) {
	return scanPayrollPeriod(s.db.QueryRow(ctx, selectPayrollPeriodBase+`
where pp.id = $1
group by pp.id
`, periodID))
}

func (s *Store) LockPayrollPeriod(ctx context.Context, periodID uuid.UUID) (string, error) {
	var status string
	err := s.db.QueryRow(ctx, `select status from payroll_periods where id = $1 for update`, periodID).Scan(&status)
	return status, err
}

func (s *Store) InsertPayrollPeriod(ctx context.Context, id uuid.UUID, periodMonth string, createdBy uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
insert into payroll_periods (id, period_month, status, created_by)
values ($1, $2, 'draft', $3)
`, id, periodMonth, createdBy)
	return err
}

func (s *Store) GeneratePayrollItems(ctx context.Context, periodID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
insert into payroll_items (
	id, period_id, user_id, base_salary, allowances, overtime_pay, deductions, net_salary
)
select
	gen_random_uuid(),
	$1,
	u.id,
	coalesce(ep.base_salary, 0),
	coalesce(ep.allowances, 0),
	0,
	0,
	coalesce(ep.base_salary, 0) + coalesce(ep.allowances, 0)
from users u
left join employee_profiles ep on ep.user_id = u.id
where u.is_active = true
  and coalesce(ep.employment_status, 'active') in ('active', 'probation')
`, periodID)
	if err != nil {
		return fmt.Errorf("generate payroll items: %w", err)
	}
	return nil
}

func (s *Store) SnapshotPayrollItems(ctx context.Context, periodID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
update payroll_items pi
set employee_name = u.name,
    employee_code = ep.employee_code,
    job_title = ep.job_title,
    division_name = d.name,
    bank_name = ep.bank_name,
    bank_account = ep.bank_account
from users u
left join divisions d on d.id = u.division_id
left join employee_profiles ep on ep.user_id = u.id
where pi.period_id = $1 and u.id = pi.user_id
`, periodID)
	if err != nil {
		return fmt.Errorf("snapshot payroll items: %w", err)
	}
	return nil
}

func (s *Store) FinalizePayrollPeriod(ctx context.Context, periodID, actorID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `
update payroll_periods
set status = 'finalized',
    finalized_by = $2,
    finalized_at = now()
where id = $1
`, periodID, actorID)
	if err != nil {
		return fmt.Errorf("finalize payroll period: %w", err)
	}
	return nil
}

type PayrollItemRow struct {
	ID           uuid.UUID
	PeriodID     uuid.UUID
	UserID       uuid.UUID
	UserName     string
	DivisionName *string
	EmployeeCode *string
	JobTitle     *string
	BaseSalary   int64
	Allowances   int64
	OvertimePay  int64
	Deductions   int64
	NetSalary    int64
	Note         *string
	UpdatedAt    time.Time
}

// employee_name is always set when finalization copies the identity, so null means the copies do not exist.
const selectPayrollItemBase = `
select
	pi.id, pi.period_id, pi.user_id,
	case when pi.employee_name is null then u.name else pi.employee_name end as employee_name,
	case when pi.employee_name is null then d.name else pi.division_name end,
	case when pi.employee_name is null then ep.employee_code else pi.employee_code end,
	case when pi.employee_name is null then ep.job_title else pi.job_title end,
	pi.base_salary, pi.allowances, pi.overtime_pay, pi.deductions, pi.net_salary, pi.note, pi.updated_at
from payroll_items pi
join users u on u.id = pi.user_id
left join divisions d on d.id = u.division_id
left join employee_profiles ep on ep.user_id = pi.user_id
`

func scanPayrollItem(row pgx.Row) (PayrollItemRow, error) {
	var item PayrollItemRow
	err := row.Scan(
		&item.ID, &item.PeriodID, &item.UserID, &item.UserName,
		&item.DivisionName, &item.EmployeeCode, &item.JobTitle,
		&item.BaseSalary, &item.Allowances, &item.OvertimePay, &item.Deductions, &item.NetSalary,
		&item.Note, &item.UpdatedAt,
	)
	return item, err
}

func (s *Store) ListPayrollItems(ctx context.Context, periodID uuid.UUID) ([]PayrollItemRow, error) {
	rows, err := s.db.Query(ctx, selectPayrollItemBase+`
where pi.period_id = $1
order by employee_name asc, pi.id asc
`, periodID)
	if err != nil {
		return nil, fmt.Errorf("query payroll items: %w", err)
	}
	defer rows.Close()

	var items []PayrollItemRow
	for rows.Next() {
		item, err := scanPayrollItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan payroll item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payroll items: %w", err)
	}
	return items, nil
}

func (s *Store) GetPayrollItemForUpdate(ctx context.Context, periodID, itemID uuid.UUID) (PayrollItemRow, error) {
	return scanPayrollItem(s.db.QueryRow(ctx, selectPayrollItemBase+`
where pi.period_id = $1 and pi.id = $2
for update of pi
`, periodID, itemID))
}

func (s *Store) UpdatePayrollItem(ctx context.Context, item PayrollItemRow) (PayrollItemRow, error) {
	_, err := s.db.Exec(ctx, `
update payroll_items
set base_salary = $2,
    allowances = $3,
    overtime_pay = $4,
    deductions = $5,
    net_salary = $6,
    note = $7,
    updated_at = now()
where id = $1
`, item.ID, item.BaseSalary, item.Allowances, item.OvertimePay, item.Deductions, item.NetSalary, item.Note)
	if err != nil {
		return PayrollItemRow{}, fmt.Errorf("update payroll item: %w", err)
	}
	return scanPayrollItem(s.db.QueryRow(ctx, selectPayrollItemBase+`where pi.id = $1`, item.ID))
}

type PayslipRow struct {
	ID           uuid.UUID
	PeriodID     uuid.UUID
	PeriodMonth  string
	UserID       uuid.UUID
	EmployeeName string
	EmployeeCode *string
	JobTitle     *string
	DivisionName *string
	BankName     *string
	BankAccount  *string
	BaseSalary   int64
	Allowances   int64
	OvertimePay  int64
	Deductions   int64
	NetSalary    int64
	Note         *string
	FinalizedAt  time.Time
}

const selectPayslipBase = `
select
	pi.id, pi.period_id, pp.period_month, pi.user_id,
	case when pi.employee_name is null then u.name else pi.employee_name end,
	case when pi.employee_name is null then ep.employee_code else pi.employee_code end,
	case when pi.employee_name is null then ep.job_title else pi.job_title end,
	case when pi.employee_name is null then d.name else pi.division_name end,
	case when pi.employee_name is null then ep.bank_name else pi.bank_name end,
	case when pi.employee_name is null then ep.bank_account else pi.bank_account end,
	pi.base_salary, pi.allowances, pi.overtime_pay, pi.deductions, pi.net_salary, pi.note,
	pp.finalized_at
from payroll_items pi
join payroll_periods pp on pp.id = pi.period_id
join users u on u.id = pi.user_id
left join divisions d on d.id = u.division_id
left join employee_profiles ep on ep.user_id = pi.user_id
`

func scanPayslip(row pgx.Row) (PayslipRow, error) {
	var p PayslipRow
	err := row.Scan(
		&p.ID, &p.PeriodID, &p.PeriodMonth, &p.UserID,
		&p.EmployeeName, &p.EmployeeCode, &p.JobTitle, &p.DivisionName, &p.BankName, &p.BankAccount,
		&p.BaseSalary, &p.Allowances, &p.OvertimePay, &p.Deductions, &p.NetSalary, &p.Note,
		&p.FinalizedAt,
	)
	return p, err
}

func (s *Store) ListMyPayslips(ctx context.Context, userID uuid.UUID) ([]PayslipRow, error) {
	rows, err := s.db.Query(ctx, selectPayslipBase+`
where pi.user_id = $1 and pp.status = 'finalized'
order by pp.period_month desc, pi.id desc
`, userID)
	if err != nil {
		return nil, fmt.Errorf("query my payslips: %w", err)
	}
	defer rows.Close()

	var items []PayslipRow
	for rows.Next() {
		item, err := scanPayslip(rows)
		if err != nil {
			return nil, fmt.Errorf("scan payslip: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payslips: %w", err)
	}
	return items, nil
}

func (s *Store) GetMyPayslip(ctx context.Context, userID, payslipID uuid.UUID) (PayslipRow, error) {
	return scanPayslip(s.db.QueryRow(ctx, selectPayslipBase+`
where pi.id = $1 and pi.user_id = $2 and pp.status = 'finalized'
`, payslipID, userID))
}
