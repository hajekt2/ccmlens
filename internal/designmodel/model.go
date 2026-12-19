package designmodel

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

const maxRowsPerBatch = 10000

// New creates a design model backed by a RowStore and schema catalog.
func New(store rowstore.ReadStore, schema *catalog.Catalog) (*Model, error) {
	if store == nil || schema == nil {
		return nil, fmt.Errorf("design model requires a RowStore and catalog")
	}
	model := &Model{store: store, catalog: schema}
	model.schema = rowstore.NewPhysicalSchemaInventory(store.ListTables, func(ctx context.Context, table string) ([]string, uint64, error) {
		entry, count, err := store.InspectTable(ctx, table)
		return entry.Columns, count, err
	}, strings.ToUpper)
	return model, nil
}

// LoadStats reports the database work done by one model load. Current adapters
// dispatch one SQL statement per round trip, so Statements also counts round
// trips. Batches counts the RowStore calls made by the model. Schema inspection
// statements are reported separately in PhysicalSchemaStatements. Discovery
// also includes adapter metadata enumeration in Statements because
// Client.QueryCount does not count those metadata calls.
type LoadStats struct {
	Batches                  int
	RowsRead                 int
	RowsReturned             int
	Statements               uint64
	PhysicalSchemaStatements uint64
}

// Header is the shared typed header for versioned design objects. Image holds
// the complete catalog row, including columns the caller does not inspect.
type Header struct {
	table                  string
	image                  rowstore.Row
	oi                     int32
	version                int32
	versionCount           int
	approvedVersionMissing bool
}

func (header Header) OI() int32           { return header.oi }
func (header Header) Version() int32      { return header.version }
func (header Header) Image() rowstore.Row { return cloneRow(header.image) }
func (header Header) Value(column string) (rowstore.Value, bool) {
	value, ok := header.image[column]
	return value, ok
}
func (header Header) Name() rowstore.Value { return header.image["NAME"] }

// ObjectVersion identifies one exact version a read requests.
type ObjectVersion struct {
	OI      int32
	Version int32
}

func validateCompleteImage(table catalog.Table, image rowstore.Row) error {
	if len(image) != len(table.Columns) {
		return fmt.Errorf("%s row has %d columns, want all %d catalog columns", table.Name, len(image), len(table.Columns))
	}
	for _, column := range table.Columns {
		if _, ok := image[column.Name]; !ok {
			return fmt.Errorf("%s row is missing catalog column %s", table.Name, column.Name)
		}
	}
	return nil
}

func newHeader(table catalog.Table, image rowstore.Row, versionCount int, approvedMissing bool) (Header, error) {
	if table.Name == "SECTION" {
		image = InterpretSection(image).StoredFields()
	}
	oi, err := int32FromValue(image["OI"])
	if err != nil || oi < 0 {
		return Header{}, fmt.Errorf("%s row has invalid OI", table.Name)
	}
	version, err := int32FromValue(image["VERSION"])
	if err != nil || version <= 0 {
		return Header{}, fmt.Errorf("%s OI %d has invalid VERSION", table.Name, oi)
	}
	stored := cloneRow(image)
	switch table.Name {
	case "EFUNCTION":
		stored = InterpretFunction(image).stored
	case "DOCUMENT":
		stored = InterpretDocument(image).StoredFields()
	case "LIBRARYRULE":
		stored = InterpretLibraryRule(image).stored
	case "OUTPUT_QUEUE":
		queue := InterpretOutputQueue(image)
		if err := queue.ValidateIdentity(); err != nil {
			return Header{}, err
		}
		stored = queue.StoredFields()
	}
	return Header{table: table.Name, image: stored, oi: oi, version: version, versionCount: versionCount,
		approvedVersionMissing: approvedMissing}, nil
}

func int32FromValue(value rowstore.Value) (int32, error) {
	if number, ok := value.Int32(); ok {
		return number, nil
	}
	return 0, fmt.Errorf("expected non-NULL Int32 value, got %s", value.Kind())
}

func cloneRow(row rowstore.Row) rowstore.Row {
	clone := make(rowstore.Row, len(row))
	for name, value := range row {
		clone[name] = value
	}
	return clone
}
