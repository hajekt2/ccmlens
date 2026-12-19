// Package sqlserver implements the read-only RowStore adapter for SQL Server.
package sqlserver

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	mssql "github.com/microsoft/go-mssqldb"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

const sqlServerParameterLimit = 2100

// go-mssqldb sends parameterized statements through sp_executesql, whose RPC
// reserves two parameters for the statement text and declarations.
const parameterLimit = sqlServerParameterLimit - 2

// exactCalendarMinimumCompatibility is the lowest database compatibility level
// at which SQL Server converts a stored DATETIME into datetime2(7) without
// losing its 1/300-second tick. Below it the conversion is not guaranteed, so
// exact calendar reads refuse instead of rounding.
const exactCalendarMinimumCompatibility = 130

var _ rowstore.ReadStore = (*sqlstore.Store)(nil)

// NewProjectedReader reads raw field projections at every compatibility level.
// Driver date spelling is preserved by ReadFieldsWhere; it does not claim
// exact DATETIME tick precision.
func NewProjectedReader(ctx context.Context, client *database.Client, schema *catalog.Catalog) (rowstore.ReadStore, error) {
	if err := validateClient(client); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store, err := newStore(client, schema, false)
	if err != nil {
		return nil, err
	}
	return projectedStore{ReadStore: store}, nil
}

func validateClient(client *database.Client) error {
	if client == nil || client.Dialect() != "sqlserver" || (client.Driver() != "sqlserver" && client.Driver() != "odbc") {
		return fmt.Errorf("SQL Server rowstore requires a SQL Server database client")
	}
	return nil
}

func newStore(client *database.Client, schema *catalog.Catalog, exactDateTime bool) (*sqlstore.Store, error) {
	return sqlstore.New(client, schema, storeConfig(client, schema, exactDateTime))
}

func datetimeCompatibilityLevel(ctx context.Context, client *database.Client) (int, error) {
	rows, err := client.QueryRows(ctx, "select compatibility_level from sys.databases where name = DB_NAME()")
	if err != nil {
		return 0, fmt.Errorf("read SQL Server database compatibility level: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, fmt.Errorf("read SQL Server database compatibility level: %w", err)
		}
		return 0, fmt.Errorf("SQL Server did not report a database compatibility level")
	}
	var level int
	if err := rows.Scan(&level); err != nil {
		return 0, fmt.Errorf("read SQL Server database compatibility level: %w", err)
	}
	return level, rows.Err()
}

func encode(column catalog.Column, value rowstore.Value) (any, error) {
	if value.IsNull() {
		return nil, nil
	}
	switch column.Type.Kind {
	case catalog.TypeBool:
		state, ok := value.Bool()
		if !ok {
			return nil, fmt.Errorf("invalid Bool value")
		}
		return state == rowstore.BoolTrue, nil
	case catalog.TypeByte:
		number, ok := value.Byte()
		if !ok {
			return nil, fmt.Errorf("invalid Byte value")
		}
		return number, nil
	case catalog.TypeInt16:
		number, ok := value.Int16()
		if !ok {
			return nil, fmt.Errorf("invalid Int16 value")
		}
		return number, nil
	case catalog.TypeInt32:
		number, ok := value.Int32()
		if !ok {
			return nil, fmt.Errorf("invalid Int32 value")
		}
		return number, nil
	case catalog.TypeReal:
		number, ok := value.Real()
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, fmt.Errorf("invalid Real value")
		}
		return number, nil
	case catalog.TypeDateTime:
		stamp, ok := value.DateTime()
		if !ok {
			return nil, fmt.Errorf("invalid DateTime value")
		}
		return time.Date(stamp.Year, stamp.Month, stamp.Day, stamp.Hour, stamp.Minute,
			stamp.Second, stamp.Nanosecond, time.UTC), nil
	case catalog.TypeText:
		text, ok := value.Text()
		if !ok {
			return nil, fmt.Errorf("invalid Text value")
		}
		return text, nil
	case catalog.TypeMemo:
		text, ok := value.Memo()
		if !ok {
			return nil, fmt.Errorf("invalid Memo value")
		}
		return text, nil
	case catalog.TypeBlob:
		data, ok := value.Blob()
		if !ok {
			return nil, fmt.Errorf("invalid Blob value")
		}
		return data, nil
	default:
		return nil, fmt.Errorf("unsupported catalog type %q", column.Type.Kind)
	}
}

