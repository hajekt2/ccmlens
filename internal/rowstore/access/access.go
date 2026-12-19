// Package access implements the RowStore adapter for Access repositories.
// The ODBC adapter preserves zero-length Text and Memo values even when DAO
// reports AllowZeroLength=false; ACE stores those values through DAO and ODBC.
package access

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

const accessMinDateTimeYear = 1753

var _ rowstore.ReadStore = (*sqlstore.Store)(nil)

// NewProjectedReader creates a read-only adapter without changing the client's
// configured pool.
func NewProjectedReader(client *database.Client, schema *catalog.Catalog) (rowstore.ReadStore, error) {
	return newProjectedStore(client, schema)
}

func encode(column catalog.Column, value rowstore.Value) (any, error) {
	if value.IsNull() {
		return nil, nil
	}
	switch column.Type.Kind {
	case catalog.TypeBool:
		state, _ := value.Bool()
		if state == rowstore.BoolTrue {
			return int32(-1), nil
		}
		if state == rowstore.BoolFalse {
			return int32(0), nil
		}
		return nil, fmt.Errorf("Access Yes/No cannot be NULL")
	case catalog.TypeByte:
		number, _ := value.Byte()
		return number, nil
	case catalog.TypeInt16:
		number, _ := value.Int16()
		return number, nil
	case catalog.TypeInt32:
		number, _ := value.Int32()
		// The ODBC fork binds int64 endpoints as SQL_BIGINT. ACE rejects that
		// parameter type for Long Integer fields, so send only those endpoints
		// as decimal text and let the catalog-typed field coerce them to Int32.
		if int64(number) == math.MinInt32 || int64(number) == math.MaxInt32 {
			return strconv.FormatInt(int64(number), 10), nil
		}
		return number, nil
	case catalog.TypeReal:
		number, _ := value.Real()
		return number, nil
	case catalog.TypeDateTime:
		stamp, _ := value.DateTime()
		if stamp.Year < accessMinDateTimeYear || stamp.Year > 9999 {
			return nil, fmt.Errorf("Access ODBC DateTime year must be between %d and 9999", accessMinDateTimeYear)
		}
		if stamp.Nanosecond != 0 {
			return nil, fmt.Errorf("Access rowstore DateTime values must have whole seconds")
		}
		return time.Date(stamp.Year, stamp.Month, stamp.Day, stamp.Hour, stamp.Minute, stamp.Second, stamp.Nanosecond, time.UTC), nil
	case catalog.TypeText:
		text, _ := value.Text()
		return text, nil
	case catalog.TypeMemo:
		text, _ := value.Memo()
		return text, nil
	case catalog.TypeBlob:
		data, _ := value.Blob()
		if data == nil {
			data = make([]byte, 0)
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
			return rowstore.BoolValue(rowstore.BoolFalse), nil
		case 1, -1:
			return rowstore.BoolValue(rowstore.BoolTrue), nil
		default:
			return rowstore.Value{}, fmt.Errorf("invalid Access Yes/No value %d", value)
		}
	case catalog.TypeByte:
		value, err := integer(raw)
		if err != nil || value < 0 || value > math.MaxUint8 {
			return rowstore.Value{}, fmt.Errorf("Access Byte value is outside 0..255")
		}
		return rowstore.ByteValue(uint8(value)), nil
	case catalog.TypeInt16:
		value, err := integer(raw)
		if err != nil || value < math.MinInt16 || value > math.MaxInt16 {
			return rowstore.Value{}, fmt.Errorf("Access Int16 value is outside the signed 16-bit range")
		}
		return rowstore.Int16Value(int16(value)), nil
	case catalog.TypeInt32:
		value, err := integer(raw)
		if err != nil || value < math.MinInt32 || value > math.MaxInt32 {
			return rowstore.Value{}, fmt.Errorf("Access Int32 value is outside the signed 32-bit range")
		}
		return rowstore.Int32Value(int32(value)), nil
	case catalog.TypeReal:
		number, ok := sqlstore.Real(raw)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return rowstore.Value{}, fmt.Errorf("invalid Access Real value")
		}
		return rowstore.RealValue(number), nil
	case catalog.TypeDateTime:
		stamp, ok := sqlstore.Calendar(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("invalid Access calendar value %T", raw)
		}
		if presentation, ok := sqlstore.CalendarPresentation(raw); ok {
			return rowstore.DateTimeValue(stamp).WithDateTimeText(presentation), nil
		}
		return rowstore.DateTimeValue(stamp), nil
	case catalog.TypeText, catalog.TypeMemo:
		text, ok := sqlstore.Text(raw)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("expected Access text, got %T", raw)
		}
		if column.Type.Kind == catalog.TypeText {
			return rowstore.TextValue(text), nil
		}
		return rowstore.MemoValue(text), nil
	case catalog.TypeBlob:
		data, ok := raw.([]byte)
		if !ok {
			return rowstore.Value{}, fmt.Errorf("Access Blob has type %T", raw)
		}
		if data == nil {
			// The ODBC driver returns a non-NULL zero-length binary value as a
			// nil byte slice; SQL NULL arrives as a nil interface above.
			data = make([]byte, 0)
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
	if boolean, ok := value.(bool); ok {
		if boolean {
			return -1, nil
		}
		return 0, nil
	}
	return 0, fmt.Errorf("expected Access integer, got %T", value)
}

func validateValue(column catalog.Column, value rowstore.Value) error {
	if column.Type.Kind != catalog.TypeDateTime || value.IsNull() {
		return nil
	}
	stamp, ok := value.DateTime()
	if !ok {
		return fmt.Errorf("invalid Access DateTime value")
	}
	if stamp.Year < accessMinDateTimeYear || stamp.Year > 9999 {
		return fmt.Errorf("Access ODBC DateTime year must be between %d and 9999", accessMinDateTimeYear)
	}
	if stamp.Nanosecond != 0 {
		return fmt.Errorf("Access rowstore DateTime values must have whole seconds")
	}
	return nil
}

var sqlStatePattern = regexp.MustCompile(`\{([0-9A-Z]{5})\}`)

func classifyError(err error) rowstore.ErrorClass {
	if err == nil {
		return rowstore.ErrorUnclassified
	}
	if errors.Is(err, sql.ErrNoRows) {
		return rowstore.ErrorNotFound
	}
	message := strings.ToLower(err.Error())
	isLockError := strings.Contains(message, "currently locked by user") ||
		strings.Contains(message, "locked by another user") ||
		strings.Contains(message, "could not lock") ||
		strings.Contains(message, "file is already in use")
	for _, match := range sqlStatePattern.FindAllStringSubmatch(err.Error(), -1) {
		if strings.HasPrefix(match[1], "22") || strings.HasPrefix(match[1], "23") {
			return rowstore.ErrorConstraint
		}
		if isLockError && (match[1] == "40001" || match[1] == "HYT00" || match[1] == "HYT01" || match[1] == "HY000") {
			return rowstore.ErrorTransient
		}
	}
	if strings.Contains(message, "duplicate key") || strings.Contains(message, "duplicate value") ||
		strings.Contains(message, "cannot contain a null value") || strings.Contains(message, "cannot be null") ||
		strings.Contains(message, "required field") || strings.Contains(message, "you must enter a value in the") || strings.Contains(message, "zero-length") ||
		strings.Contains(message, "does not allow zero length") || strings.Contains(message, "constraint violation") {
		return rowstore.ErrorConstraint
	}
	if isLockError {
		return rowstore.ErrorTransient
	}
	return rowstore.ErrorUnclassified
}
