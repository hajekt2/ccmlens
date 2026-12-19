package rowstore

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

// BoolState preserves SQL's nullable bit semantics without exposing Access's
// -1 encoding or SQLite's integer representation to callers.
type BoolState uint8

const (
	BoolNull BoolState = iota
	BoolFalse
	BoolTrue
)

// CalendarDateTime stores calendar fields without a location or offset.
type CalendarDateTime struct {
	Year       int
	Month      time.Month
	Day        int
	Hour       int
	Minute     int
	Second     int
	Nanosecond int
}

func DateTimeFromTime(value time.Time) CalendarDateTime {
	return CalendarDateTime{
		Year: value.Year(), Month: value.Month(), Day: value.Day(),
		Hour: value.Hour(), Minute: value.Minute(), Second: value.Second(),
		Nanosecond: value.Nanosecond(),
	}
}

func (value CalendarDateTime) Validate() error {
	if value.Year < 1 || value.Year > 9999 || value.Month < time.January || value.Month > time.December ||
		value.Hour < 0 || value.Hour > 23 || value.Minute < 0 || value.Minute > 59 ||
		value.Second < 0 || value.Second > 59 || value.Nanosecond < 0 || value.Nanosecond >= 1e9 {
		return fmt.Errorf("invalid calendar date-time")
	}
	stamp := time.Date(value.Year, value.Month, value.Day, value.Hour, value.Minute, value.Second, value.Nanosecond, time.UTC)
	if stamp.Year() != value.Year || stamp.Month() != value.Month || stamp.Day() != value.Day {
		return fmt.Errorf("invalid calendar date-time")
	}
	return nil
}

func (value CalendarDateTime) String() string {
	return time.Date(value.Year, value.Month, value.Day, value.Hour, value.Minute, value.Second, value.Nanosecond, time.UTC).
		Format("2006-01-02T15:04:05.999999999")
}

// Value carries its logical kind and one kind-specific Go value. Its fields
// are private so an int64, an Access Boolean, or a byte slice cannot be
// mistaken for a different catalog kind.
type Value struct {
	kind                catalog.TypeKind
	null                bool
	value               any
	boolStorageValue    int64
	hasBoolStorageValue bool
	// dateTimeText preserves driver spelling for read views only. It is not
	// part of logical equality or stored value identity.
	dateTimeText *string
	// readText keeps the driver scalar presentation on projected reads only. It
	// is excluded from logical equality and stored value identity.
	readText *string
}

func Null(kind catalog.TypeKind) Value { return Value{kind: kind, null: true} }

func BoolValue(value BoolState) Value {
	if value == BoolNull {
		return Null(catalog.TypeBool)
	}
	return Value{kind: catalog.TypeBool, value: value}
}

// BoolText is the published spelling of a catalog bit column. A bit is a
// logical boolean, so every backend publishes true or false and NULL stays
// absent; a driver's own storage spelling (SQLite's INTEGER 1/0 against a
// native bool) is not part of a read view.
func BoolText(state BoolState) string {
	switch state {
	case BoolTrue:
		return "true"
	case BoolFalse:
		return "false"
	default:
		return ""
	}
}

// BitState reads the logical state a scanned value states for a catalog bit.
// Access stores true as -1, SQL Server as 1, and a SQLite conversion as 1: those
// are the same boolean, so every backend shares one domain. A value outside the
// domain reports no state, and the caller keeps whatever the driver returned.
func BitState(raw any) (BoolState, bool) {
	switch value := raw.(type) {
	case bool:
		if value {
			return BoolTrue, true
		}
		return BoolFalse, true
	case int64:
		return bitStateFromInteger(value)
	case int32:
		return bitStateFromInteger(int64(value))
	case int16:
		return bitStateFromInteger(int64(value))
	case int8:
		return bitStateFromInteger(int64(value))
	case int:
		return bitStateFromInteger(int64(value))
	case uint8:
		return bitStateFromInteger(int64(value))
	case uint16:
		return bitStateFromInteger(int64(value))
	case uint32:
		return bitStateFromInteger(int64(value))
	case uint64:
		return bitStateFromUnsigned(value)
	case uint:
		return bitStateFromUnsigned(uint64(value))
	case float32:
		if value == 0 || value == 1 {
			return bitStateFromInteger(int64(value))
		}
	case float64:
		if value == 0 || value == 1 {
			return bitStateFromInteger(int64(value))
		}
	case []byte:
		if value == nil {
			return BoolNull, false
		}
		return bitStateFromText(string(value))
	case string:
		return bitStateFromText(value)
	}
	return BoolNull, false
}

