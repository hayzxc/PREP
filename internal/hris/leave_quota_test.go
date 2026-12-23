package hris_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func (e *env) setQuota(t *testing.T, userID uuid.UUID, days int) {
	t.Helper()
	e.exec(t, `insert into employee_profiles (user_id, annual_leave_days) values ($1, $2)
		on conflict (user_id) do update set annual_leave_days = excluded.annual_leave_days`, userID, days)
}

func (e *env) requireBalance(t *testing.T, actor contract.Actor, total, used, remaining int) {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/hris/leaves/balance", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	want := hris.LeaveBalance{Year: 2027, TotalDays: total, UsedDays: used, RemainingDays: remaining}
	if got := apitest.Decode[hris.LeaveBalance](t, rec); got != want {
		t.Fatalf("balance = %+v, want %+v", got, want)
	}
}

func (e *env) requireQuotaExceeded(t *testing.T, actor contract.Actor, body map[string]any, remaining string) {
	t.Helper()
	rec := e.do(t, actor, http.MethodPost, "/hris/leaves", body)
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	if !strings.Contains(rec.Body.String(), "sisa "+remaining+" hari") {
		t.Fatalf("body = %s, want remaining %s", rec.Body.String(), remaining)
	}
}

func TestHRIS14_LeaveFollowsEmployeeQuota(t *testing.T) {
	e := setupLeave(t)
	approver := &e.headOps.ID

	e.setQuota(t, e.staffOps.ID, 15)
	e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-04-01", "2027-04-14", approver))
	e.requireQuotaExceeded(t, e.staffOps, leaveBody("annual", "2027-05-01", "2027-05-02", approver), "1")
	e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-05-01", "2027-05-01", approver))
	e.requireBalance(t, e.staffOps, 15, 15, 0)

	e.setQuota(t, e.headOps.ID, 5)
	e.requireQuotaExceeded(t, e.headOps, leaveBody("annual", "2027-04-01", "2027-04-06", nil), "5")
	e.submitLeave(t, e.headOps, leaveBody("annual", "2027-04-01", "2027-04-05", nil))

	e.setQuota(t, e.hr.ID, 0)
	e.requireQuotaExceeded(t, e.hr, leaveBody("annual", "2027-04-01", "2027-04-01", approver), "0")
	e.submitLeave(t, e.hr, leaveBody("sick", "2027-04-01", "2027-04-03", approver))
	e.requireBalance(t, e.hr, 0, 0, 0)

	e.requireBalance(t, e.staffFin, 12, 0, 12)
}

func TestHRIS14_LoweredQuotaKeepsExistingLeave(t *testing.T) {
	e := setupLeave(t)
	approver := &e.headOps.ID
	leave := e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-04-01", "2027-04-10", approver))
	e.setQuota(t, e.staffOps.ID, 4)
	e.requireBalance(t, e.staffOps, 4, 10, 0)
	e.requireQuotaExceeded(t, e.staffOps, leaveBody("annual", "2027-05-01", "2027-05-01", approver), "0")
	apitest.RequireStatus(t, e.decide(t, e.headOps, leave, "approved", ""), http.StatusOK)
}

func TestHRIS14_QuotaAppliesToEachYearOfCrossingLeave(t *testing.T) {
	e := setupLeave(t)
	e.setQuota(t, e.staffOps.ID, 15)
	approver := &e.headOps.ID
	e.requireQuotaExceeded(t, e.staffOps, leaveBody("annual", "2027-12-17", "2028-01-16", approver), "15")
	e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-12-17", "2028-01-15", approver))
	e.requireQuotaExceeded(t, e.staffOps, leaveBody("annual", "2028-02-01", "2028-02-01", approver), "0")
	e.requireBalance(t, e.staffOps, 15, 15, 0)
}

func TestHRIS14_DatabaseRejectsQuotaOutOfRange(t *testing.T) {
	e := setupLeave(t)
	for _, days := range []int{-1, 366} {
		if _, err := e.pool.Exec(t.Context(), "insert into employee_profiles (user_id, annual_leave_days) values ($1, $2)", e.staffOps.ID, days); err == nil {
			t.Fatalf("%d days accepted", days)
		}
	}
}

