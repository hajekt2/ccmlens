package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.DataFileReader = (*Store)(nil)

func (store *Store) ReadDataFileDescription(ctx context.Context, field string, value any, approved bool) (rowstore.PhysicalRow, uint64, error) {
	if field != "OI" && field != "NAME" {
		return nil, 0, fmt.Errorf("unsupported EX_DATAFILE lookup field %q", field)
	}
	// One bounded header query, with no metadata round trip.
	q := store.config.QuoteIdentifier
	alias := "ex_datafile"
	where := alias + "." + q(field) + " = " + store.config.Parameter(1)
	if approved {
		where += " and " + alias + "." + q("VERSION_STATUS") + " = " + fmt.Sprint(rowstore.ApprovedVersionStatus)
	}
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName("EX_DATAFILE") + " " + alias +
		" where " + where + " order by " + alias + "." + q("VERSION") + " desc, " + alias + "." + q("OI") + store.config.LimitSuffix(1)
	rows, err := store.readFamilyPhysical(ctx, "EX_DATAFILE", query, nil, value)
	if err != nil || len(rows) == 0 {
		return nil, 1, err
	}
	return rows[0], 1, nil
}

func (store *Store) ReadDataFileAux(ctx context.Context, oi, version int64) (rowstore.PhysicalRow, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	query := fmt.Sprintf("select %s* from %s where OWNER_OI = %s and OWNER_VERSION = %s order by SEQ_NUM%s", store.config.TopClause(1), store.config.TableName("EX_DATAFILE_AUX"), store.config.Parameter(1), store.config.Parameter(2), store.config.LimitSuffix(1))
	rows, err := store.readFamilyPhysicalRows(ctx, "EX_DATAFILE_AUX", query, nil, true, nil, oi, version)
	if err != nil || len(rows) == 0 {
		return nil, 1, err
	}
	return rows[0], 1, nil
}

func (store *Store) ReadDataFileProjection(ctx context.Context, table string, spec rowstore.DataFileRead) ([]rowstore.Row, uint64, error) {
	switch table {
	case "EX_DATAFILE", "EX_DATAFILE_AUX", "LAYOUT", "XMLATTRIB", "DATAAREA", "XMLAREA", "XMLLAYOUT", "E_VARIABLE":
	default:
		return nil, 0, fmt.Errorf("unsupported datafile projection %s", table)
	}
	projection := rowstore.Projection{Fields: spec.Fields, Order: spec.Order}
	scan := scalarProjectionScan{metadata: true, dataFile: &spec}
	required := false
	if spec.Raw {
		scan.rawFields = projection.Fields
	} else {
		switch table {
		case "LAYOUT":
			projection.Fields = strings.Fields("SEQ_NUM INDICATOR SECTION ISNEWCUSTOMER ISNEWRECIPIENT ISNEWACCOUNT FIRSTONLY IGNOREREC IOTIME")
			projection.TextFields = strings.Fields("INDICATOR SECTION IOTIME")
			scan.rawFields = strings.Fields("ISNEWCUSTOMER ISNEWRECIPIENT ISNEWACCOUNT FIRSTONLY IGNOREREC")
			required = true
		case "XMLATTRIB":
			projection.Fields = strings.Fields("TAG_NUM SEQ_NUM ATTNAME ATTVALUE ISREQUIRED")
			projection.TextFields = strings.Fields("ATTNAME ATTVALUE")
			scan.rawFields = []string{"ISREQUIRED"}
		default:
			return nil, 0, fmt.Errorf("unsupported datafile scalar scan %s", table)
		}
	}
	return store.readScalarProjection(ctx, table, projection, false, required, nil, scan)
}

