package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Tool-owned bounds for the exact-row export. They are this toolkit's limits,
// not format restrictions.
const (
	// CatalogRowsDefaultLimit and CatalogRowsMaxLimit bound one requested page.
	// An exact-key read always returns at most one row.
	CatalogRowsDefaultLimit = 100
	CatalogRowsMaxLimit     = 1000
	// CatalogRowsDefaultMaxPageBytes and CatalogRowsDefaultMaxCellBytes are the
	// default encoded-size bounds. A caller may raise them explicitly, but never
	// past CatalogRowsMaxPageBytes or CatalogRowsMaxCellBytes.
	CatalogRowsDefaultMaxPageBytes int64 = 8 << 20
	CatalogRowsDefaultMaxCellBytes int64 = 1 << 20
	CatalogRowsMaxPageBytes        int64 = 64 << 20
	CatalogRowsMaxCellBytes        int64 = 16 << 20
	// CatalogRowConsistencyIndependentRead records that the key probe and the
	// value fetch are separate reads, not a snapshot. It applies to a one-row
	// result as well.
	CatalogRowConsistencyIndependentRead = "independent-read"
	// CatalogRowContinuationSensitiveOptIn replaces a continuation key whose
	// values the default export must not echo.
	CatalogRowContinuationSensitiveOptIn = "sensitive-opt-in-required"
)

// contentBodyColumn names the one catalog column name that carries a CONTENT
// payload. The exclusion is by column name, not by type, so the catalog's other
// binary columns stay in scope for this operation.
const contentBodyColumn = "CONTENT"

// CatalogRowCellState is the one state of one exported cell. Absent is not a
// cell state: an exact key with no row is a not-found refusal, and a missing
// physical column is a schema-absence refusal.
type CatalogRowCellState string

const (
	CatalogRowCellValue    CatalogRowCellState = "value"
	CatalogRowCellNull     CatalogRowCellState = "null"
	CatalogRowCellRedacted CatalogRowCellState = "redacted"
	CatalogRowCellExcluded CatalogRowCellState = "excluded"
)

// CatalogRowAvailability is a column's availability in one export request. It is
// a property of the request policy, not of a stored row.
type CatalogRowAvailability string

const (
	CatalogColumnAvailable CatalogRowAvailability = "read"
	CatalogColumnRedacted  CatalogRowAvailability = "redacted"
	CatalogColumnExcluded  CatalogRowAvailability = "excluded"
)

// CatalogRowSensitivity lists the exact restricted selectors as `TABLE.COLUMN`
// keys. Selectors are exact, never name patterns, and restricting a column does
// not change the catalog denominator.
//
// A caller passes the set explicitly; a missing policy refuses.
type CatalogRowSensitivity struct {
	Restricted []string
}

// Restricted returns true when the exact table/column selector is restricted.
func (policy CatalogRowSensitivity) RestrictedSelector(table, column string) bool {
	selector := table + "." + column
	for _, entry := range policy.Restricted {
		if entry == selector {
			return true
		}
	}
	return false
}

// CatalogRowRequest selects stored rows through one exact selector. It carries
// no WHERE, ORDER BY, SQL expression, schema identifier or arbitrary field
// selection; the catalog resolves the table and the adapter owns qualification.
type CatalogRowRequest struct {
	Table    string
	Selector rowstore.CatalogRowSelector
	// Key holds every primary-key component for the key selector, or OI alone
	// for the history selector. Zero and negative stored keys are addressable.
	Key map[string]rowstore.Value
	// AfterKey holds a complete primary key from the preceding page. It is
	// re-validated here and never executed as SQL.
	AfterKey         map[string]rowstore.Value
	Limit            int
	MaxPageBytes     int64
	MaxCellBytes     int64
	IncludeSensitive bool
	// Sensitivity is required. A nil policy refuses the whole read.
	Sensitivity *CatalogRowSensitivity
}

// CatalogRowColumn describes one catalog column's exported availability.
type CatalogRowColumn struct {
	Name         string
	Kind         catalog.TypeKind
	Width        int
	Availability CatalogRowAvailability
}

// CatalogRowCell is one exported cell. A redacted or excluded cell carries no
// value, length, digest or NULL indicator.
type CatalogRowCell struct {
	Column string
	Kind   catalog.TypeKind
	State  CatalogRowCellState
	Value  rowstore.Value
}