func decode(column catalog.Column, raw any) (rowstore.Value, error) {
	if raw == nil {
		return rowstore.Null(column.Type.Kind), nil
	}
	switch column.Type.Kind {
	case catalog.TypeBool:
		switch value := raw.(type) {
		case bool:
			if value {
				return rowstore.BoolValue(rowstore.BoolTrue), nil
			}
			return rowstore.BoolValue(rowstore.BoolFalse), nil
		default:
			number, err := integer(raw)
			if err != nil {
				return rowstore.Value{}, err
			}
			switch number {
			case 0:
				return rowstore.BoolValue(rowstore.BoolFalse), nil
			case 1:
				return rowstore.BoolValue(rowstore.BoolTrue), nil
			default:
				return rowstore.Value{}, fmt.Errorf("invalid SQL Server bit value %d", number)
			}
		}
	case catalog.TypeByte:
		number, err := integer(raw)
		if err != nil || number < 0 || number > math.MaxUint8 {
			return rowstore.Value{}, fmt.Errorf("SQL Server Byte value is outside 0..255")
		}
		return rowstore.ByteValue(uint8(number)), nil
	case catalog.TypeInt16:
		number, err := integer(raw)
		if err != nil || number < math.MinInt16 || number > math.MaxInt16 {
			return rowstore.Value{}, fmt.Errorf("SQL Server Int16 value is outside the signed 16-bit range")
		}
		return rowstore.Int16Value(int16(number)), nil
	case catalog.TypeInt32:
		number, err := integer(raw)
		if err != nil || number < math.MinInt32 || number > math.MaxInt32 {
			return rowstore.Value{}, fmt.Errorf("SQL Server Int32 value is outside the signed 32-bit range")
		}
		return rowstore.Int32Value(int32(number)), nil
	case catalog.TypeReal:
		number, ok := sqlstore.Real(raw)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return rowstore.Value{}, fmt.Errorf("invalid SQL Server Real value")
		}
		return rowstore.RealValue(number), nil
	case catalog.TypeDateTime:
		stamp, ok := sqlstore.Calendar(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("invalid SQL Server calendar value %T", raw)
		}
		return rowstore.DateTimeValue(stamp), nil
	case catalog.TypeText, catalog.TypeMemo:
		text, ok := sqlstore.Text(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("expected SQL Server text, got %T", raw)
		}
		if column.Type.Kind == catalog.TypeText {
			return rowstore.TextValue(text), nil
		}
		return rowstore.MemoValue(text), nil
	case catalog.TypeBlob:
		data, ok := raw.([]byte)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("expected SQL Server binary, got %T", raw)
		}
		return rowstore.BlobValue(data), nil
	default:
		return rowstore.Value{}, fmt.Errorf("unsupported catalog type %q", column.Type.Kind)
	}
}

func integer(value any) (int64, error) {
	if number, ok := sqlstore.Integer(value); ok {
		return number, nil
	}
	return 0, fmt.Errorf("expected SQL Server integer, got %T", value)
}

func classifyError(err error) rowstore.ErrorClass {
	if err == nil {
		return rowstore.ErrorUnclassified
	}
	if database.IsSQLServerMissingTable(err) {
		return rowstore.ErrorNotFound
	}
	var diagnostic mssql.Error
	if !errors.As(err, &diagnostic) {
		var pointer *mssql.Error
		if !errors.As(err, &pointer) || pointer == nil {
			return rowstore.ErrorUnclassified
		}
		diagnostic = *pointer
	}
	switch diagnostic.Number {
	case 1205, 1222:
		return rowstore.ErrorTransient
	case 515, 547, 2601, 2627, 8115:
		return rowstore.ErrorConstraint
	default:
		return rowstore.ErrorUnclassified
	}
}
