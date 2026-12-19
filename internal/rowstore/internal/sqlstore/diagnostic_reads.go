package sqlstore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.DiagnosticReader = (*Store)(nil)

// Check catalog identifiers without observing the physical schema or adding a
// metadata statement. Missing physical fields must retain driver diagnostics.
func (store *Store) diagnosticFields(name string, fields []string) error {
	table, err := store.table(name)
	if err != nil {
		return err
	}
	for _, field := range fields {
		if _, ok := table.Column(field); !ok {
			return fmt.Errorf("unsupported diagnostic field %s.%s", name, field)
		}
	}
	return nil
}

func (store *Store) VisitAssets(ctx context.Context, request rowstore.AssetRead, visit func(rowstore.Row) error) (uint64, error) {
	fields := strings.Fields("OI VERSION IMAGE_DATA CANDELETE RESOLUTION WIDTH HEIGHT DATA_TYPE")
	if request.Table == "LIBCOMP_THUMBNAIL" {
		fields = strings.Fields("OI VERSION THUMBNAIL NAME COMPTYPE VERSION_STATUS")
	} else if request.Table != "ORIGINAL_IMAGE" {
		return 0, fmt.Errorf("unsupported asset table %s", request.Table)
	}
	if visit == nil {
		return 0, fmt.Errorf("asset visitor is required")
	}
	if err := store.diagnosticFields(request.Table, fields[:3]); err != nil {
		return 0, err
	}
	query := fmt.Sprintf(`
select a.OI, a.VERSION, a.IMAGE_DATA, a.CANDELETE, a.RESOLUTION,
       a.WIDTH, a.HEIGHT, a.DATA_TYPE
from %s AS a`, store.config.TableName("ORIGINAL_IMAGE"))
	if request.Table == "LIBCOMP_THUMBNAIL" {
		if err := store.diagnosticFields("LIBRARYCOMPONENT", append([]string{"OI", "VERSION"}, fields[3:]...)); err != nil {
			return 0, err
		}
		query = fmt.Sprintf(`
select a.OI, a.VERSION, a.THUMBNAIL,
       l.NAME, l.COMPTYPE, l.VERSION_STATUS
from %s AS a
left join %s AS l on l.OI = a.OI and l.VERSION = a.VERSION`, store.config.TableName("LIBCOMP_THUMBNAIL"), store.config.TableName("LIBRARYCOMPONENT"))
	} else if err := store.diagnosticFields(request.Table, fields[3:]); err != nil {
		return 0, err
	}
	var args []any
	if request.Exact {
		query += "\nwhere a.OI = " + store.config.Parameter(1) + " and a.VERSION = " + store.config.Parameter(2)
		args = []any{request.OI, request.Version}
	} else {
		query += "\norder by a.OI, a.VERSION"
	}
	_, n, err := store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, raw: fields[3:], blobs: fields[2:3], first: request.Exact, required: true, visit: visit}, args...)
	return n, err
}

func (store *Store) ReadEncoding(ctx context.Context, table string, oi int64) ([]rowstore.Row, uint64, error) {
	fields, text, blobs := []string{"BASE_ENCODING_OI"}, []string(nil), []string(nil)
	query := "select BASE_ENCODING_OI from " + store.config.TableName("USER_ENCODING") + " where OI = " + store.config.Parameter(1) + " order by VERSION desc"
	switch table {
	case "USER_ENCODING":
		if err := store.diagnosticFields(table, []string{"OI", "VERSION"}); err != nil {
			return nil, 0, err
		}
	case "BASE_ENCODING":
		fields, text, blobs = strings.Fields("OI NAME CONVERTER_TYPE ENCODING_SOURCE"), []string{"NAME"}, []string{"ENCODING_SOURCE"}
		query = "select OI, NAME, CONVERTER_TYPE, ENCODING_SOURCE from " + store.config.TableName("BASE_ENCODING") + " where OI = " + store.config.Parameter(1)
	default:
		return nil, 0, fmt.Errorf("unsupported encoding table %s", table)
	}
	if err := store.diagnosticFields(table, fields); err != nil {
		return nil, 0, err
	}
	// Both reads stop after one row. Only USER_ENCODING returns Close errors.
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: text, blobs: blobs, first: true, required: true, requiredText: true, ignoreClose: table == "BASE_ENCODING"}, oi)
}

