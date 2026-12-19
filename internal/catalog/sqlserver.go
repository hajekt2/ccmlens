package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// SQLServerCatalogSchemaVersion is the schema version of the embedded SQL
// Server column facts.
const SQLServerCatalogSchemaVersion = 1

// ErrSQLServerCatalogUnavailable reports a catalog that holds no SQL Server
// column facts.
var ErrSQLServerCatalogUnavailable = errors.New("the SQL Server catalog holds no column facts")

// SQLServerObservations are catalog-wide column counts: totals per SQL Server
// type, nullability, string widths and date-time types, as sys.columns and
// INFORMATION_SCHEMA.COLUMNS report them. They are checked against the
// embedded column facts.
type SQLServerObservations struct {
	Tables                            int            `json:"tables"`
	Columns                           int            `json:"columns"`
	ColumnsByType                     map[string]int `json:"columns_by_type"`
	NullableByType                    map[string]int `json:"nullable_by_type"`
	BitNullable                       int            `json:"bit_nullable"`
	BitNotNull                        int            `json:"bit_not_null"`
	StringTypesPresent                []string       `json:"string_types_present"`
	StringColumns                     int            `json:"string_columns"`
	UTF16OctetLengthIsTwiceCharacters int            `json:"utf16_octet_length_is_twice_characters"`
	DeclaredCharactersMin             *int           `json:"declared_characters_min"`
	DeclaredCharactersMax             *int           `json:"declared_characters_max"`
	DateTimeTypesPresent              []string       `json:"datetime_types_present"`
}

// SQLServerColumn is one sys.columns row. MaxBytes is max_length in
// bytes; MaxChars is the declared character width INFORMATION_SCHEMA reports
// for character columns, and is absent for every other type.
type SQLServerColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	MaxBytes int    `json:"max_bytes"`
	MaxChars *int   `json:"max_chars,omitempty"`
	Nullable bool   `json:"nullable"`
}

// DeclaredCharacters returns the declared character width of a character
// column. sys.columns.max_length counts bytes: CHAR and VARCHAR store one byte
// per character, NCHAR and NVARCHAR two UTF-16 bytes per code unit.
func (column SQLServerColumn) DeclaredCharacters() (int, bool) {
	switch column.Type {
	case "char", "varchar":
		return column.MaxBytes, true
	case "nchar", "nvarchar":
		return column.MaxBytes / 2, true
	}
	return 0, false
}

// SQLServerTable is one table and its columns, in column_id order.
type SQLServerTable struct {
	Name    string            `json:"name"`
	Columns []SQLServerColumn `json:"columns"`
}

// Available reports whether this catalog carries SQL Server column facts. A
// build that carries none reports false, so a caller refuses instead of
// comparing against an empty schema.
func (catalog *SQLServerCatalog) Available() bool { return catalog.available }

func validateSQLServerTables(tables []SQLServerTable) error {
	names := make(map[string]struct{}, len(tables))
	for _, table := range tables {
		if table.Name == "" {
			return fmt.Errorf("SQL Server catalog contains a table with no name")
		}
		if _, exists := names[table.Name]; exists {
			return fmt.Errorf("SQL Server catalog contains duplicate table %q", table.Name)
		}
		names[table.Name] = struct{}{}
		if len(table.Columns) == 0 {
			return fmt.Errorf("SQL Server table %q has no columns", table.Name)
		}
		columns := make(map[string]struct{}, len(table.Columns))
		for _, column := range table.Columns {
			if column.Name == "" || column.Type == "" {
				return fmt.Errorf("%s contains a column with no name or type", table.Name)
			}
			if _, exists := columns[column.Name]; exists {
				return fmt.Errorf("%s contains duplicate column %q", table.Name, column.Name)
			}
			columns[column.Name] = struct{}{}
			if column.MaxBytes <= 0 {
				return fmt.Errorf("%s.%s has max_bytes %d", table.Name, column.Name, column.MaxBytes)
			}
			declared, isCharacter := column.DeclaredCharacters()
			if !isCharacter {
				if column.MaxChars != nil {
					return fmt.Errorf("%s.%s records max_chars on non-character type %q", table.Name, column.Name, column.Type)
				}
				continue
			}
			if column.MaxChars == nil {
				return fmt.Errorf("%s.%s records no max_chars for %q", table.Name, column.Name, column.Type)
			}
			if *column.MaxChars != declared {
				return fmt.Errorf("%s.%s declares %d characters but max_bytes %d gives %d", table.Name, column.Name, *column.MaxChars, column.MaxBytes, declared)
			}
		}
	}
	return nil
}

// deriveSQLServerObservations recomputes the catalog-wide facts from the stored
// columns, so a hand-edited table cannot disagree with its summary.
func deriveSQLServerObservations(tables []SQLServerTable) (SQLServerObservations, error) {
	derived := SQLServerObservations{
		Tables:         len(tables),
		ColumnsByType:  map[string]int{},
		NullableByType: map[string]int{},
	}
	stringTypes := map[string]struct{}{}
	dateTimeTypes := map[string]struct{}{}
	var minCharacters, maxCharacters *int
	for _, table := range tables {
		for _, column := range table.Columns {
			derived.Columns++
			derived.ColumnsByType[column.Type]++
			if column.Nullable {
				derived.NullableByType[column.Type]++
			}
			if column.Type == "bit" {
				if column.Nullable {
					derived.BitNullable++
				} else {
					derived.BitNotNull++
				}
			}
			declared, isCharacter := column.DeclaredCharacters()
			if !isCharacter {
				continue
			}
			stringTypes[column.Type] = struct{}{}
			derived.StringColumns++
			if column.Type == "nchar" || column.Type == "nvarchar" {
				// INFORMATION_SCHEMA reports two octets per UTF-16 code unit.
				if column.MaxBytes == 2*declared {
					derived.UTF16OctetLengthIsTwiceCharacters++
				}
			}
			if minCharacters == nil || declared < *minCharacters {
				value := declared
				minCharacters = &value
			}
			if maxCharacters == nil || declared > *maxCharacters {
				value := declared
				maxCharacters = &value
			}
		}
	}
	derived.DeclaredCharactersMin = minCharacters
	derived.DeclaredCharactersMax = maxCharacters
	for name := range stringTypes {
		derived.StringTypesPresent = append(derived.StringTypesPresent, name)
	}
	for name := range derived.ColumnsByType {
		if strings.HasPrefix(name, "datetime") {
			dateTimeTypes[name] = struct{}{}
		}
	}
	for name := range dateTimeTypes {
		derived.DateTimeTypesPresent = append(derived.DateTimeTypesPresent, name)
	}
	sort.Strings(derived.StringTypesPresent)
	sort.Strings(derived.DateTimeTypesPresent)
	return derived, nil
}

// Tables returns independent copies of the tables.
func (catalog *SQLServerCatalog) Tables() []SQLServerTable {
	result := make([]SQLServerTable, len(catalog.tables))
	for i, table := range catalog.tables {
		result[i] = cloneSQLServerTable(table)
	}
	return result
}

func cloneSQLServerTable(table SQLServerTable) SQLServerTable {
	table.Columns = append([]SQLServerColumn(nil), table.Columns...)
	for i := range table.Columns {
		if table.Columns[i].MaxChars != nil {
			value := *table.Columns[i].MaxChars
			table.Columns[i].MaxChars = &value
		}
	}
	return table
}
