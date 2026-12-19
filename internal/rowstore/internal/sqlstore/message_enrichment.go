package sqlstore

import (
	"context"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var messageFrameFields = []string{
	"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "LANGUAGE_OI", "REFNAME", "MESSAGETYPE_OI", "NAMEDFLOW_OI", "TEMPLATE_OI",
	"CANBETEXT", "CANBEGRAPHIC", "CANBETABLEFLOW", "CANBETOC", "ISPLACEHOLDER", "CANSPLIT", "ALLOWSMALLER", "ISATEASER", "FLOWCONTROL", "MULTIPLEMESSAGES", "ORIENTATION", "SPACEUSE", "CONTENTTYPE", "FLOWAROUND", "FOOTNOTETYPE", "RELTOABOVE", "YRELPOSTN", "AUTOHIDE", "HIDEMARGIN", "MINAFTEROVERLAP", "FRAMECOLOR", "FRAMEWEIGHT", "FRAMELINE", "FRAMEOFFSET", "FRAMESTYLE", "PAPERTYPE_OI", "NUMTEXTCOLS", "GUTTERWIDTH", "E_LOCKED", "ALLOW_BLEED", "BLEED_TOP", "BLEED_BOTTOM", "BLEED_LEFT", "BLEED_RIGHT", "RECT_LEFT", "RECT_TOP", "RECT_RIGHT", "RECT_BOTTOM", "IN_AVAILABLE_OBJS", "MULTIMESSAGETYPE", "MULTIMESSAGECOUNT", "UUID", "ENABLE_CONT_AUTH", "RESTRICT_EDITING",
}

// Outside Access one joined read covers the names, including latest language,
// template and paper-type names. Access keeps its bounded reference-name reads.
// Both shapes require the exact MESSAGE owner VERSION and OWNER_TN=21.
func (store *Store) ReadMessageFrames(ctx context.Context, owners []rowstore.Predicate) ([]rowstore.Row, bool, uint64, error) {
	if len(owners) == 0 {
		return nil, false, 0, nil
	}
	table, err := store.table("PAGEFRAME")
	if err != nil {
		return nil, false, 0, err
	}
	view := transaction{store: store}
	projection := rowstore.Projection{Any: owners}
	where, args, err := view.projectionWhere(table, projection, 0)
	if err != nil {
		return nil, false, 0, err
	}
	joined := !store.dialect.IsAccess()
	q := store.config.QuoteIdentifier
	fields := append([]string(nil), messageFrameFields...)
	var selects []string
	for _, field := range fields {
		selects = append(selects, "d."+q(field))
	}
	from := store.config.TableName("PAGEFRAME") + " d"
	order := "d.OWNER_OI,d.OWNER_VERSION,d.LANGUAGE_OI,d.SEQ_NUM"
	if joined {
		// These versionless and versioned joins are deliberate latest-only enrichment,
		// independent of the selected MESSAGE header's approved/latest policy.
		for _, lookup := range []struct {
			alias, table, column, name string
			versioned                  bool
		}{
			{"l", "E_LANGUAGE", "LANGUAGE_OI", "language_name", true},
			{"mt", "MESSAGETYPE", "MESSAGETYPE_OI", "message_type_name", false},
			{"nf", "NAMED_FLOW", "NAMEDFLOW_OI", "named_flow_name", false},
			{"t", "E_TEMPLATE", "TEMPLATE_OI", "template_name", true},
			{"pt", "E_PAPERTYPE", "PAPERTYPE_OI", "paper_type_name", true},
		} {
			from += " left join " + store.config.TableName(lookup.table) + " " + lookup.alias + " on " + lookup.alias + ".OI=d." + q(lookup.column)
			if lookup.versioned {
				from += " and " + lookup.alias + ".VERSION=(select max(" + lookup.alias + "2.VERSION) from " + store.config.TableName(lookup.table) + " " + lookup.alias + "2 where " + lookup.alias + "2.OI=" + lookup.alias + ".OI)"
			}
			selects = append(selects, "coalesce("+lookup.alias+".NAME,'')")
			fields = append(fields, lookup.name)
		}
		order = "d.OWNER_OI,d.OWNER_VERSION,case when d.LANGUAGE_OI=0 then 0 else 1 end,l.NAME,d.SEQ_NUM,d.LANGUAGE_OI"
	}
	query := "select " + strings.Join(selects, ",") + " from " + from + " where d.OWNER_TN=21 and (" + where + ") order by " + order
	rows, err := store.readMessageTransport(ctx, "PAGEFRAME", query, fields, args...)
	return rows, joined, 1, err
}

func (store *Store) ReadMessageLanguages(ctx context.Context, oi, version int32) ([]rowstore.Row, bool, uint64, error) {
	joined := !store.dialect.IsAccess()
	fields := []string{"LANGUAGE_OI", "component_count"}
	selects := "d.LANGUAGE_OI,count(*)"
	from := store.config.TableName("COMPONENT") + " d"
	group := "d.LANGUAGE_OI"
	order := group
	if joined {
		fields = append(fields, "language_name")
		selects += ",coalesce(l.NAME,'')"
		from += " left join " + store.config.TableName("E_LANGUAGE") + " l on l.OI=d.LANGUAGE_OI and l.VERSION=(select max(l2.VERSION) from " + store.config.TableName("E_LANGUAGE") + " l2 where l2.OI=l.OI)"
		group += ",l.NAME"
		order = "case when d.LANGUAGE_OI=0 then 0 else 1 end,l.NAME,d.LANGUAGE_OI"
	}
	query := "select " + selects + " from " + from + " where d.OWNER_TN=21 and d.OWNER_OI=" + store.config.Parameter(1) + " and d.OWNER_VERSION=" + store.config.Parameter(2) + " group by " + group + " order by " + order
	rows, err := store.readMessageTransport(ctx, "COMPONENT", query, fields, oi, version)
	return rows, joined, 1, err
}

// These read-only transport rows never change stored data. NULL and empty text
// stay different values; a catalog bit publishes true or false, because the
// driver's own code must not reach a read view.
func (store *Store) readMessageTransport(ctx context.Context, table, query string, fields []string, args ...any) ([]rowstore.Row, error) {
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []rowstore.Row
	for rows.Next() {
		raw := make([]any, len(fields))
		targets := make([]any, len(fields))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		row := make(rowstore.Row, len(fields))
		for i, field := range fields {
			text, valid, err := ColumnText(raw[i])
			if err != nil {
				return nil, err
			}
			value := rowstore.Null(catalog.TypeText)
			if valid {
				value = rowstore.TextValue(text)
			}
			row[field] = value
		}
		// A catalog bit publishes its boolean whatever shape the read used, so a
		// frame or language row spells it like a typed projection does.
		result = append(result, store.bitReadTextRow(table, row))
	}
	return result, rows.Err()
}
