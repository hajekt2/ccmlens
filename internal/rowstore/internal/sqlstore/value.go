package sqlstore

import (
	"database/sql"
	"time"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Integer converts database integer values without imposing a backend's error text.
func Integer(value any) (int64, bool) {
	switch number := value.(type) {
	case int64:
		return number, true
	case int32:
		return int64(number), true
	case int16:
		return int64(number), true
	case int8:
		return int64(number), true
	case int:
		return int64(number), true
	case uint8:
		return int64(number), true
	default:
		return 0, false
	}
}

// Real converts the numeric driver types used for catalog Real columns.
func Real(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int64:
		return float64(number), true
	case int32:
		return float64(number), true
	default:
		return 0, false
	}
}

// Text converts the string and byte-slice values returned by the SQL drivers.
func Text(value any) (string, bool) {
	switch text := value.(type) {
	case string:
		return text, true
	case []byte:
		return string(text), true
	default:
		return "", false
	}
}

var dateLayouts = [...]string{
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// Calendar converts driver date values to timezone-free calendar fields.
func Calendar(value any) (rowstore.CalendarDateTime, bool) {
	switch stamp := value.(type) {
	case time.Time:
		return rowstore.DateTimeFromTime(stamp), true
	case string:
		for _, layout := range dateLayouts {
			if parsed, err := time.Parse(layout, stamp); err == nil {
				return rowstore.DateTimeFromTime(parsed), true
			}
		}
	case []byte:
		return Calendar(string(stamp))
	}
	return rowstore.CalendarDateTime{}, false
}

// CalendarPresentation returns the source text a preview exposes for a driver
// date value. It is output formatting, not timezone semantics.
//
// A repository date column has no zone, so the digits are the value and the
// driver's location must not reach them: the same stored wall clock arrives as
// a UTC time from the SQLite driver and as a local time from the Access driver,
// and formatting the driver's instant appends whichever offset that host reads.
// Render the calendar fields instead. This is where a scanned driver date takes
// the calendar branch for published read text, not the only place a date
// becomes published text: designmodel.scalarReadText renders a decoded value's
// calendar on its own, and internal/database keeps its own spellings for the
// lifecycle view and the diagnostic query.
func CalendarPresentation(value any) (string, bool) {
	switch stamp := value.(type) {
	case string:
		return stamp, true
	case []byte:
		return string(stamp), true
	case time.Time:
		return rowstore.DateTimeFromTime(stamp).String(), true
	default:
		return "", false
	}
}

// ColumnText scans one driver value into the text a repository read publishes,
// preserving NULL versus empty and never inventing a default. A date column
// publishes its calendar through CalendarPresentation so the text keeps the
// stored wall clock and no reading host's offset.
func ColumnText(value any) (text string, valid bool, err error) {
	if _, isDate := value.(time.Time); isDate {
		presentation, ok := CalendarPresentation(value)
		return presentation, ok, nil
	}
	var scanned sql.NullString
	if err := scanned.Scan(value); err != nil {
		return "", false, err
	}
	return scanned.String, scanned.Valid, nil
}
