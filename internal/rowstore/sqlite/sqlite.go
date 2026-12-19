// Package sqlite implements the RowStore adapter for converted SQLite copies.
package sqlite

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

var _ rowstore.ReadStore = (*sqlstore.Store)(nil)

// caseFold names the function this adapter folds searched text with. Every
// backend names its own fold in the adapter config, and the other two name the
// engine's: SQL Server `upper()` and Access `UCase()` fold non-ASCII letters as
// well as ASCII letters. SQLite `upper()` folds ASCII letters only, so the CLI
// registers a fold that does the same job and the same caller term answers one way.
const caseFold = "unicode_upper"

// caseFoldErr registers that function as this package initializes, which is the
// only moment that works: the driver attaches a registered function only to
// connections opened after the call, and this package cannot emit a search before
// its own initialization is done. The fold is deterministic, so SQLite folds
// the caller's term once instead of once per scanned row. caseFoldErr keeps a failed
// registration visible: the search that needs the fold refuses by that cause instead
// of failing once per query.
var caseFoldErr = sqlite.RegisterDeterministicScalarFunction(caseFold, 1, foldText)

// foldText upper-cases the text form of the value it is handed, which is what
// SQLite's own `upper()` does: a null stays null, and a name a copy stores as a
// blob or a number still answers a search for the bytes or digits it holds. A
// varchar name column holds text, so only the first two cases answer here; the
// rest cover a converted copy whose column carries no type affinity.
func foldText(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	if len(args) != 1 || args[0] == nil {
		return nil, nil
	}
	switch value := args[0].(type) {
	case string:
		return strings.ToUpper(value), nil
	case []byte:
		return strings.ToUpper(string(value)), nil
	}
	return strings.ToUpper(fmt.Sprint(args[0])), nil
}

func New(client *database.Client, schema *catalog.Catalog) (rowstore.ReadStore, error) {
	return newProjectedStore(client, schema)
}

// sqliteDateTimeStorageText retains source text only when the driver could lose
// timezone or beyond-nanosecond details while decoding a datetime.
func sqliteDateTimeStorageText(column string) string {
	text := "cast(" + column + " as text)"
	suffix := "substr(" + text + ", 20)"
	zone := "(substr(" + text + ", -1) in ('Z', 'z') or instr(" + suffix + ", '+') > 0 or instr(" + suffix + ", '-') > 0)"
	fraction := "(instr(" + text + ", '.') > 0 and length(substr(" + text + ", instr(" + text + ", '.') + 1)) > 9)"
	return "case when typeof(" + column + ") = 'text' and (" + zone + " or " + fraction + ") then " + text + " else '' end"
}