// bitStateFromUnsigned refuses a value above the signed range before the
// conversion, which would otherwise wrap it to a small negative number.
func bitStateFromUnsigned(value uint64) (BoolState, bool) {
	if value > math.MaxInt64 {
		return BoolNull, false
	}
	return bitStateFromInteger(int64(value))
}

func bitStateFromInteger(value int64) (BoolState, bool) {
	switch value {
	case 0:
		return BoolFalse, true
	case 1, -1:
		return BoolTrue, true
	}
	return BoolNull, false
}

func bitStateFromText(text string) (BoolState, bool) {
	trimmed := strings.TrimSpace(text)
	switch strings.ToLower(trimmed) {
	case "0", "false":
		return BoolFalse, true
	case "1", "-1", "true":
		return BoolTrue, true
	}
	// A text transport may carry the integer code with padding, as ODBC does.
	if number, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return bitStateFromInteger(number)
	}
	return BoolNull, false
}

// BoolValueWithStorage keeps the adapter's original scalar for public previews
// while comparisons use the logical Boolean state.
func BoolValueWithStorage(value BoolState, storage int64) Value {
	result := BoolValue(value)
	if result.null {
		return result
	}
	result.boolStorageValue = storage
	result.hasBoolStorageValue = true
	return result
}

func (value Value) BoolStorageValue() (int64, bool) {
	if value.kind != catalog.TypeBool || value.null || !value.hasBoolStorageValue {
		return 0, false
	}
	return value.boolStorageValue, true
}

func ByteValue(value uint8) Value   { return Value{kind: catalog.TypeByte, value: int64(value)} }
func Int16Value(value int16) Value  { return Value{kind: catalog.TypeInt16, value: int64(value)} }
func Int32Value(value int32) Value  { return Value{kind: catalog.TypeInt32, value: int64(value)} }
func RealValue(value float64) Value { return Value{kind: catalog.TypeReal, value: value} }
func DateTimeValue(value CalendarDateTime) Value {
	return Value{kind: catalog.TypeDateTime, value: value}
}

// WithDateTimeText retains the source spelling of a decoded date-time for read
// views that publish the driver spelling.
func (value Value) WithDateTimeText(text string) Value {
	if value.kind == catalog.TypeDateTime && !value.null {
		value.dateTimeText = &text
	}
	return value
}

// DateTimeText returns the preserved driver spelling, if available. Callers
// that need the logical instant must use DateTime instead; this text does not
// affect the logical value.
func (value Value) DateTimeText() (string, bool) {
	if value.dateTimeText == nil {
		return "", false
	}
	return *value.dateTimeText, true
}

// WithReadText retains a projected scalar's display text. It does not change
// its logical value and is display text only.
func (value Value) WithReadText(text string) Value {
	value.readText = &text
	return value
}

// ReadText returns source presentation retained by ReadFieldsWhere. Unlike
// DateTimeText, dates use the object view's wall-clock format when the driver
// returns time.Time. NULL and whitespace-only columns display as empty.
func (value Value) ReadText() string {
	if value.readText == nil {
		return ""
	}
	return *value.readText
}

// DateTimeValueWithStorageText preserves the source spelling for displays that
// must match a database-native preview. Equality and stored values still use the
// timezone-free calendar value.
func DateTimeValueWithStorageText(value CalendarDateTime, storageText string) Value {
	result := DateTimeValue(value)
	if storageText != "" {
		result = result.WithDateTimeText(storageText)
	}
	return result
}
func TextValue(value string) Value { return Value{kind: catalog.TypeText, value: value} }
func MemoValue(value string) Value { return Value{kind: catalog.TypeMemo, value: value} }
func BlobValue(value []byte) Value {
	return Value{kind: catalog.TypeBlob, value: cloneBlob(value)}
}

func (value Value) Kind() catalog.TypeKind { return value.kind }
func (value Value) IsNull() bool           { return value.null }

func (value Value) Bool() (BoolState, bool) {
	if value.kind != catalog.TypeBool {
		return BoolNull, false
	}
	if value.null {
		return BoolNull, true
	}
	state, ok := value.value.(BoolState)
	if !ok || (state != BoolFalse && state != BoolTrue) {
		return BoolNull, false
	}
	return state, true
}

