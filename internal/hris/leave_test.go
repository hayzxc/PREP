package hris_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/approval"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type leaveList struct {
	Items []hris.LeaveRequest `json:"items"`
}

func setupLeave(t *testing.T) *env {
	t.Helper()
	e := setup(t)
	e.svc.SetNow(time.Date(2027, time.March, 1, 3, 0, 0, 0, time.UTC))
	return e
}

func leaveBody(kind, start, end string, approver *uuid.UUID) map[string]any {
	body := map[string]any{"leave_type": kind, "start_date": start, "end_date": end, "reason": "Acara keluarga"}
	if approver != nil {
		body["approver_id"] = *approver
	}
	return body
}

func (e *env) submitLeave(t *testing.T, actor contract.Actor, body map[string]any) hris.LeaveRequest {
	t.Helper()
	rec := e.do(t, actor, http.MethodPost, "/hris/leaves", body)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	leave := apitest.Decode[hris.LeaveRequest](t, rec)
	if leave.Status != "pending" || leave.ApprovalID == nil {
		t.Fatalf("leave = %+v", leave)
	}
	return leave
}

func (e *env) decide(t *testing.T, actor contract.Actor, leave hris.LeaveRequest, status, note string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(t, actor, http.MethodPost, "/approvals/"+leave.ApprovalID.String()+"/decision", map[string]any{"status": status, "note": note})
}

func (e *env) myLeaves(t *testing.T, actor contract.Actor) []hris.LeaveRequest {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/hris/leaves", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.Decode[leaveList](t, rec).Items
}

func TestHRIS03_LeaveGoesThroughApproval(t *testing.T) {
	e := setupLeave(t)
	leave := e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-01-30", "2027-02-01", &e.headOps.ID))
	if leave.DaysCount != 3 || leave.ApproverID == nil || *leave.ApproverID != e.headOps.ID {
		t.Fatalf("leave = %+v", leave)
	}

	rec := e.do(t, e.headOps, http.MethodGet, "/approvals/"+leave.ApprovalID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	detail := apitest.Decode[approval.Detail](t, rec)
	if detail.Title != "Cuti: 30 Jan 2027 - 1 Feb 2027 (3 hari)" || detail.Description == nil || *detail.Description != "Acara keluarga" {
		t.Fatalf("approval = %+v", detail)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from notifications where user_id = $1 and type = $2", e.headOps.ID, approval.EventRequested); n != 1 {
		t.Fatalf("notifications for approver = %d, want 1", n)
	}

	apitest.RequireError(t, e.decide(t, e.headOps2, leave, "approved", ""), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.decide(t, e.hr, leave, "approved", ""), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.decide(t, e.headOps, leave, "approved", "Selamat berlibur"), http.StatusOK)

	mine := e.myLeaves(t, e.staffOps)
	if len(mine) != 1 || mine[0].Status != "approved" || mine[0].ReviewedBy == nil || *mine[0].ReviewedBy != e.headOps.ID ||
		mine[0].ReviewedAt == nil || mine[0].ReviewNote == nil || *mine[0].ReviewNote != "Selamat berlibur" {
		t.Fatalf("leaves = %+v", mine)
	}
	if n := testdb.Count(t, e.pool, "select count(*) from audit_logs where target_id = $1", leave.ID.String()); n != 2 {
		t.Fatalf("audit entries = %d, want 2", n)
	}
}

func TestHRIS06_HeadLeaveDecidedByAdmin(t *testing.T) {
	e := setupLeave(t)
	leave := e.submitLeave(t, e.headOps, leaveBody("sick", "2027-01-04", "2027-01-04", nil))
	apitest.RequireError(t, e.decide(t, e.headFin, leave, "approved", ""), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.decide(t, e.admin, leave, "rejected", "Lengkapi surat"), http.StatusOK)
	if mine := e.myLeaves(t, e.headOps); len(mine) != 1 || mine[0].Status != "rejected" {
		t.Fatalf("leaves = %+v", mine)
	}

	e.submitLeave(t, e.hr, leaveBody("other", "2027-01-04", "2027-01-04", &e.headOps.ID))
	apitest.RequireError(t, e.do(t, e.admin, http.MethodPost, "/hris/leaves", leaveBody("annual", "2027-01-04", "2027-01-04", nil)), http.StatusForbidden, "forbidden")
}

func TestHRIS07_OverlappingLeaveRejected(t *testing.T) {
	e := setupLeave(t)
	first := e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-03-08", "2027-03-12", &e.headOps.ID))
	for _, period := range [][2]string{{"2027-03-12", "2027-03-15"}, {"2027-03-01", "2027-03-08"}, {"2027-03-09", "2027-03-10"}, {"2027-03-01", "2027-03-31"}} {
		rec := e.do(t, e.staffOps, http.MethodPost, "/hris/leaves", leaveBody("sick", period[0], period[1], &e.headOps.ID))
		apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	}
	e.submitLeave(t, e.staffFin, leaveBody("annual", "2027-03-08", "2027-03-12", &e.headFin.ID))
	e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-03-13", "2027-03-13", &e.headOps.ID))

	path := "/approvals/" + first.ApprovalID.String() + "/cancel"
	apitest.RequireError(t, e.do(t, e.staffFin, http.MethodPost, path, nil), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.do(t, e.staffOps, http.MethodPost, path, nil), http.StatusOK)
	e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-03-08", "2027-03-12", &e.headOps.ID))
	if n := testdb.Count(t, e.pool, "select count(*) from leave_requests where id = $1 and status = 'cancelled' and reviewed_by is null", first.ID); n != 1 {
		t.Fatal("cancelled leave not recorded")
	}
}

func TestHRIS07_ConcurrentSubmissionsStoreOneLeave(t *testing.T) {
	e := setupLeave(t)
	codes := make([]int, 4)
	requests := make([]*http.Request, len(codes))
	for i := range requests {
		requests[i] = apitest.NewRequest(t, http.MethodPost, "/hris/leaves", leaveBody("annual", "2027-04-01", "2027-04-02", &e.headOps.ID), testdb.SessionCookie(t, e.pool, e.staffOps.ID))
	}
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			e.router.ServeHTTP(rec, requests[i])
			codes[i] = rec.Code
		})
	}
	wg.Wait()
	created := 0
	for _, code := range codes {
		if code == http.StatusCreated {
			created++
		}
	}
	if n := testdb.Count(t, e.pool, "select count(*) from leave_requests"); created != 1 || n != 1 {
		t.Fatalf("codes = %v, rows = %d", codes, n)
	}
}