func (store *Store) VisitEvents(ctx context.Context, request rowstore.EventRead, visit func(rowstore.Row) error) (uint64, error) {
	fields := strings.Fields("OI PRODUCT PROGRAM PROGRAM_VERSION EVENT_TYPE EVENT_ID EVENT_ID_STATUS DESCRIPTION EVENT_TS_START EVENT_TS_END PRODUCT_USER WINDOWS_USER DETAIL_BYTES DETAILS")
	if visit == nil {
		return 0, fmt.Errorf("event visitor is required")
	}
	if err := store.diagnosticFields("EVENT_LOG", append(append([]string{}, fields[:12]...), "DETAILS")); err != nil {
		return 0, err
	}
	where := ""
	args := []any{}
	if request.OI != 0 {
		where = "\nwhere OI = " + store.config.Parameter(1)
		args = append(args, request.OI)
	}
	query := fmt.Sprintf(`select %sOI, PRODUCT, PROGRAM, PROGRAM_VERSION, EVENT_TYPE, EVENT_ID, EVENT_ID_STATUS, DESCRIPTION,
       EVENT_TS_START, EVENT_TS_END, PRODUCT_USER, WINDOWS_USER, %s, DETAILS
from %s%s
order by EVENT_TS_START desc, OI desc%s`, store.config.TopClause(request.Limit), store.dialect.ByteLength("DETAILS"), store.config.TableName("EVENT_LOG"), where, store.config.LimitSuffix(request.Limit))
	_, n, err := store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: strings.Fields("EVENT_ID DESCRIPTION EVENT_TS_START EVENT_TS_END PRODUCT_USER WINDOWS_USER"), nullable: fields[1:13], blobs: []string{"DETAILS"}, required: true, visit: visit}, args...)
	return n, err
}

func (store *Store) ReadPayloadProfile(ctx context.Context, table string) ([]rowstore.Row, uint64, error) {
	switch table {
	case "COMPONENT", "MESSAGE", "SECTION", "LIBRARYCOMPONENT":
	default:
		return nil, 0, fmt.Errorf("unsupported payload profile table %s", table)
	}
	if err := store.diagnosticFields(table, []string{"CONTENT"}); err != nil {
		return nil, 0, err
	}
	size := store.dialect.BytesOrZero("CONTENT")
	query := fmt.Sprintf(`
select count(*) as rows,
       sum(%s) as content_rows,
       sum(%s) as empty_content_rows,
       sum(%s) as total_bytes,
       max(%s) as max_bytes
from %s`, store.dialect.Present("CONTENT"), store.dialect.Empty("CONTENT"), size, size, store.config.TableName(table))
	fields := strings.Fields("rows content_rows empty_content_rows total_bytes max_bytes")
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: fields, first: true, ignoreClose: true})
}

func (store *Store) CountDiagnosticRows(ctx context.Context, table string) (int64, uint64, error) {
	// Physical enumeration includes unregistered tables. TableName quotes the
	// complete physical name; it is never a free-form predicate or expression.
	rows, n, err := store.scanLegacyScalarRows(ctx, "select count(*) from "+store.config.TableName(table), legacyScalarScan{fields: []string{"count"}, first: true, required: true, ignoreClose: true})
	if err != nil || len(rows) == 0 {
		return 0, n, err
	}
	value, err := strconv.ParseInt(rows[0]["count"].ReadText(), 10, 64)
	return value, n, err
}

func (store *Store) ReadDataFileFormat(ctx context.Context, oi, version int64) ([]rowstore.Row, uint64, error) {
	if err := store.diagnosticFields("EX_DATAFILE", []string{"OI", "VERSION", "FILEFORMAT"}); err != nil {
		return nil, 0, err
	}
	query := fmt.Sprintf("select %s from %s where OI = %s and VERSION = %s", store.config.QuoteIdentifier("FILEFORMAT"), store.config.TableName("EX_DATAFILE"), store.config.Parameter(1), store.config.Parameter(2))
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: []string{"FILEFORMAT"}, text: []string{"FILEFORMAT"}, first: true, ignoreClose: true}, oi, version)
}
