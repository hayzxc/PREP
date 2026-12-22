package hris_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const blockedSessions = `
with recursive waiting(pid) as (
	select $1::int
	union
	select a.pid from pg_stat_activity a join waiting w on w.pid = any(pg_blocking_pids(a.pid))
)
select count(*) - 1 from waiting`

func (e *env) begin(t *testing.T) (pgx.Tx, int64) {
	t.Helper()
	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.WithoutCancel(t.Context())); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	})
	return tx, int64(tx.Conn().PgConn().PID())
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) patchEmployee(t *testing.T, userID uuid.UUID, body map[string]any) {
	t.Helper()
	apitest.RequireStatus(t, e.do(t, e.hr, http.MethodPatch, "/hris/employees/"+userID.String(), body), http.StatusOK)
}

func TestUpdateEmployee_WaitingRequestKeepsConcurrentSalary(t *testing.T) {
	e := setup(t)
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"base_salary": 5000000})
	req := apitest.NewRequest(t, http.MethodPatch, "/hris/employees/"+e.staffOps.ID.String(), map[string]any{"phone": "0812"}, testdb.SessionCookie(t, e.pool, e.hr.ID))

	tx, pid := e.begin(t)
	if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update", e.staffOps.ID); err != nil {
		t.Fatalf("lock user: %v", err)
	}
	if _, err := tx.Exec(t.Context(), "update employee_profiles set base_salary = 9000000 where user_id = $1", e.staffOps.ID); err != nil {
		t.Fatalf("change salary: %v", err)
	}
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.router.ServeHTTP(rec, req)
	}()
	for testdb.Count(t, e.pool, blockedSessions, pid) == 0 {
		select {
		case <-done:
			t.Fatalf("update did not wait for the employee lock: %d", rec.Code)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	<-done
	apitest.RequireStatus(t, rec, http.StatusOK)
	got := apitest.Decode[hris.Employee](t, rec)
	if got.BaseSalary == nil || *got.BaseSalary != 9000000 || got.Phone == nil || *got.Phone != "0812" {
		t.Fatalf("body = %s, want base_salary 9000000 and phone 0812", rec.Body.String())
	}
}

func TestUpdateEmployee_AuditListsChangedFieldNames(t *testing.T) {
	e := setup(t)
	const audits = "select count(*) from audit_logs where action = $1 and target_id = $2"
	id := e.staffOps.ID

	e.patchEmployee(t, id, map[string]any{"phone": "0812-RAHASIA", "base_salary": 7654321, "joined_at": "2025-01-15", "job_title": "Analis"})
	var detail string
	if err := e.pool.QueryRow(t.Context(), "select detail::text from audit_logs where action = $1 and target_id = $2", hris.ActionEmployeeUpdated, id.String()).Scan(&detail); err != nil {
		t.Fatalf("load audit: %v", err)
	}
	for _, value := range []string{"RAHASIA", "7654321", "2025-01-15", "Analis"} {
		if strings.Contains(detail, value) {
			t.Fatalf("audit contains value %q: %s", value, detail)
		}
	}
	const matching = audits + ` and detail->'changed_fields' = '["job_title", "joined_at", "phone", "base_salary"]'
		and detail->'division_changed' = 'false' and detail->'job_title_changed' = 'true'`
	if n := testdb.Count(t, e.pool, matching, hris.ActionEmployeeUpdated, id.String()); n != 1 {
		t.Fatalf("audit detail = %s", detail)
	}

	e.patchEmployee(t, id, map[string]any{"phone": " 0812-RAHASIA ", "base_salary": 7654321, "joined_at": "2025-01-15"})
	e.patchEmployee(t, id, map[string]any{})
	if n := testdb.Count(t, e.pool, audits, hris.ActionEmployeeUpdated, id.String()); n != 1 {
		t.Fatalf("audit rows after no-op updates = %d, want 1", n)
	}
}

func TestSalaryAmounts_LimitedToOneTrillion(t *testing.T) {
	e := setup(t)
	const limit = 1_000_000_000_000
	employee := "/hris/employees/" + e.staffOps.ID.String()
	rec := e.do(t, e.hr, http.MethodPost, "/hris/payrolls", map[string]any{"period_month": "2026-12"})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	period := apitest.Decode[hris.PayrollPeriodDetail](t, rec)
	item := "/hris/payrolls/" + period.ID.String() + "/items/" + period.Items[0].ID.String()

	for _, tc := range []struct{ path, field, label string }{
		{employee, "base_salary", "Gaji pokok"},
		{employee, "allowances", "Tunjangan"},
		{item, "base_salary", "Gaji pokok"},
		{item, "allowances", "Tunjangan"},
		{item, "overtime_pay", "Lembur"},
		{item, "deductions", "Potongan"},
	} {
		rec := e.do(t, e.hr, http.MethodPatch, tc.path, map[string]any{tc.field: limit + 1})
		apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
		if want := tc.label + " maksimal Rp1.000.000.000.000."; !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%s: body = %s, want %q", tc.field, rec.Body.String(), want)
		}
	}
	apitest.RequireStatus(t, e.do(t, e.hr, http.MethodPatch, employee, map[string]any{"base_salary": limit, "allowances": limit}), http.StatusOK)
	apitest.RequireStatus(t, e.do(t, e.hr, http.MethodPatch, item, map[string]any{"base_salary": limit, "allowances": limit, "overtime_pay": limit, "deductions": limit}), http.StatusOK)
}

