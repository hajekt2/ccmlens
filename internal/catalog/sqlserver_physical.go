package catalog

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// PhysicalSpec returns the SQL Server column facts as one line per table,
// without column names, tables in name order. Each column is `type,max_bytes,n`
// with n 1 for a nullable column, joined by `|`. Names and column order come
// from the logical catalog, which carries the same tables and columns in the
// same order as this physical spec.
func (catalog *SQLServerCatalog) PhysicalSpec() string {
	lines := make([]string, 0, len(catalog.tables))
	for _, table := range catalog.tables {
		columns := make([]string, 0, len(table.Columns))
		for _, column := range table.Columns {
			nullable := "0"
			if column.Nullable {
				nullable = "1"
			}
			columns = append(columns, column.Type+","+strconv.Itoa(column.MaxBytes)+","+nullable)
		}
		lines = append(lines, strings.Join(columns, "|"))
	}
	return strings.Join(lines, "\n")
}

// sqlServerFromPhysicalSpec rebuilds the table facts from a physical spec and
// the logical catalog. It refuses a spec that disagrees with the logical
// catalog on the number of tables or of columns in any table, so a stale spec
// cannot pair a type with the wrong column.
func sqlServerFromPhysicalSpec(spec, version string, logical *Catalog) (*SQLServerCatalog, error) {
	names := make([]string, 0, len(logical.tables))
	for _, table := range logical.tables {
		names = append(names, table.Name)
	}
	sort.Strings(names)
	lines := strings.Split(spec, "\n")
	if len(lines) != len(names) {
		return nil, fmt.Errorf("SQL Server physical spec has %d tables, the catalog has %d", len(lines), len(names))
	}
	tables := make([]SQLServerTable, len(names))
	for i, name := range names {
		table, _ := logical.Table(name)
		specs := strings.Split(lines[i], "|")
		if len(specs) != len(table.Columns) {
			return nil, fmt.Errorf("SQL Server physical spec has %d columns for %s, the catalog has %d", len(specs), name, len(table.Columns))
		}
		tables[i] = SQLServerTable{Name: name, Columns: make([]SQLServerColumn, len(specs))}
		for j, text := range specs {
			fields := strings.Split(text, ",")
			if len(fields) != 3 || (fields[2] != "0" && fields[2] != "1") {
				return nil, fmt.Errorf("SQL Server physical spec for %s column %d is malformed", name, j+1)
			}
			maxBytes, err := strconv.Atoi(fields[1])
			if err != nil {
				return nil, fmt.Errorf("SQL Server physical spec for %s column %d has a bad width: %w", name, j+1, err)
			}
			column := SQLServerColumn{Name: table.Columns[j].Name, Type: fields[0], MaxBytes: maxBytes, Nullable: fields[2] == "1"}
			if declared, isCharacter := column.DeclaredCharacters(); isCharacter {
				column.MaxChars = &declared
			}
			tables[i].Columns[j] = column
		}
	}
	if err := validateSQLServerTables(tables); err != nil {
		return nil, err
	}
	observations, err := deriveSQLServerObservations(tables)
	if err != nil {
		return nil, err
	}
	result := &SQLServerCatalog{
		schemaVersion: SQLServerCatalogSchemaVersion,
		observations:  observations,
		tables:        tables,
		tableByName:   make(map[string]int, len(tables)),
		version:       version,
		available:     true,
	}
	for i, table := range tables {
		result.tableByName[table.Name] = i
	}
	return result, nil
}