// CatalogRowCells holds one row's cells in catalog column order. There is no
// name-keyed map, so a missing field cannot be confused with an absent one.
type CatalogRowCells struct {
	Cells []CatalogRowCell
}

// CatalogRowsPage is one bounded page of stored rows. It is a logical typed
// read, not a physical backup or a consistent snapshot.
type CatalogRowsPage struct {
	CatalogVersion string
	SchemaHash     string
	Backend        string
	Table          string
	PrimaryKey     []string
	Selector       rowstore.CatalogRowSelector
	Consistency    string
	Lossless       bool
	Columns        []CatalogRowColumn
	Rows           []CatalogRowCells
	HasMore        bool
	// NextAfterKey is nil when the page is empty or when its key values are
	// restricted; Continuation then names the opt-in instead.
	NextAfterKey rowstore.Row
	Continuation string
}

// ReadCatalogRows reads stored rows through the catalog exact-row seam. It
// applies no approval/latest, Trashcan, expiry or owner filter, and it supplies
// no defaults, trimming, lifecycle selection or payload decoding.
func (model *Model) ReadCatalogRows(ctx context.Context, request CatalogRowRequest) (CatalogRowsPage, LoadStats, error) {
	page := CatalogRowsPage{}
	if err := ctx.Err(); err != nil {
		return page, LoadStats{}, err
	}
	if request.Sensitivity == nil {
		return page, LoadStats{}, fmt.Errorf("catalog row read requires an explicit column sensitivity policy")
	}
	table, ok := model.catalog.Table(request.Table)
	if !ok {
		return page, LoadStats{}, fmt.Errorf("catalog has no table %q", request.Table)
	}
	selector := request.Selector
	if selector == "" {
		return page, LoadStats{}, fmt.Errorf("%s catalog row read requires exactly one selector", table.Name)
	}
	key, afterKey, err := validateCatalogRowSelection(table, selector, request.Key, request.AfterKey)
	if err != nil {
		return page, LoadStats{}, err
	}
	limit := request.Limit
	if limit == 0 {
		limit = CatalogRowsDefaultLimit
	}
	if selector == rowstore.CatalogRowSelectKey {
		limit = 1
	}
	if limit < 1 || limit > CatalogRowsMaxLimit {
		return page, LoadStats{}, fmt.Errorf("%s catalog row limit must be between 1 and %d", table.Name, CatalogRowsMaxLimit)
	}
	maxPageBytes, maxCellBytes := request.MaxPageBytes, request.MaxCellBytes
	if maxPageBytes == 0 {
		maxPageBytes = CatalogRowsDefaultMaxPageBytes
	}
	if maxCellBytes == 0 {
		maxCellBytes = CatalogRowsDefaultMaxCellBytes
	}
	if maxPageBytes < 1 || maxPageBytes > CatalogRowsMaxPageBytes {
		return page, LoadStats{}, fmt.Errorf("%s page byte bound must be between 1 and %d", table.Name, int64(CatalogRowsMaxPageBytes))
	}
	if maxCellBytes < 1 || maxCellBytes > CatalogRowsMaxCellBytes {
		return page, LoadStats{}, fmt.Errorf("%s cell byte bound must be between 1 and %d", table.Name, int64(CatalogRowsMaxCellBytes))
	}

	columns, projected, err := model.catalogRowProjection(table, *request.Sensitivity, request.IncludeSensitive)
	if err != nil {
		return page, LoadStats{}, err
	}
	adapterPage, err := model.store.ReadCatalogRows(ctx, rowstore.CatalogRowRead{
		Table:        table.Name,
		Selector:     selector,
		Key:          key,
		AfterKey:     afterKey,
		Columns:      projected,
		Limit:        limit,
		MaxCellBytes: maxCellBytes,
		MaxPageBytes: maxPageBytes,
	})
	stats := LoadStats{Batches: 1, Statements: adapterPage.Statements, RowsRead: len(adapterPage.Rows)}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return CatalogRowsPage{}, stats, ctxErr
	}
	if err != nil {
		return CatalogRowsPage{}, stats, err
	}
	// Absent is not NULL: an exact key that matches no row is a not-found
	// refusal, never a success carrying a fabricated or empty cell.
	if selector == rowstore.CatalogRowSelectKey && len(adapterPage.Rows) == 0 {
		return CatalogRowsPage{}, stats, &rowstore.StoreError{
			Class: rowstore.ErrorNotFound, Op: "read", Table: table.Name, Err: fmt.Errorf("primary key was not found"),
		}
	}

	pageBytes := rowstore.CatalogRowPageOverhead(table)
	if pageBytes > maxPageBytes {
		return CatalogRowsPage{}, stats, fmt.Errorf("%s page structure exceeds the encoded byte bound", table.Name)
	}
	rows := make([]CatalogRowCells, 0, len(adapterPage.Rows))
	for _, row := range adapterPage.Rows {
		cells := make([]CatalogRowCell, 0, len(columns))
		for _, column := range columns {
			if err := ctx.Err(); err != nil {
				return CatalogRowsPage{}, stats, err
			}
			// Reserve structural cost even for excluded and redacted cells.
			pageBytes += rowstore.CatalogRowEncodedCellBytes(column.Name, rowstore.Null(column.Kind))
			if pageBytes > maxPageBytes {
				return CatalogRowsPage{}, stats, fmt.Errorf("%s page exceeds the encoded byte bound", table.Name)
			}
			switch column.Availability {
			case CatalogColumnExcluded, CatalogColumnRedacted:
				cells = append(cells, CatalogRowCell{Column: column.Name, Kind: column.Kind, State: stateForAvailability(column.Availability)})
				continue
			}
			value, present := row[column.Name]
			if !present {
				return CatalogRowsPage{}, stats, fmt.Errorf("%s adapter returned no value for selected column %s", table.Name, column.Name)
			}
			if value.Kind() != column.Kind {
				return CatalogRowsPage{}, stats, fmt.Errorf("%s.%s decoded as %s, want %s", table.Name, column.Name, value.Kind(), column.Kind)
			}
			if err := rowstore.ValidateCatalogRowValue(value); err != nil {
				return CatalogRowsPage{}, stats, fmt.Errorf("%s.%s has invalid transport representation", table.Name, column.Name)
			}
			pageBytes += rowstore.CatalogRowEncodedCellBytes(column.Name, value) - rowstore.CatalogRowEncodedCellBytes(column.Name, rowstore.Null(column.Kind))
			if pageBytes > maxPageBytes {
				return CatalogRowsPage{}, stats, fmt.Errorf("%s page exceeds the encoded byte bound", table.Name)
			}
			state := CatalogRowCellValue
			if value.IsNull() {
				state = CatalogRowCellNull
			}
			cells = append(cells, CatalogRowCell{Column: column.Name, Kind: column.Kind, State: state, Value: value})
		}
		rows = append(rows, CatalogRowCells{Cells: cells})
	}

	lossless := true
	for _, column := range columns {
		if column.Availability == CatalogColumnRedacted {
			lossless = false
			break
		}
	}
	keyRestricted := false
	for _, name := range table.PrimaryKey {
		if request.Sensitivity.RestrictedSelector(table.Name, name) {
			keyRestricted = true
			break
		}
	}
	page = CatalogRowsPage{
		CatalogVersion: model.catalog.Version(),
		SchemaHash:     model.catalog.SchemaHash(),
		Backend:        model.store.Capabilities().Backend,
		Table:          table.Name,
		PrimaryKey:     append([]string(nil), table.PrimaryKey...),
		Selector:       selector,
		Consistency:    CatalogRowConsistencyIndependentRead,
		Lossless:       lossless,
		Columns:        columns,
		Rows:           rows,
		HasMore:        adapterPage.HasMore,
	}
	if keyRestricted && !request.IncludeSensitive {
		if adapterPage.HasMore {
			page.Continuation = CatalogRowContinuationSensitiveOptIn
		}
	} else {
		page.NextAfterKey = adapterPage.NextAfterKey
	}
	if err := ctx.Err(); err != nil {
		return CatalogRowsPage{}, stats, err
	}
	stats.RowsReturned = len(rows)
	return page, stats, nil
}