func TestClockOut_DatabaseErrorIsNotReportedAsMissingClockIn(t *testing.T) {
	e := setup(t)
	e.exec(t, "alter table attendance_logs rename to attendance_logs_offline")
	rec := e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-out", map[string]any{})
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
}

func TestHRIS05_StoredWorkDateFollowsOfficeTimezone(t *testing.T) {
	e := setup(t)
	e.svc.SetNow(time.Date(2026, time.December, 20, 17, 30, 0, 0, time.UTC))
	apitest.RequireStatus(t, e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-in", map[string]any{}), http.StatusCreated)
	const stored = "select count(*) from attendance_logs where user_id = $1 and work_date = '2026-12-21' and clock_in_at = '2026-12-20T17:30:00Z'"
	if n := testdb.Count(t, e.pool, stored, e.staffOps.ID); n != 1 {
		t.Fatal("work_date does not follow the office timezone")
	}
	e.svc.SetNow(time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC))
	apitest.RequireStatus(t, e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-out", map[string]any{}), http.StatusOK)
}

func TestRecordDivisionChange_UsesOfficeDateAndCurrentJobTitle(t *testing.T) {
	e := setup(t)
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"job_title": "Analis"})
	e.exec(t, "delete from employee_mutations")
	e.svc.SetNow(time.Date(2026, time.December, 20, 17, 30, 0, 0, time.UTC))
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		return e.svc.RecordDivisionChange(t.Context(), tx, contract.DivisionChange{
			UserID: e.staffOps.ID, FromDivisionID: &e.divOps, ToDivisionID: &e.divFin, ActorID: e.admin.ID,
		})
	})
	if err != nil {
		t.Fatalf("RecordDivisionChange: %v", err)
	}
	const recorded = `select count(*) from employee_mutations where user_id = $1 and from_division_id = $2 and to_division_id = $3
		and from_job_title = 'Analis' and to_job_title = 'Analis' and effective_date = '2026-12-21' and created_by = $4`
	if n := testdb.Count(t, e.pool, recorded, e.staffOps.ID, e.divOps, e.divFin, e.admin.ID); n != 1 {
		t.Fatal("mutation was not recorded with the office date and current job title")
	}
}

func TestHRIS01_AdminAndHRChangeEmployeeData(t *testing.T) {
	e := setup(t)
	path := "/hris/employees/" + e.staffOps.ID.String()
	for i, actor := range []contract.Actor{e.admin, e.hr} {
		salary := int64(5_000_000 + i)
		rec := e.do(t, actor, http.MethodPatch, path, map[string]any{"base_salary": salary})
		apitest.RequireStatus(t, rec, http.StatusOK)
		if got := apitest.Decode[hris.Employee](t, rec).BaseSalary; got == nil || *got != salary {
			t.Fatalf("%s: base_salary = %v, want %d", actor.Role, got, salary)
		}
	}
	for _, actor := range []contract.Actor{e.headOps, e.staffOps} {
		apitest.RequireError(t, e.do(t, actor, http.MethodPatch, path, map[string]any{"base_salary": 9_000_000}), http.StatusForbidden, "forbidden")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from employee_profiles where user_id = $1 and base_salary = 5000001", e.staffOps.ID); n != 1 {
		t.Fatal("rejected request changed the salary")
	}
}
