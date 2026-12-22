package hris_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/hris"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
	"inventaris-kantor.local/migrations"
)

func (e *env) createPayroll(t *testing.T, month string) hris.PayrollPeriodDetail {
	t.Helper()
	rec := e.do(t, e.hr, http.MethodPost, "/hris/payrolls", map[string]any{"period_month": month})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[hris.PayrollPeriodDetail](t, rec)
}

func (e *env) payrollItem(t *testing.T, periodID, userID uuid.UUID) hris.PayrollItem {
	t.Helper()
	rec := e.do(t, e.hr, http.MethodGet, "/hris/payrolls/"+periodID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	for _, item := range apitest.Decode[hris.PayrollPeriodDetail](t, rec).Items {
		if item.UserID == userID {
			return item
		}
	}
	t.Fatalf("no payroll item for %s", userID)
	return hris.PayrollItem{}
}

func (e *env) payslip(t *testing.T, actor contract.Actor, itemID uuid.UUID) hris.Payslip {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/hris/payslips/me/"+itemID.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	slip := apitest.Decode[hris.Payslip](t, rec)
	rec = e.do(t, actor, http.MethodGet, "/hris/payslips/me", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	list := apitest.Decode[struct {
		Items []hris.Payslip `json:"items"`
	}](t, rec)
	if len(list.Items) != 1 || identityOf(list.Items[0]) != identityOf(slip) {
		t.Fatalf("payslip list = %+v, detail = %+v", list.Items, slip)
	}
	return slip
}

func text(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func identityOf(p hris.Payslip) [6]string {
	return [6]string{p.EmployeeName, text(p.EmployeeCode), text(p.JobTitle), text(p.DivisionName), text(p.BankName), text(p.BankAccount)}
}

func itemIdentityOf(i hris.PayrollItem) [4]string {
	return [4]string{i.UserName, text(i.EmployeeCode), text(i.JobTitle), text(i.DivisionName)}
}

func (e *env) changeIdentity(t *testing.T, userID uuid.UUID) {
	t.Helper()
	e.exec(t, "update users set name = 'Nama Baru' where id = $1", userID)
	e.patchEmployee(t, userID, map[string]any{
		"employee_code": "BARU-" + userID.String(), "job_title": "Jabatan Baru", "division_id": e.divFin,
		"bank_name": "Bank Baru", "bank_account": "999",
	})
	e.exec(t, "update divisions set name = 'Divisi Baru' where id = $1", e.divFin)
}

func TestHRIS04_FinalPayslipKeepsIdentityFromFinalization(t *testing.T) {
	e := setup(t)
	e.exec(t, "update users set name = 'Nama Lama' where id = $1", e.staffOps.ID)
	e.exec(t, "update users set name = 'Tanpa Profil' where id = $1", e.headOps.ID)
	period := e.createPayroll(t, "2026-12")
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"employee_code": "LAMA-1", "job_title": "Jabatan Lama", "bank_name": "Bank Lama", "bank_account": "111"})
	if got, want := itemIdentityOf(e.payrollItem(t, period.ID, e.staffOps.ID)), [4]string{"Nama Lama", "LAMA-1", "Jabatan Lama", "Operasional"}; got != want {
		t.Fatalf("draft item = %v, want current data %v", got, want)
	}

	apitest.RequireStatus(t, e.do(t, e.hr, http.MethodPost, "/hris/payrolls/"+period.ID.String()+"/finalize", nil), http.StatusOK)
	e.changeIdentity(t, e.staffOps.ID)
	e.changeIdentity(t, e.headOps.ID)

	for _, tc := range []struct {
		actor contract.Actor
		want  [6]string
	}{
		{e.staffOps, [6]string{"Nama Lama", "LAMA-1", "Jabatan Lama", "Operasional", "Bank Lama", "111"}},
		{e.headOps, [6]string{"Tanpa Profil", "<nil>", "<nil>", "Operasional", "<nil>", "<nil>"}},
	} {
		item := e.payrollItem(t, period.ID, tc.actor.ID)
		if got := itemIdentityOf(item); got != [4]string(tc.want[:4]) {
			t.Errorf("final item = %v, want %v", got, tc.want[:4])
		}
		if got := identityOf(e.payslip(t, tc.actor, item.ID)); got != tc.want {
			t.Errorf("payslip = %v, want %v", got, tc.want)
		}
	}
}

func TestMigration6_FillsFinalPeriodsOnly(t *testing.T) {
	e := setup(t)
	final, draft := e.createPayroll(t, "2026-11"), e.createPayroll(t, "2026-12")
	e.patchEmployee(t, e.staffOps.ID, map[string]any{"employee_code": "E-1", "job_title": "Analis", "bank_name": "BCA", "bank_account": "111"})

	db := stdlib.OpenDBFromPool(e.pool)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close migration db: %v", err)
		}
	})
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("migration provider: %v", err)
	}
	if _, err := provider.DownTo(t.Context(), 5); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	e.exec(t, "update payroll_periods set status = 'finalized', finalized_by = $2, finalized_at = now() where id = $1", final.ID, e.hr.ID)
	if _, err := provider.UpTo(t.Context(), 6); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	const filled = `select count(*) from payroll_items pi join users u on u.id = pi.user_id where pi.period_id = $1 and pi.user_id = $2
		and pi.employee_name = u.name and pi.employee_code = 'E-1' and pi.job_title = 'Analis'
		and pi.division_name = 'Operasional' and pi.bank_name = 'BCA' and pi.bank_account = '111'`
	if n := testdb.Count(t, e.pool, filled, final.ID, e.staffOps.ID); n != 1 {
		t.Fatal("final item was not filled with current data")
	}
	if n := testdb.Count(t, e.pool, "select count(*) from payroll_items where period_id = $1 and employee_name is null", final.ID); n != 0 {
		t.Fatalf("final items without a name = %d, want 0", n)
	}
	const untouched = `select count(*) from payroll_items where period_id = $1
		and num_nonnulls(employee_name, employee_code, job_title, division_name, bank_name, bank_account) > 0`
	if n := testdb.Count(t, e.pool, untouched, draft.ID); n != 0 {
		t.Fatalf("draft items with copies = %d, want 0", n)
	}
}

func TestPayslip_FinalizedWithoutCopiesFallsBackToCurrentData(t *testing.T) {
	e := setup(t)
	period := e.createPayroll(t, "2026-12")
	e.exec(t, "update users set name = 'Nama Kini' where id = $1", e.staffOps.ID)
	e.exec(t, "update payroll_periods set status = 'finalized', finalized_by = $2, finalized_at = now() where id = $1", period.ID, e.hr.ID)

	item := e.payrollItem(t, period.ID, e.staffOps.ID)
	if item.UserName != "Nama Kini" {
		t.Errorf("item name = %q", item.UserName)
	}
	if slip := e.payslip(t, e.staffOps, item.ID); slip.EmployeeName != "Nama Kini" {
		t.Errorf("payslip name = %q", slip.EmployeeName)
	}
}