func stateForAvailability(availability CatalogRowAvailability) CatalogRowCellState {
	if availability == CatalogColumnExcluded {
		return CatalogRowCellExcluded
	}
	return CatalogRowCellRedacted
}

// catalogRowProjection decides availability before the adapter runs, so a
// restricted value never crosses the adapter boundary unless the caller opted
// in, and a CONTENT body is never fetched.
func (model *Model) catalogRowProjection(table catalog.Table, policy CatalogRowSensitivity, includeSensitive bool) ([]CatalogRowColumn, []string, error) {
	columns := make([]CatalogRowColumn, 0, len(table.Columns))
	projected := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		entry := CatalogRowColumn{Name: column.Name, Kind: column.Type.Kind, Width: column.Type.Length}
		switch {
		case column.Name == contentBodyColumn:
			entry.Availability = CatalogColumnExcluded
		case column.Type.Kind == catalog.TypeUnknown:
			return nil, nil, fmt.Errorf("%s.%s has an unknown catalog type; refusing to coerce it", table.Name, column.Name)
		case policy.RestrictedSelector(table.Name, column.Name) && !includeSensitive:
			entry.Availability = CatalogColumnRedacted
		default:
			entry.Availability = CatalogColumnAvailable
			projected = append(projected, column.Name)
		}
		columns = append(columns, entry)
	}
	// A restricted primary-key component still has to cross the adapter
	// boundary, because keyset paging compares the complete key. Its value
	// stays out of the exported cells.
	for _, name := range table.PrimaryKey {
		already := false
		for _, selected := range projected {
			if selected == name {
				already = true
				break
			}
		}
		if !already {
			projected = append(projected, name)
		}
	}
	return columns, projected, nil
}