func TestCreateLeave_InvalidInputStoresNothing(t *testing.T) {
	e := setupLeave(t)
	noReason := leaveBody("annual", "2027-01-04", "2027-01-05", &e.headOps.ID)
	noReason["reason"] = "  "
	nulReason := leaveBody("annual", "2027-01-04", "2027-01-05", &e.headOps.ID)
	nulReason["reason"] = "a\x00b"
	cases := map[string]map[string]any{
		"unknown type":     leaveBody("unpaid", "2027-01-04", "2027-01-05", &e.headOps.ID),
		"reversed dates":   leaveBody("annual", "2027-01-05", "2027-01-04", &e.headOps.ID),
		"invalid date":     leaveBody("annual", "2027-02-30", "2027-03-01", &e.headOps.ID),
		"too long":         leaveBody("annual", "2027-01-01", "2028-01-01", &e.headOps.ID),
		"too far back":     leaveBody("sick", "2026-02-28", "2026-03-02", &e.headOps.ID),
		"too far ahead":    leaveBody("sick", "2028-02-28", "2028-03-02", &e.headOps.ID),
		"year zero":        leaveBody("annual", "0000-01-01", "0000-01-02", &e.headOps.ID),
		"nul in reason":    nulReason,
		"missing reason":   noReason,
		"missing approver": leaveBody("annual", "2027-01-04", "2027-01-05", nil),
		"staff approver":   leaveBody("annual", "2027-01-04", "2027-01-05", &e.staffFin.ID),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, e.do(t, e.staffOps, http.MethodPost, "/hris/leaves", body), http.StatusBadRequest, "validation_error")
		})
	}
	if n := testdb.Count(t, e.pool, "select (select count(*) from leave_requests) + (select count(*) from approvals)"); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func TestHRIS08_OnlyHRAndAdminSeeAllLeavesAndSummary(t *testing.T) {
	e := setup(t)
	office, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	today := time.Now().In(office)
	absent := e.submitLeave(t, e.staffOps, leaveBody("sick", today.AddDate(0, 0, -1).Format(time.DateOnly), today.AddDate(0, 0, 1).Format(time.DateOnly), &e.headOps.ID))
	apitest.RequireStatus(t, e.decide(t, e.headOps, absent, "approved", ""), http.StatusOK)
	e.submitLeave(t, e.staffFin, leaveBody("annual", today.Format(time.DateOnly), today.AddDate(0, 0, 1).Format(time.DateOnly), &e.headFin.ID))

	for _, actor := range []contract.Actor{e.staffOps, e.headOps} {
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/hris/leaves?scope=all", nil), http.StatusForbidden, "forbidden")
		apitest.RequireError(t, e.do(t, actor, http.MethodGet, "/hris/summary", nil), http.StatusForbidden, "forbidden")
	}
	for _, actor := range []contract.Actor{e.hr, e.admin} {
		rec := e.do(t, actor, http.MethodGet, "/hris/leaves?scope=all", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		if items := apitest.Decode[leaveList](t, rec).Items; len(items) != 2 {
			t.Fatalf("%s: leaves = %d, want 2", actor.Role, len(items))
		}
		rec = e.do(t, actor, http.MethodGet, "/hris/summary", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		summary := apitest.Decode[hris.Summary](t, rec)
		if summary.ActiveEmployees != 7 || len(summary.AbsentToday) != 1 || summary.AbsentToday[0].UserID != e.staffOps.ID {
			t.Fatalf("%s: summary = %+v", actor.Role, summary)
		}
	}
}

func (e *env) remainingLeave(t *testing.T, actor contract.Actor) int {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/hris/leaves/balance", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	balance := apitest.Decode[hris.LeaveBalance](t, rec)
	if balance.TotalDays != 12 || balance.UsedDays+balance.RemainingDays != 12 {
		t.Fatalf("balance = %+v", balance)
	}
	return balance.RemainingDays
}

func TestHRIS09_AnnualLeaveLimitedToTwelveDaysPerYear(t *testing.T) {
	e := setupLeave(t)
	approver := &e.headOps.ID
	full := e.submitLeave(t, e.staffOps, leaveBody("annual", "2027-03-01", "2027-03-12", approver))
	extra := leaveBody("annual", "2027-05-03", "2027-05-03", approver)
	apitest.RequireError(t, e.do(t, e.staffOps, http.MethodPost, "/hris/leaves", extra), http.StatusBadRequest, "validation_error")
	apitest.RequireStatus(t, e.decide(t, e.headOps, full, "approved", ""), http.StatusOK)
	apitest.RequireError(t, e.do(t, e.staffOps, http.MethodPost, "/hris/leaves", extra), http.StatusBadRequest, "validation_error")

	e.submitLeave(t, e.staffOps, leaveBody("sick", "2027-06-01", "2027-06-05", approver))
	e.submitLeave(t, e.staffOps, leaveBody("other", "2027-06-07", "2027-06-07", approver))
	finApprover := &e.headFin.ID
	e.submitLeave(t, e.staffFin, leaveBody("annual", "2027-05-03", "2027-05-03", finApprover))

	apitest.RequireError(t, e.do(t, e.staffOps, http.MethodPost, "/hris/leaves", leaveBody("annual", "2027-12-31", "2028-01-02", approver)), http.StatusBadRequest, "validation_error")
	crossing := e.submitLeave(t, e.staffFin, leaveBody("annual", "2027-12-22", "2028-01-12", finApprover))
	if crossing.DaysCount != 22 {
		t.Fatalf("days = %d, want 22", crossing.DaysCount)
	}
	apitest.RequireError(t, e.do(t, e.staffFin, http.MethodPost, "/hris/leaves", leaveBody("annual", "2028-02-01", "2028-02-01", finApprover)), http.StatusBadRequest, "validation_error")
}

func TestHRIS09_RejectedAndCancelledLeaveReturnsQuota(t *testing.T) {
	e := setupLeave(t)
	if got := e.remainingLeave(t, e.staffOps); got != 12 {
		t.Fatalf("remaining = %d, want 12", got)
	}
	body := leaveBody("annual", "2027-03-01", "2027-03-05", &e.headOps.ID)
	leave := e.submitLeave(t, e.staffOps, body)
	if got := e.remainingLeave(t, e.staffOps); got != 7 {
		t.Fatalf("remaining while pending = %d, want 7", got)
	}
	apitest.RequireStatus(t, e.decide(t, e.headOps, leave, "rejected", "Sedang sibuk"), http.StatusOK)
	if got := e.remainingLeave(t, e.staffOps); got != 12 {
		t.Fatalf("remaining after rejection = %d, want 12", got)
	}
	leave = e.submitLeave(t, e.staffOps, body)
	apitest.RequireStatus(t, e.do(t, e.staffOps, http.MethodPost, "/approvals/"+leave.ApprovalID.String()+"/cancel", nil), http.StatusOK)
	if got := e.remainingLeave(t, e.staffOps); got != 12 {
		t.Fatalf("remaining after cancellation = %d, want 12", got)
	}
	apitest.RequireError(t, e.do(t, e.admin, http.MethodGet, "/hris/leaves/balance", nil), http.StatusForbidden, "forbidden")
}

func TestHRIS10_ApproverIsOwnDivisionHeadOrAdmin(t *testing.T) {
	e := setupLeave(t)
	for _, actor := range []contract.Actor{e.staffOps, e.hr} {
		rec := e.do(t, actor, http.MethodPost, "/hris/leaves", leaveBody("sick", "2027-03-02", "2027-03-02", &e.headFin.ID))
		apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
		e.submitLeave(t, actor, leaveBody("sick", "2027-03-02", "2027-03-02", &e.headOps.ID))
		e.submitLeave(t, actor, leaveBody("sick", "2027-03-03", "2027-03-03", &e.admin.ID))
	}
	if n := testdb.Count(t, e.pool, "select count(*) from leave_requests"); n != 4 {
		t.Fatalf("rows = %d, want 4", n)
	}
}

func TestHRIS11_AccountChangedDuringSubmission(t *testing.T) {
	cases := map[string]struct {
		change string
		status int
	}{
		"deactivated":    {"update users set is_active = false where id = $1", http.StatusUnauthorized},
		"became admin":   {"update users set role = 'admin', division_id = null where id = $1", http.StatusForbidden},
		"moved division": {"update users set division_id = (select id from divisions where name = 'Keuangan') where id = $1", http.StatusBadRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := setupLeave(t)
			req := apitest.NewRequest(t, http.MethodPost, "/hris/leaves", leaveBody("sick", "2027-03-02", "2027-03-02", &e.headOps.ID), testdb.SessionCookie(t, e.pool, e.staffOps.ID))
			tx, err := e.pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			if _, err := tx.Exec(t.Context(), tc.change, e.staffOps.ID); err != nil {
				t.Fatalf("change account: %v", err)
			}
			rec := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				e.router.ServeHTTP(rec, req)
			}()
			const waiting = "select count(*) from pg_stat_activity where wait_event_type = 'Lock' and query like '%for no key update%' and pid <> pg_backend_pid() and $1::bigint = any(pg_blocking_pids(pid))"
			blocker := int64(tx.Conn().PgConn().PID())
			for testdb.Count(t, e.pool, waiting, blocker) == 0 {
				select {
				case <-done:
					t.Fatalf("submission did not wait for the account change: %d", rec.Code)
				case <-time.After(10 * time.Millisecond):
				}
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatalf("commit: %v", err)
			}
			<-done
			apitest.RequireStatus(t, rec, tc.status)
			if n := testdb.Count(t, e.pool, "select count(*) from leave_requests"); n != 0 {
				t.Fatalf("rows = %d, want 0", n)
			}
		})
	}
}