func TestHRIS14_LeaveWaitsForConcurrentQuotaChange(t *testing.T) {
	e := setupLeave(t)
	e.setQuota(t, e.staffOps.ID, 12)
	req := apitest.NewRequest(t, http.MethodPost, "/hris/leaves", leaveBody("annual", "2027-04-01", "2027-04-05", &e.headOps.ID), testdb.SessionCookie(t, e.pool, e.staffOps.ID))
	tx, pid := e.begin(t)
	if _, err := tx.Exec(t.Context(), "select id from users where id = $1 for no key update", e.staffOps.ID); err != nil {
		t.Fatalf("lock user: %v", err)
	}
	if _, err := tx.Exec(t.Context(), "update employee_profiles set annual_leave_days = 4 where user_id = $1", e.staffOps.ID); err != nil {
		t.Fatalf("lower quota: %v", err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		e.router.ServeHTTP(rec, req)
		done <- rec
	}()
	deadline := time.Now().Add(10 * time.Second)
	for testdb.Count(t, e.pool, blockedSessions, pid) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("submission did not wait for the quota change")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	apitest.RequireError(t, <-done, http.StatusBadRequest, "validation_error")
	if n := testdb.Count(t, e.pool, "select count(*) from leave_requests"); n != 0 {
		t.Fatalf("leave requests = %d, want 0", n)
	}
}

func TestHRIS13_AdminAndHRSetAnnualLeaveQuota(t *testing.T) {
	e := setupLeave(t)
	path := "/hris/employees/" + e.staffOps.ID.String()
	for i, actor := range []contract.Actor{e.admin, e.hr} {
		days := 14 + i
		rec := e.do(t, actor, http.MethodPatch, path, map[string]any{"annual_leave_days": days})
		apitest.RequireStatus(t, rec, http.StatusOK)
		if got := apitest.Decode[hris.Employee](t, rec).AnnualLeaveDays; got == nil || *got != days {
			t.Fatalf("%s: quota = %v, want %d", actor.Role, got, days)
		}
		e.requireBalance(t, e.staffOps, days, 0, days)
	}
	for _, actor := range []contract.Actor{e.headOps, e.staffOps} {
		apitest.RequireError(t, e.do(t, actor, http.MethodPatch, path, map[string]any{"annual_leave_days": 30}), http.StatusForbidden, "forbidden")
	}
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"phone": "0812"})
	e.requireBalance(t, e.staffOps, 15, 0, 15)

	e.patchEmployee(t, e.staffFin.ID, map[string]any{"phone": "0813"})
	e.requireBalance(t, e.staffFin, 12, 0, 12)
	e.patchEmployee(t, e.staffFin.ID, map[string]any{"annual_leave_days": 0})
	e.requireBalance(t, e.staffFin, 0, 0, 0)
	e.patchEmployee(t, e.hr.ID, map[string]any{"annual_leave_days": 20})
	e.requireBalance(t, e.hr, 20, 0, 20)
}

func TestHRIS13_QuotaVisibleToHRAdminAndOwnerOnly(t *testing.T) {
	e := setup(t)
	quotaOf := func(actor contract.Actor) *int {
		t.Helper()
		rec := e.do(t, actor, http.MethodGet, "/hris/employees", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		for _, employee := range apitest.Decode[struct {
			Items []hris.Employee `json:"items"`
		}](t, rec).Items {
			if employee.UserID == e.staffOps.ID {
				return employee.AnnualLeaveDays
			}
		}
		t.Fatalf("%s: employee not listed", actor.Role)
		return nil
	}
	for _, actor := range []contract.Actor{e.admin, e.hr} {
		if got := quotaOf(actor); got == nil || *got != 12 {
			t.Fatalf("%s: quota = %v, want 12", actor.Role, got)
		}
	}
	if got := quotaOf(e.headOps); got != nil {
		t.Fatalf("head sees quota %d", *got)
	}
	rec := e.do(t, e.staffOps, http.MethodGet, "/hris/employees/me", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[hris.Employee](t, rec).AnnualLeaveDays; got == nil || *got != 12 {
		t.Fatalf("own quota = %v, want 12", got)
	}
}

func TestHRIS13_InvalidQuotaStoresNothing(t *testing.T) {
	e := setupLeave(t)
	for _, value := range []any{nil, -1, 366, 12.5, "12"} {
		rec := e.do(t, e.hr, http.MethodPatch, "/hris/employees/"+e.staffOps.ID.String(), map[string]any{"annual_leave_days": value, "phone": "0812"})
		apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from employee_profiles"); n != 0 {
		t.Fatalf("profiles = %d, want 0", n)
	}
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"annual_leave_days": 365})
	e.requireBalance(t, e.staffOps, 365, 0, 365)
}

func TestHRIS13_QuotaChangeAuditedWithoutValue(t *testing.T) {
	e := setup(t)
	for range 2 {
		e.patchEmployee(t, e.staffOps.ID, map[string]any{"annual_leave_days": 17})
	}
	const audits = "select count(*) from audit_logs where action = $1 and target_id = $2"
	id := e.staffOps.ID.String()
	if n := testdb.Count(t, e.pool, audits, hris.ActionEmployeeUpdated, id); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
	const matching = audits + ` and detail = '{"changed_fields": ["annual_leave_days"], "division_changed": false, "job_title_changed": false}'`
	if n := testdb.Count(t, e.pool, matching, hris.ActionEmployeeUpdated, id); n != 1 {
		t.Fatal("audit detail does not list only the field name")
	}
}
