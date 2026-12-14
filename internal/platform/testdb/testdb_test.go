package testdb_test

import (
	"testing"

	"inventaris-kantor.local/internal/platform/testdb"
)

func TestNew_IsolatedMigratedSchemas(t *testing.T) {
	a := testdb.NewDB(t)
	b := testdb.NewDB(t)
	if a.Schema == b.Schema {
		t.Fatalf("schemas are shared: %s", a.Schema)
	}
	testdb.CreateDivision(t, a.Pool, "Keuangan")
	if n := testdb.Count(t, a.Pool, "select count(*) from divisions"); n != 1 {
		t.Fatalf("divisions in a = %d, want 1", n)
	}
	if n := testdb.Count(t, b.Pool, "select count(*) from divisions"); n != 0 {
		t.Fatalf("divisions in b = %d, want 0", n)
	}
	if n := testdb.Count(t, a.Pool, "select count(*) from information_schema.tables where table_schema = $1", a.Schema); n < 17 {
		t.Fatalf("tables in schema = %d, want all migrated tables", n)
	}
}