func encode(column catalog.Column, value rowstore.Value) (any, error) {
	if value.IsNull() {
		return nil, nil
	}
	switch column.Type.Kind {
	case catalog.TypeBool:
		state, _ := value.Bool()
		if state == rowstore.BoolTrue {
			return int64(1), nil
		}
		if state == rowstore.BoolFalse {
			return int64(0), nil
		}
		return nil, fmt.Errorf("invalid Bool state")
	case catalog.TypeByte:
		number, _ := value.Byte()
		return int64(number), nil
	case catalog.TypeInt16:
		number, _ := value.Int16()
		return int64(number), nil
	case catalog.TypeInt32:
		number, _ := value.Int32()
		return int64(number), nil
	case catalog.TypeReal:
		number, _ := value.Real()
		return number, nil
	case catalog.TypeDateTime:
		stamp, _ := value.DateTime()
		return stamp.String(), nil
	case catalog.TypeText:
		text, _ := value.Text()
		return text, nil
	case catalog.TypeMemo:
		text, _ := value.Memo()
		return text, nil
	case catalog.TypeBlob:
		data, _ := value.Blob()
		if data == nil {
			data = []byte{}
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
		value, err := integer(raw)
		if err != nil {
			return rowstore.Value{}, err
		}
		switch value {
		case 0:
			return rowstore.BoolValueWithStorage(rowstore.BoolFalse, value), nil
		case 1, -1:
			return rowstore.BoolValueWithStorage(rowstore.BoolTrue, value), nil
		default:
			return rowstore.Value{}, fmt.Errorf("invalid SQLite Bool value %d", value)
		}
	case catalog.TypeByte:
		value, err := integer(raw)
		if err != nil || value < 0 || value > math.MaxUint8 {
			return rowstore.Value{}, fmt.Errorf("SQLite Byte value is outside 0..255")
		}
		return rowstore.ByteValue(uint8(value)), nil
	case catalog.TypeInt16:
		value, err := integer(raw)
		if err != nil || value < math.MinInt16 || value > math.MaxInt16 {
			return rowstore.Value{}, fmt.Errorf("SQLite Int16 value is outside the signed 16-bit range")
		}
		return rowstore.Int16Value(int16(value)), nil
	case catalog.TypeInt32:
		value, err := integer(raw)
		if err != nil || value < math.MinInt32 || value > math.MaxInt32 {
			return rowstore.Value{}, fmt.Errorf("SQLite Int32 value is outside the signed 32-bit range")
		}
		return rowstore.Int32Value(int32(value)), nil
	case catalog.TypeReal:
		number, ok := sqlstore.Real(raw)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return rowstore.Value{}, fmt.Errorf("invalid SQLite Real value")
		}
		return rowstore.RealValue(number), nil
	case catalog.TypeDateTime:
		storageText := ""
		if selected, ok := raw.(sqlstore.SelectedValue); ok {
			storageText, _ = sqlstore.Text(selected.Extra)
			raw = selected.Value
			if raw == nil {
				return rowstore.Null(column.Type.Kind), nil
			}
		}
		stamp, ok := sqlstore.Calendar(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("invalid SQLite calendar value %T", raw)
		}
		if storageText == "" {
			storageText, _ = sqlstore.Text(raw)
		}
		if storageText != "" {
			return rowstore.DateTimeValueWithStorageText(stamp, storageText), nil
		}
		return rowstore.DateTimeValue(stamp), nil
	case catalog.TypeText, catalog.TypeMemo:
		if selected, ok := raw.(sqlstore.SelectedValue); ok {
			storageType, valid := selected.Extra.(string)
			if !valid {
				return rowstore.Value{}, fmt.Errorf("expected SQLite text storage discriminator, got %T", selected.Extra)
			}
			if storageType == "null" {
				return rowstore.Null(column.Type.Kind), nil
			}
			if storageType != "text" {
				return rowstore.Value{}, fmt.Errorf("expected SQLite TEXT storage, got %v", storageType)
			}
			raw = selected.Value
		}
		text, ok := sqlstore.Text(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("expected SQLite text, got %T", raw)
		}
		if column.Type.Kind == catalog.TypeText {
			return rowstore.TextValue(text), nil
		}
		return rowstore.MemoValue(text), nil
	case catalog.TypeBlob:
		selected, ok := raw.(sqlstore.SelectedValue)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("SQLite Blob discriminator has type %T", raw)
		}
		storageType, _ := selected.Extra.(string)
		if storageType == "null" {
			return rowstore.Null(catalog.TypeBlob), nil
		}
		data, ok := selected.Value.([]byte)
		if storageType == "blob" && (selected.Value == nil || (ok && data == nil)) {
			data = make([]byte, 0)
			ok = true
		}
		if !ok {
			return rowstore.Value{}, fmt.Errorf("SQLite Blob has type %T", selected.Value)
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
	return 0, fmt.Errorf("expected SQLite integer, got %T", value)
}

func classifyError(err error) rowstore.ErrorClass {
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code() & 0xff {
		case sqlite3.SQLITE_CONSTRAINT:
			return rowstore.ErrorConstraint
		case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
			return rowstore.ErrorTransient
		}
	}
	return rowstore.ErrorUnclassified
}