func (value Value) Byte() (uint8, bool) {
	number, ok := typedValue[int64](value, catalog.TypeByte)
	if !ok || number < 0 || number > math.MaxUint8 {
		return 0, false
	}
	return uint8(number), true
}
func (value Value) Int16() (int16, bool) {
	number, ok := typedValue[int64](value, catalog.TypeInt16)
	if !ok || number < math.MinInt16 || number > math.MaxInt16 {
		return 0, false
	}
	return int16(number), true
}
func (value Value) Int32() (int32, bool) {
	number, ok := typedValue[int64](value, catalog.TypeInt32)
	if !ok || number < math.MinInt32 || number > math.MaxInt32 {
		return 0, false
	}
	return int32(number), true
}
func (value Value) Real() (float64, bool) { return typedValue[float64](value, catalog.TypeReal) }
func (value Value) DateTime() (CalendarDateTime, bool) {
	return typedValue[CalendarDateTime](value, catalog.TypeDateTime)
}

// OriginalDateTimeStorageText reports the exact SQLite text spelling retained
// by a decoder, if the value came from text storage.
func (value Value) OriginalDateTimeStorageText() (string, bool) {
	text, present := value.DateTimeText()
	if value.kind != catalog.TypeDateTime || value.null || !present || text == "" {
		return "", false
	}
	return text, true
}
func (value Value) Text() (string, bool) { return typedValue[string](value, catalog.TypeText) }
func (value Value) Memo() (string, bool) { return typedValue[string](value, catalog.TypeMemo) }
func (value Value) Blob() ([]byte, bool) {
	data, ok := typedValue[[]byte](value, catalog.TypeBlob)
	return cloneBlob(data), ok
}

func cloneBlob(data []byte) []byte {
	if data == nil {
		return nil
	}
	cloned := make([]byte, len(data))
	copy(cloned, data)
	return cloned
}

func typedValue[T any](value Value, kind catalog.TypeKind) (T, bool) {
	var zero T
	if value.kind != kind || value.null {
		return zero, false
	}
	result, ok := value.value.(T)
	return result, ok
}

// Equal compares logical values, including explicit NULL and byte-for-byte
// blobs. It deliberately does not apply database-specific coercions.
func (value Value) Equal(other Value) bool {
	if value.kind != other.kind || value.null != other.null {
		return false
	}
	if value.null {
		return true
	}
	if left, ok := value.value.([]byte); ok {
		right, ok := other.value.([]byte)
		return ok && bytes.Equal(left, right)
	}
	return value.value == other.value
}

func (value Value) validateRepresentation() error {
	if value.kind == catalog.TypeUnknown || value.kind == "" {
		return fmt.Errorf("value has an unknown logical kind")
	}
	if value.null {
		if value.value != nil {
			return fmt.Errorf("NULL %s value also carries data", value.kind)
		}
		return nil
	}
	switch value.kind {
	case catalog.TypeBool:
		state, ok := value.value.(BoolState)
		if !ok || (state != BoolFalse && state != BoolTrue) {
			return fmt.Errorf("invalid Bool representation")
		}
		if value.hasBoolStorageValue {
			if state == BoolFalse && value.boolStorageValue != 0 || state == BoolTrue && value.boolStorageValue != 1 && value.boolStorageValue != -1 {
				return fmt.Errorf("invalid Bool storage representation")
			}
		}
	case catalog.TypeByte:
		number, ok := value.value.(int64)
		if !ok || number < 0 || number > math.MaxUint8 {
			return fmt.Errorf("invalid Byte representation")
		}
	case catalog.TypeInt16:
		number, ok := value.value.(int64)
		if !ok || number < math.MinInt16 || number > math.MaxInt16 {
			return fmt.Errorf("invalid Int16 representation")
		}
	case catalog.TypeInt32:
		number, ok := value.value.(int64)
		if !ok || number < math.MinInt32 || number > math.MaxInt32 {
			return fmt.Errorf("invalid Int32 representation")
		}
	case catalog.TypeReal:
		number, ok := value.value.(float64)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("invalid Real representation")
		}
	case catalog.TypeDateTime:
		stamp, ok := value.value.(CalendarDateTime)
		if !ok {
			return fmt.Errorf("invalid DateTime representation")
		}
		if err := stamp.Validate(); err != nil {
			return err
		}
	case catalog.TypeText, catalog.TypeMemo:
		if _, ok := value.value.(string); !ok {
			return fmt.Errorf("invalid %s representation", value.kind)
		}
	case catalog.TypeBlob:
		if _, ok := value.value.([]byte); !ok {
			return fmt.Errorf("invalid Blob representation")
		}
	default:
		return fmt.Errorf("unsupported logical kind %q", value.kind)
	}
	return nil
}
