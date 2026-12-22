package hris_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/approval"
	"inventaris-kantor.local/internal/audit"
	"inventaris-kantor.local/internal/auth"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

type fakeChannels struct {
	mu          sync.Mutex
	synced      []uuid.UUID
	announcedTo []uuid.UUID
	channelID   uuid.UUID
}

func (f *fakeChannels) EnsureChannel(_ context.Context, _ pgx.Tx, _ uuid.UUID, _ string) (uuid.UUID, error) {
	return f.channelID, nil
}

func (f *fakeChannels) SyncMember(_ context.Context, _ pgx.Tx, userID uuid.UUID, _ *uuid.UUID) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.synced = append(f.synced, userID)
	return []uuid.UUID{f.channelID}, nil
}

func (f *fakeChannels) AnnounceChanged(_ context.Context, _ []uuid.UUID, alsoNotify []uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.announcedTo = append(f.announcedTo, alsoNotify...)
}

type env struct {
	pool     *pgxpool.Pool
	router   http.Handler
	channels *fakeChannels
	svc      *hris.Service
	divOps   uuid.UUID
	divFin   uuid.UUID
	admin    contract.Actor
	hr       contract.Actor
	headOps  contract.Actor
	headOps2 contract.Actor
	staffOps contract.Actor
	headFin  contract.Actor
	staffFin contract.Actor
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	e := &env{
		pool:     pool,
		channels: &fakeChannels{channelID: uuid.New()},
	}
	auditSvc := audit.NewService(pool)
	authSvc := auth.NewService(pool, auditSvc)
	notifySvc := notify.NewService(pool)
	approvalSvc := approval.NewService(pool, contract.StubPublisher{}, notifySvc)
	office, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	svc, err := hris.NewService(pool, e.channels, approvalSvc, approvalSvc, auditSvc, office)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	r := chi.NewRouter()
	r.Use(platform.RequireOrigin(apitest.Origin))
	r.Use(platform.RequireSession(authSvc.ResolveSession))
	hris.NewHandler(svc).Routes(r)
	approval.NewHandler(approvalSvc).Routes(r)
	notify.NewHandler(notifySvc).Routes(r)
	e.router = r

	e.svc = svc

	e.divOps = testdb.CreateDivision(t, pool, "Operasional")
	e.divFin = testdb.CreateDivision(t, pool, "Keuangan")
	e.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	e.hr = testdb.CreateUser(t, pool, contract.RoleHR, &e.divOps)
	e.headOps = testdb.CreateUser(t, pool, contract.RoleHead, &e.divOps)
	e.headOps2 = testdb.CreateUser(t, pool, contract.RoleHead, &e.divOps)
	e.staffOps = testdb.CreateUser(t, pool, contract.RoleStaff, &e.divOps)
	e.headFin = testdb.CreateUser(t, pool, contract.RoleHead, &e.divFin)
	e.staffFin = testdb.CreateUser(t, pool, contract.RoleStaff, &e.divFin)
	return e
}

func (e *env) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Do(t, e.router, method, path, body, testdb.SessionCookie(t, e.pool, actor.ID))
}