func (store *Store) ReadDataFileLayout(ctx context.Context, read rowstore.DataFileLayoutRead) ([]rowstore.Row, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if read.Limit <= 0 {
		return nil, 0, fmt.Errorf("datafile layout read requires a positive limit")
	}
	oi, version, xml := read.OI, read.Version, read.XML
	table, alias := "DATAAREA", "d"
	fields := strings.Fields("RECORD_NUM SEQ_NUM VARIABLE_OI OFFSETCOLUMN LENGTH ARRAYINDEX USAGE FORMATTYPE")
	text := fields[3:]
	nullable := []string{"VARIABLE_OI"}
	var raw []string
	var columns []string
	from := ""
	if xml {
		table, alias = "XMLLAYOUT", "x"
		fields = strings.Fields("TAG_NUM TAGNAME TAGNAME255 NUMLEVELS LEVELTEXT MATCHLEVELS TAGTYPE NEWCUSTOMER NEWRECIPIENT IGNORETAG SECTIONUSE SECTIONNAME INCLUDEALL STANDALONE REQDATTRIBS RECORD_NUM SEQ_NUM VARIABLE_OI OFFSETCOLUMN LENGTH ARRAYINDEX USAGE FORMATTYPE LOGICALPATH WORDINDEX")
		text = strings.Fields("TAGNAME TAGNAME255 LEVELTEXT MATCHLEVELS TAGTYPE SECTIONUSE SECTIONNAME OFFSETCOLUMN LENGTH ARRAYINDEX USAGE FORMATTYPE LOGICALPATH WORDINDEX")
		raw = strings.Fields("NEWCUSTOMER NEWRECIPIENT IGNORETAG INCLUDEALL STANDALONE REQDATTRIBS")
		for _, field := range fields[:15] {
			if field == "TAG_NUM" {
				field = "SEQ_NUM"
			}
			columns = append(columns, "x."+field)
		}
		for _, field := range fields[15:] {
			columns = append(columns, "a."+field)
		}
		from = store.config.TableName(table) + " x left join " + store.config.TableName("XMLAREA") + " a on a.OWNER_OI = x.OWNER_OI and a.OWNER_VERSION = x.OWNER_VERSION and a.RECORD_NUM = x.SEQ_NUM"
	} else {
		for _, field := range fields {
			columns = append(columns, "d."+field)
		}
		from = store.config.TableName(table) + " d"
	}
	// Validate all joined scalar identifiers, including keys which are not selected.
	for _, expression := range append(append([]string{}, columns...), alias+".OWNER_OI", alias+".OWNER_VERSION") {
		parts := strings.Split(expression, ".")
		name := table
		if parts[0] == "a" {
			name = "XMLAREA"
		}
		schema, err := store.table(name)
		if err != nil {
			return nil, 0, err
		}
		if _, ok := schema.Column(parts[1]); !ok {
			return nil, 0, fmt.Errorf("invalid datafile layout field %s", expression)
		}
	}
	order := alias + ".RECORD_NUM, " + alias + ".SEQ_NUM"
	if xml {
		order = "x.SEQ_NUM, a.SEQ_NUM"
	}
	if store.config.Backend == "access" && !xml {
		// Access's record projection has no alias or variable join.
		columns = append([]string(nil), fields...)
		from, alias, order = store.config.TableName(table), "", "RECORD_NUM, SEQ_NUM"
	}
	if store.config.Backend != "access" {
		variableAlias := "d"
		if xml {
			variableAlias = "a"
		}
		from += fmt.Sprintf(" left join %s v on v.OI = %s.VARIABLE_OI and v.VERSION = (select max(v2.VERSION) from %s v2 where v2.OI = %s.VARIABLE_OI)", store.config.TableName("E_VARIABLE"), variableAlias, store.config.TableName("E_VARIABLE"), variableAlias)
		index := 3
		if xml {
			index = 18
		}
		fields = append(append(append([]string{}, fields[:index]...), "VARIABLE_NAME"), fields[index:]...)
		columns = append(append(append([]string{}, columns[:index]...), "coalesce(v.NAME, '')"), columns[index:]...)
		text = append(append([]string{}, text...), "VARIABLE_NAME")
	}
	if alias != "" {
		alias += "."
	}
	// One page of the order, in the backend's own grammar. SQLite has
	// LIMIT/OFFSET; SQL Server and Access reach TOP, which has no offset, so
	// they fetch the prefix and the page is dropped from it below. Bounding the
	// window in the statement is what keeps one read's rows proportional to the
	// page rather than to the file.
	top, limit, skip := "", "", 0
	if store.config.Backend == "access" || store.config.Backend == "sqlserver" {
		top = store.config.TopClause(read.Offset + read.Limit)
		skip = read.Offset
	} else {
		limit = store.config.LimitSuffix(read.Limit)
		if read.Offset > 0 {
			limit += fmt.Sprintf(" offset %d", read.Offset)
		}
	}
	query := fmt.Sprintf("select %s%s from %s where %sOWNER_OI = %s and %sOWNER_VERSION = %s order by %s%s", top, strings.Join(columns, ", "), from, alias, store.config.Parameter(1), alias, store.config.Parameter(2), order, limit)
	rows, statements, err := store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: text, raw: raw, nullable: nullable, required: !xml}, oi, version)
	if err != nil || skip == 0 {
		return rows, statements, err
	}
	if skip >= len(rows) {
		return nil, statements, nil
	}
	return rows[skip:], statements, nil
}

func (store *Store) CountDataFileLayout(ctx context.Context, table string, oi, version int64) (int, uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	if table != "XMLLAYOUT" && table != "DATAAREA" {
		return 0, 0, fmt.Errorf("unsupported datafile count %s", table)
	}
	from, alias := store.config.TableName(table), ""
	if table == "XMLLAYOUT" {
		// One tag lists once per variable the XMLAREA join finds for it, so the
		// stored tag count and the listed items are different units. Counting
		// the same join is what lets truncation and paging compare a page with
		// the list it belongs to.
		from = store.config.TableName(table) + " x left join " + store.config.TableName("XMLAREA") + " a on a.OWNER_OI = x.OWNER_OI and a.OWNER_VERSION = x.OWNER_VERSION and a.RECORD_NUM = x.SEQ_NUM"
		alias = "x."
	}
	query := fmt.Sprintf("select count(*) from %s where %sOWNER_OI = %s and %sOWNER_VERSION = %s", from, alias, store.config.Parameter(1), alias, store.config.Parameter(2))
	rows, err := store.client.QueryRows(ctx, query, oi, version)
	if err != nil {
		return 0, 1, err
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return 0, 1, err
		}
	}
	return count, 1, rows.Err()
}
