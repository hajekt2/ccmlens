package catalog

import "testing"

// The generated physical spec and the logical catalog describe the same
// repository shape: every logical table and column is present in the spec, and
// the spec survives its own rendering.
func TestSQLServerPhysicalSpecMatchesTheLogicalCatalog(t *testing.T) {
	t.Parallel()
	source := SQLServerSource()
	if !source.Available() {
		t.Fatal("the embedded physical spec reports itself unavailable")
	}
	tables := source.Tables()
	logical := Current()
	if got, want := len(tables), len(logical.Tables()); got != want {
		t.Fatalf("physical spec has %d tables, logical catalog has %d", got, want)
	}
	for _, table := range tables {
		definition, ok := logical.Table(table.Name)
		if !ok {
			t.Fatalf("physical spec names %q, absent from the logical catalog", table.Name)
		}
		if got, want := len(table.Columns), len(definition.Columns); got != want {
			t.Fatalf("%s physical spec has %d columns, logical catalog has %d", table.Name, got, want)
		}
		for index, column := range table.Columns {
			if column.Name != definition.Columns[index].Name {
				t.Fatalf("%s column %d is %q in the physical spec, %q in the logical catalog", table.Name, index+1, column.Name, definition.Columns[index].Name)
			}
			if column.Type == "" || column.MaxBytes <= 0 {
				t.Fatalf("%s.%s has no established physical type or width", table.Name, column.Name)
			}
		}
	}
	if source.PhysicalSpec() != generatedSQLServerPhysical {
		t.Fatal("the embedded physical spec does not round-trip through the catalog")
	}
}
