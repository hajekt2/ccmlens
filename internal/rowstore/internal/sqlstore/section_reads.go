package sqlstore

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReadSectionRelationProjection keeps the reader's pooled, single-statement
// relation transport.
func (store *Store) ReadSectionRelationProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	if table != "SECTION_X_SECTION" && table != "SECTION_X_PARA" && table != "DOCUMENT_X_SECTION" {
		return nil, 0, fmt.Errorf("unsupported SECTION relation %s", table)
	}
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, table, projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

// ReadSectionProjection retains the scalar driver spelling and raw CONTENT
// bytes. A summary replaces CONTENT transport, not its stored value.
func (store *Store) ReadSectionProjection(ctx context.Context, projection rowstore.Projection, summary bool) ([]rowstore.Row, uint64, error) {
	table, err := store.table("SECTION")
	if err != nil {
		return nil, 0, err
	}
	if projection.Limit < 0 || (projection.Limit == 0 && len(projection.Predicate) == 0 && len(projection.Any) == 0 && projection.Greatest == nil) {
		return nil, 0, fmt.Errorf("SECTION projection requires a bound or identity filter")
	}
	quote := store.config.QuoteIdentifier
	fields := append([]string(nil), projection.Fields...)
	selects := make([]string, 0, len(fields)+2)
	seen := map[string]bool{}
	for _, field := range fields {
		if _, ok := table.Column(field); !ok || seen[field] {
			return nil, 0, fmt.Errorf("invalid SECTION field %s", field)
		}
		seen[field] = true
		selects = append(selects, "d."+quote(field))
	}
	if summary {
		if seen["CONTENT"] {
			return nil, 0, fmt.Errorf("SECTION summary cannot also transfer CONTENT")
		}
		content := "d." + quote("CONTENT")
		present := store.dialect.Present(content)
		length, contentBytes := store.dialect.ContentBytes(content)
		if !contentBytes {
			// Keep the byte-length expression on the backends that can report
			// the count, where a NULL payload stays NULL.
			length = store.dialect.ByteLength(content)
		}
		selects = append(selects, present, length)
		fields = append(fields, rowstore.SectionContentPresent, rowstore.SectionContentBytes)
	}
	if len(selects) == 0 {
		return nil, 0, fmt.Errorf("SECTION projection requires fields")
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhereQualified(table, projection.Predicate, 0, "d.")
	if err != nil {
		return nil, 0, err
	}
	extra, extraArgs, err := view.projectionWhere(table, projection, len(args))
	if err != nil {
		return nil, 0, err
	}
	if extra != "" {
		if where != "" {
			where += " and "
		}
		where += extra
	}
	args = append(args, extraArgs...)
	query := "select " + store.config.TopClause(projection.Limit) + strings.Join(selects, ",") + " from " + store.config.TableName(table.Name) + " d"
	if where != "" {
		query += " where " + where
	}
	var order []string
	for _, term := range projection.Order {
		if _, ok := table.Column(term.Column); !ok {
			return nil, 0, fmt.Errorf("invalid SECTION order %s", term.Column)
		}
		field := "d." + quote(term.Column)
		if term.Descending {
			field += " desc"
		}
		order = append(order, field)
	}
	if len(order) != 0 {
		query += " order by " + strings.Join(order, ",")
	}
	query += store.config.LimitSuffix(projection.Limit)
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []rowstore.Row
	for rows.Next() {
		raw, targets := make([]any, len(fields)), make([]any, len(fields))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, 1, err
		}
		row := rowstore.Row{}
		for i, field := range fields {
			if field == rowstore.SectionContentBytes {
				// ContentBytes projects the payload when the backend cannot
				// report its byte count, so count those bytes here. A NULL
				// payload is zero bytes, as BytesOrZero reports.
				switch body := raw[i].(type) {
				case []byte:
					row[field] = rowstore.TextValue(strconv.Itoa(len(body)))
					continue
				case nil:
					row[field] = rowstore.TextValue("0")
					continue
				}
			}
			if field == "CONTENT" {
				row[field] = rowstore.Null(catalog.TypeBlob)
				if raw[i] != nil {
					var body []byte
					switch value := raw[i].(type) {
					case []byte:
						body = value
					case string:
						body = []byte(value)
					default:
						return nil, 1, fmt.Errorf("SECTION CONTENT is not binary")
					}
					row[field] = rowstore.BlobValue(body)
				}
				continue
			}
			row[field] = rowstore.Null(catalog.TypeText)
			if scanned, valid, err := ColumnText(raw[i]); err != nil {
				return nil, 1, err
			} else if valid {
				row[field] = rowstore.TextValue(scanned)
				if stamp, ok := raw[i].(time.Time); ok {
					// The text field is already the stored wall clock; the
					// row-map view keeps the space-separated spelling as well.
					row[field] = row[field].WithReadText(stamp.Format("2006-01-02 15:04:05"))
				}
			}
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	if err := rows.Close(); err != nil {
		return nil, 1, err
	}
	return result, 1, nil
}