func TestHRIS01_EmployeesAndMutations(t *testing.T) {
	e := setup(t)

	rec := e.do(t, e.staffOps, http.MethodGet, "/hris/employees", nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")

	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/employees/me", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	me := apitest.Decode[hris.Employee](t, rec)
	if me.UserID != e.staffOps.ID || me.BaseSalary == nil || me.Allowances == nil {
		t.Fatalf("expected full own profile, got %+v", me)
	}

	for _, actor := range []contract.Actor{e.headOps, e.staffOps} {
		rec := e.do(t, actor, http.MethodPatch, "/hris/employees/"+e.staffOps.ID.String(), map[string]any{
			"job_title": "Senior Staff",
		})
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}

	rec = e.do(t, e.hr, http.MethodPatch, "/hris/employees/"+e.staffOps.ID.String(), map[string]any{
		"employee_code":     "EMP-001",
		"job_title":         "Analis Keuangan",
		"employment_status": "active",
		"joined_at":         "2025-01-15",
		"bank_name":         "BCA",
		"bank_account":      "1234567890",
		"base_salary":       7000000,
		"allowances":        1500000,
		"division_id":       e.divFin,
		"mutation_reason":   "Rotasi divisi",
		"effective_date":    "2026-12-01",
	})
	apitest.RequireStatus(t, rec, http.StatusOK)
	updated := apitest.Decode[hris.Employee](t, rec)
	if updated.DivisionID == nil || *updated.DivisionID != e.divFin {
		t.Fatalf("division_id not updated: %+v", updated.DivisionID)
	}
	if updated.BaseSalary == nil || *updated.BaseSalary != 7000000 {
		t.Fatalf("base_salary mismatch: %+v", updated.BaseSalary)
	}
	if !slices.Contains(e.channels.synced, e.staffOps.ID) {
		t.Fatalf("expected DivisionChannels.SyncMember to be called for %s", e.staffOps.ID)
	}
	if !slices.Contains(e.channels.announcedTo, e.staffOps.ID) {
		t.Fatalf("expected DivisionChannels.AnnounceChanged to be called for %s", e.staffOps.ID)
	}

	for _, actor := range []contract.Actor{e.hr, e.admin} {
		rec = e.do(t, actor, http.MethodGet, "/hris/employees", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		list := apitest.Decode[struct {
			Items []hris.Employee `json:"items"`
		}](t, rec)
		if len(list.Items) != 7 {
			t.Fatalf("%s: employees = %d, want 7", actor.Role, len(list.Items))
		}
		for _, item := range list.Items {
			if item.BaseSalary == nil {
				t.Fatalf("%s: salary missing for %s", actor.Role, item.UserID)
			}
		}
	}

	rec = e.do(t, e.headFin, http.MethodGet, "/hris/employees", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	var rawHead struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rawHead); err != nil {
		t.Fatalf("decode raw head list: %v", err)
	}
	if len(rawHead.Items) != 3 {
		t.Fatalf("expected 3 employees in Keuangan, got %d", len(rawHead.Items))
	}
	for _, item := range rawHead.Items {
		for _, secret := range []string{"email", "bank_name", "bank_account", "base_salary", "allowances"} {
			if _, exists := item[secret]; exists {
				t.Fatalf("head should not receive sensitive field %q", secret)
			}
		}
	}

	rec = e.do(t, e.headFin, http.MethodGet, "/hris/employees?division_id="+e.divOps.String(), nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")

	for _, actor := range []contract.Actor{e.hr, e.admin, e.staffOps, e.headFin} {
		rec = e.do(t, actor, http.MethodGet, "/hris/employees/"+e.staffOps.ID.String()+"/mutations", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		muts := apitest.Decode[struct {
			Items []hris.EmployeeMutation `json:"items"`
		}](t, rec)
		if len(muts.Items) != 1 || muts.Items[0].FromDivisionID == nil || *muts.Items[0].FromDivisionID != e.divOps {
			t.Fatalf("unexpected mutations for actor %s: %+v", actor.Role, muts.Items)
		}
	}
	for _, actor := range []contract.Actor{e.headOps, e.staffFin} {
		rec = e.do(t, actor, http.MethodGet, "/hris/employees/"+e.staffOps.ID.String()+"/mutations", nil)
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
}

func TestHRIS02_Attendance(t *testing.T) {
	e := setup(t)

	rec := e.do(t, e.staffOps, http.MethodGet, "/hris/attendance/today", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	today := apitest.Decode[hris.TodayAttendance](t, rec)
	if today.Record != nil {
		t.Fatalf("expected nil record before clock-in, got %+v", today.Record)
	}

	rec = e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-out", map[string]any{})
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")

	rec = e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-in", map[string]any{"note": "WFO"})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	ci := apitest.Decode[hris.AttendanceRecord](t, rec)
	if ci.ClockInAt == nil || ci.ClockOutAt != nil {
		t.Fatalf("unexpected clock-in record: %+v", ci)
	}

	rec = e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-in", map[string]any{})
	apitest.RequireError(t, rec, http.StatusConflict, "already_clocked_in")

	rec = e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-out", map[string]any{})
	apitest.RequireStatus(t, rec, http.StatusOK)
	co := apitest.Decode[hris.AttendanceRecord](t, rec)
	if co.ClockOutAt == nil {
		t.Fatalf("expected clock_out_at to be set")
	}

	rec = e.do(t, e.staffOps, http.MethodPost, "/hris/attendance/clock-out", map[string]any{})
	apitest.RequireError(t, rec, http.StatusConflict, "already_clocked_out")

	rec = e.do(t, e.staffFin, http.MethodPost, "/hris/attendance/clock-in", map[string]any{})
	apitest.RequireStatus(t, rec, http.StatusCreated)

	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/attendance?scope=division", nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/attendance?scope=all", nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	rec = e.do(t, e.headOps, http.MethodGet, "/hris/attendance?scope=all", nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")

	rec = e.do(t, e.headOps, http.MethodGet, "/hris/attendance?scope=division", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	divAtt := apitest.Decode[struct {
		Items []hris.AttendanceRecord `json:"items"`
	}](t, rec)
	if len(divAtt.Items) != 1 || divAtt.Items[0].UserID != e.staffOps.ID {
		t.Fatalf("expected only staffOps in divOps attendance, got %+v", divAtt.Items)
	}

	for _, actor := range []contract.Actor{e.hr, e.admin} {
		rec = e.do(t, actor, http.MethodGet, "/hris/attendance?scope=all", nil)
		apitest.RequireStatus(t, rec, http.StatusOK)
		all := apitest.Decode[struct {
			Items []hris.AttendanceRecord `json:"items"`
		}](t, rec)
		if len(all.Items) != 2 {
			t.Fatalf("%s: attendance = %d, want 2", actor.Role, len(all.Items))
		}
	}
}

func TestHRIS04_PayrollsAndPayslips(t *testing.T) {
	e := setup(t)

	rec := e.do(t, e.hr, http.MethodPatch, "/hris/employees/"+e.staffOps.ID.String(), map[string]any{
		"base_salary": 6000000,
		"allowances":  1000000,
	})
	apitest.RequireStatus(t, rec, http.StatusOK)

	for _, actor := range []contract.Actor{e.headOps, e.staffOps} {
		rec = e.do(t, actor, http.MethodGet, "/hris/payrolls", nil)
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
		rec = e.do(t, actor, http.MethodPost, "/hris/payrolls", map[string]any{"period_month": "2026-12"})
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}

	rec = e.do(t, e.hr, http.MethodPost, "/hris/payrolls", map[string]any{"period_month": "2026-12"})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	period := apitest.Decode[hris.PayrollPeriodDetail](t, rec)
	if period.Status != "draft" || len(period.Items) == 0 {
		t.Fatalf("unexpected payroll period: %+v", period)
	}

	rec = e.do(t, e.hr, http.MethodPost, "/hris/payrolls", map[string]any{"period_month": "2026-12"})
	apitest.RequireError(t, rec, http.StatusConflict, "duplicate_period")

	var staffItem, otherItem hris.PayrollItem
	for _, it := range period.Items {
		switch it.UserID {
		case e.staffOps.ID:
			staffItem = it
		case e.staffFin.ID:
			otherItem = it
		}
	}
	if staffItem.ID == uuid.Nil || otherItem.ID == uuid.Nil {
		t.Fatalf("expected items for staffOps and staffFin")
	}

	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/payslips/me", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	slips := apitest.Decode[struct {
		Items []hris.Payslip `json:"items"`
	}](t, rec)
	if len(slips.Items) != 0 {
		t.Fatalf("expected 0 payslips while draft, got %d", len(slips.Items))
	}
	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/payslips/me/"+staffItem.ID.String(), nil)
	apitest.RequireError(t, rec, http.StatusNotFound, "not_found")

	for _, actor := range []contract.Actor{e.headOps, e.staffOps} {
		rec = e.do(t, actor, http.MethodGet, "/hris/payrolls/"+period.ID.String(), nil)
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
		rec = e.do(t, actor, http.MethodPatch, "/hris/payrolls/"+period.ID.String()+"/items/"+staffItem.ID.String(), map[string]any{"overtime_pay": 1})
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}

	rec = e.do(t, e.hr, http.MethodPatch, "/hris/payrolls/"+period.ID.String()+"/items/"+staffItem.ID.String(), map[string]any{
		"overtime_pay": 500000,
		"deductions":   200000,
		"note":         "Lembur akhir tahun",
	})
	apitest.RequireStatus(t, rec, http.StatusOK)
	updatedItem := apitest.Decode[hris.PayrollItem](t, rec)
	if updatedItem.NetSalary != 7300000 {
		t.Fatalf("net_salary = %d, want 7300000", updatedItem.NetSalary)
	}

	rec = e.do(t, e.headOps, http.MethodPost, "/hris/payrolls/"+period.ID.String()+"/finalize", nil)
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")

	rec = e.do(t, e.admin, http.MethodPost, "/hris/payrolls/"+period.ID.String()+"/finalize", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	finalized := apitest.Decode[hris.PayrollPeriod](t, rec)
	if finalized.Status != "finalized" || finalized.FinalizedAt == nil {
		t.Fatalf("expected finalized period, got %+v", finalized)
	}

	rec = e.do(t, e.hr, http.MethodPatch, "/hris/payrolls/"+period.ID.String()+"/items/"+staffItem.ID.String(), map[string]any{
		"overtime_pay": 0,
	})
	apitest.RequireError(t, rec, http.StatusConflict, "invalid_transition")
	rec = e.do(t, e.hr, http.MethodPost, "/hris/payrolls/"+period.ID.String()+"/finalize", nil)
	apitest.RequireError(t, rec, http.StatusConflict, "invalid_transition")

	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/payslips/me", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	slips = apitest.Decode[struct {
		Items []hris.Payslip `json:"items"`
	}](t, rec)
	if len(slips.Items) != 1 || slips.Items[0].NetSalary != 7300000 {
		t.Fatalf("unexpected own payslips: %+v", slips.Items)
	}
	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/payslips/me/"+staffItem.ID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	rec = e.do(t, e.staffOps, http.MethodGet, "/hris/payslips/me/"+otherItem.ID.String(), nil)
	apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
}