// validateCatalogRowSelection rejects partial keys, NULL keys, duplicates,
// unknown fields and mismatched types before any SQL runs.
func validateCatalogRowSelection(table catalog.Table, selector rowstore.CatalogRowSelector, key, after map[string]rowstore.Value) (rowstore.Row, rowstore.Row, error) {
	switch selector {
	case rowstore.CatalogRowSelectKey, rowstore.CatalogRowSelectHistory, rowstore.CatalogRowSelectPage:
	default:
		return nil, nil, fmt.Errorf("%s has unknown catalog row selector %q", table.Name, selector)
	}
	if selector == rowstore.CatalogRowSelectHistory {
		if len(table.PrimaryKey) != 2 || table.PrimaryKey[0] != "OI" || table.PrimaryKey[1] != "VERSION" {
			return nil, nil, fmt.Errorf("%s history selection requires a catalog primary key of exactly (OI, VERSION)", table.Name)
		}
	}
	normalizedKey, err := normalizeCatalogRowKey(table, key, selector == rowstore.CatalogRowSelectHistory)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s: %w", table.Name, selector, err)
	}
	if selector == rowstore.CatalogRowSelectPage && len(normalizedKey) != 0 {
		return nil, nil, fmt.Errorf("%s page selection accepts no key cells", table.Name)
	}
	if selector == rowstore.CatalogRowSelectKey && len(normalizedKey) != len(table.PrimaryKey) {
		return nil, nil, fmt.Errorf("%s key selection requires exactly %d primary-key cell(s)", table.Name, len(table.PrimaryKey))
	}
	if selector == rowstore.CatalogRowSelectHistory && len(normalizedKey) != 1 {
		return nil, nil, fmt.Errorf("%s history selection requires exactly the OI key cell", table.Name)
	}
	normalizedAfter, err := normalizeCatalogRowKey(table, after, false)
	if err != nil {
		return nil, nil, fmt.Errorf("%s page key: %w", table.Name, err)
	}
	if len(normalizedAfter) == 0 {
		return normalizedKey, nil, nil
	}
	if selector == rowstore.CatalogRowSelectKey {
		return nil, nil, fmt.Errorf("%s exact-key selection accepts no page key", table.Name)
	}
	if len(normalizedAfter) != len(table.PrimaryKey) {
		return nil, nil, fmt.Errorf("%s page key must contain every primary-key column", table.Name)
	}
	return normalizedKey, normalizedAfter, nil
}

func normalizeCatalogRowKey(table catalog.Table, key map[string]rowstore.Value, history bool) (rowstore.Row, error) {
	if len(key) == 0 {
		return nil, nil
	}
	result := make(rowstore.Row, len(key))
	for name, value := range key {
		column, ok := table.Column(name)
		if !ok {
			return nil, fmt.Errorf("column %q is absent from the catalog", name)
		}
		if history && name != "OI" {
			return nil, fmt.Errorf("history selection accepts only the OI key cell, got %s", name)
		}
		if value.IsNull() {
			return nil, fmt.Errorf("primary key %s cannot be NULL", name)
		}
		if value.Kind() != column.Type.Kind {
			return nil, fmt.Errorf("%s expects %s, got %s", name, column.Type.Kind, value.Kind())
		}
		result[name] = value
	}
	return result, nil
}
