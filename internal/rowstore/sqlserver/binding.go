package sqlserver

import (
	"fmt"
	"math"
	"time"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// datetimeMinimumYear is the first year a DATETIME stores. The native driver
// clamps an earlier date to 1753-01-01 without telling the caller, so the
// binding has to refuse it first.
const datetimeMinimumYear = 1753

// valueBinder binds a filter operand to the parameter type its SQL Server
// column takes. Over the native driver a DATETIME operand travels as a native
// DATETIME parameter; over ODBC it is refused. Every other kind keeps the
// plain encoding.
type valueBinder struct {
	observed  func() *catalog.SQLServerCatalog
	transport string
}

// encodePredicate binds a calendar value with the DATETIME parameter;
// everything else keeps the ordinary encoding.
func (binder valueBinder) encodePredicate(column catalog.Column, value rowstore.Value) (any, error) {
	if value.IsNull() || column.Type.Kind != catalog.TypeDateTime {
		return encode(column, value)
	}
	stamp, ok := value.DateTime()
	if !ok {
		return nil, fmt.Errorf("invalid DateTime value")
	}
	return binder.dateTimeParameter(stamp)
}

// dateTimeParameter binds a calendar value as a native DATETIME parameter. A
// plain time.Time would travel as datetimeoffset(7). The value has to sit on
// the DATETIME grid exactly as the exact reader spells it (datetime2(7), 100 ns
// units), because the driver rounds to the nearest 1/300 s and clamps out of
// range dates, and a predicate compares the bound value for equality.
func (binder valueBinder) dateTimeParameter(stamp rowstore.CalendarDateTime) (any, error) {
	if binder.transport != "sqlserver" {
		return nil, fmt.Errorf("DATETIME binding over the %s driver is not supported; only the native driver binds it", binder.transport)
	}
	if err := stamp.Validate(); err != nil {
		return nil, err
	}
	if stamp.Year < datetimeMinimumYear {
		return nil, fmt.Errorf("year %d is before the first DATETIME year %d", stamp.Year, datetimeMinimumYear)
	}
	if _, ok := datetimeTick(stamp.Nanosecond); !ok {
		return nil, fmt.Errorf("nanosecond %d is not on the DATETIME 1/300-second grid", stamp.Nanosecond)
	}
	return database.SQLServerDateTimeParameter(time.Date(stamp.Year, stamp.Month, stamp.Day,
		stamp.Hour, stamp.Minute, stamp.Second, stamp.Nanosecond, time.UTC)), nil
}

// datetimeTick returns the tick within a second that a nanosecond value names,
// and whether the value is exactly that tick's reader spelling. The tick uses
// the native driver's own rounding; the spelling is the tick's fraction of a
// second, rounded to 100 ns, as a DATETIME converts to datetime2(7).
func datetimeTick(nanosecond int) (int, bool) {
	tick := int(math.Round(float64(nanosecond) * 3 / 1e7))
	// A nanosecond that rounds up to tick 300 (the next second) is never a
	// spelling: tick 300 would be a full second.
	return tick, datetimeTickNanoseconds(tick) == nanosecond
}

// datetimeTickNanoseconds is tick/300 of a second in nanoseconds, rounded half
// up to 100 ns.
func datetimeTickNanoseconds(tick int) int {
	return (2*tick*100000 + 3) / 6 * 100
}
