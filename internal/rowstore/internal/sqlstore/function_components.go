package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadFunctionComponentPresence(ctx context.Context) (bool, uint64, error) {
	return store.ReadComponentRelationPresence(ctx, "COMPONENT_X_FUNC")
}

// componentListPointer names the COMPONENT column that stores the OI of one
// component relation list: COMPONENT.MANYRULE_OI holds the id that the
// COMPONENT_X_RULE rows of that list carry in their own OI. The catalog declares
// the pointer and its table for read checks, so the join reads it from there.
//
// A list row reaches its component through that pointer and not through SEQ_NUM.
// The SEQ_NUM of a list row is the entry's position in the list, while
// COMPONENT.SEQ_NUM is the component's position in its owner's composition, and
// the two are unrelated numbers over different populations: joining them matches
// a component only when the list happens to start at the component's own
// position. The pointer is the only stored fact that names the list.
func componentListPointer(relationTable string) string {
	for _, list := range catalog.ComponentReferenceLists() {
		if list.Table == relationTable {
			return list.Pointer
		}
	}
	return ""
}

// ReadFunctionComponentUses reads the components that name one function. limit
// caps the rows returned, after the owner-approval filter that runs in the
// statement; zero reads every row.
func (store *Store) ReadFunctionComponentUses(ctx context.Context, reference int32, relation bool, tables map[string]string, approved bool, limit int, content bool) ([]rowstore.Row, uint64, error) {
	return store.readSourceComponentUses(ctx, []int64{int64(reference)}, "MANYFUNC_OI", "COMPONENT_X_FUNC", "FUNCTION_OI", relation, tables, approved, false, limit, content)
}

func (store *Store) readSourceComponentUses(ctx context.Context, references []int64, column, relationTable, target string, relation bool, tables map[string]string, approved, strict bool, limit int, content bool) ([]rowstore.Row, uint64, error) {
	// One reference uses the single-value statement. Many references name each
	// of them in one IN-list and project the reference column, so the rows
	// split back into one list per object; the list is read in chunks of the
	// backend's read batch, because one placeholder per reference would
	// otherwise exceed SQL Server's or Access's parameter budget.
	stride := store.config.ReadBatchSize
	if store.config.MaxParameters > 0 && stride > store.config.MaxParameters {
		stride = store.config.MaxParameters
	}
	if stride < 1 || len(references) <= 1 {
		stride = len(references)
	}
	if stride < 1 {
		return nil, 0, nil
	}
	var result []rowstore.Row
	statements := uint64(0)
	for start := 0; start < len(references); start += stride {
		chunk := references[start:min(start+stride, len(references))]
		rows, n, err := store.readSourceComponentUsesChunk(ctx, chunk, len(references) > 1, column, relationTable, target, relation, tables, approved, strict, limit, content)
		statements += n
		if err != nil {
			return nil, statements, err
		}
		result = append(result, rows...)
	}
	return result, statements, nil
}

func (store *Store) readSourceComponentUsesChunk(ctx context.Context, references []int64, batched bool, column, relationTable, target string, relation bool, tables map[string]string, approved, strict bool, limit int, content bool) ([]rowstore.Row, uint64, error) {
	alias := ""
	if relation {
		alias = "c."
	}
	filter, err := store.ownerApprovalFilter(alias, tables, approved)
	if err != nil {
		return nil, 0, err
	}
	if relation {
		// A relation the repository never populated names no users. Without this
		// probe the statement below scans the component table once per candidate
		// row to find that out, and the probe is one row of the relation table.
		present, _, err := store.ReadComponentRelationPresence(ctx, relationTable)
		if err != nil {
			return nil, 0, err
		}
		if !present {
			return nil, 0, nil
		}
	}
	listPointer := ""
	if relation {
		if listPointer = componentListPointer(relationTable); listPointer == "" {
			return nil, 0, fmt.Errorf("component relation %s has no component list column", relationTable)
		}
	}
	contentExpr := alias + "CONTENT"
	present := store.dialect.Present(contentExpr)
	size, contentBytes := store.dialect.ContentBytes(contentExpr)
	if relation && contentBytes {
		// Access cannot fold the binary payload length in this grouped query.
		// Keep its LenB aggregate and replace it with an exact count afterward.
		size = store.dialect.BytesOrZero(contentExpr)
	}
	fields := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE"}
	selects := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE"}
	from := store.config.TableName("COMPONENT")
	referenceColumn := store.config.QuoteIdentifier(column)
	where := referenceColumn + " = " + store.config.Parameter(1) + filter
	group := ""
	order := "OWNER_TN, OWNER_OI, OWNER_VERSION, SEQ_NUM, LANGUAGE_OI"
	if relation {
		selects = []string{"c.OWNER_OI", "max(c.OWNER_VERSION)", "c.OWNER_TN", "c.LANGUAGE_OI", "c.SEQ_NUM", "c.COMPTYPE", "rel.OI as RELATION_OI", "rel.SEQ_NUM as RELATION_SEQ"}
		if strict {
			// The aggregate stays unaliased: Access resolves a SELECT-list alias
			// while parsing the item that defines it, so max(c.OWNER_VERSION) as
			// OWNER_VERSION is the circular reference the driver reports, and this
			// scan binds by position. It also drops the relation aliases, which the
			// name-keyed read below needs and this scan does not.
			selects[6], selects[7] = "rel.OI", "rel.SEQ_NUM"
		}
		fields = append(fields, "RELATION_OI", "RELATION_SEQ")
		present = "max(" + present + ")"
		size = "max(" + size + ")"
		from = store.config.TableName(relationTable) + " as rel inner join " + store.config.TableName("COMPONENT") + " as c on c." + store.config.QuoteIdentifier(listPointer) + " = rel.OI"
		referenceColumn = "rel." + store.config.QuoteIdentifier(target)
		where = referenceColumn + " = " + store.config.Parameter(1) + filter
		group = " group by c.OWNER_OI, c.OWNER_TN, c.LANGUAGE_OI, c.SEQ_NUM, c.COMPTYPE, rel.OI, rel.SEQ_NUM"
		order = "c.OWNER_TN, c.OWNER_OI, c.SEQ_NUM, rel.OI, c.LANGUAGE_OI, c.COMPTYPE, rel.SEQ_NUM"
	}
	// A grouped statement that aggregates a payload expression reads every payload
	// it groups. A caller that publishes no content bytes names both fields as zero
	// and asks for no payload projection.
	selects = append(selects, present+" as CONTENT_PRESENT", size+" as CONTENT_BYTES")
	if !content {
		selects[len(selects)-2], selects[len(selects)-1] = "0 as CONTENT_PRESENT", "0 as CONTENT_BYTES"
	}
	fields = append(fields, "CONTENT_PRESENT", "CONTENT_BYTES")
	if batched {
		placeholders := make([]string, len(references))
		for index := range references {
			placeholders[index] = store.config.Parameter(index + 1)
		}
		where = referenceColumn + " in (" + strings.Join(placeholders, ",") + ")" + filter
		selects = append(selects, referenceColumn+" as REF_OI")
		fields = append(fields, "REF_OI")
		if group != "" {
			group += ", " + referenceColumn
		}
		order = referenceColumn + ", " + order
	}
	query := "select " + store.config.TopClause(limit) + strings.Join(selects, ", ") + " from " + from + " where " + where + group + " order by " + order + store.config.LimitSuffix(limit)
	var result []rowstore.Row
	statements := uint64(1)
	if strict {
		scanned, n, err := store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: []string{"OWNER_TN", "LANGUAGE_OI", "COMPTYPE"}, required: true, contentBytesPayload: contentBytes && !relation && content}, componentUseReferenceArgs(references)...)
		if err != nil {
			return nil, n, err
		}
		result, statements = scanned, n
	} else {
		raw, err := store.readFamilyPhysical(ctx, relationTable, query, fields, componentUseReferenceArgs(references)...)
		if err != nil {
			return nil, 1, err
		}
		for _, physical := range raw {
			row := rowstore.Row{}
			for _, field := range fields {
				var text sql.NullString
				if err := text.Scan(physical[field]); err != nil {
					return nil, 1, err
				}
				value := rowstore.Null(catalog.TypeText)
				if text.Valid {
					value = rowstore.TextValue(text.String)
				}
				row[field] = value
			}
			result = append(result, row)
		}
	}
	if relation && content && store.dialect.IsAccess() && len(result) != 0 {
		n, err := store.foldAccessComponentUseBytes(ctx, result, relationTable, listPointer, target, references, tables, approved)
		statements += n
		if err != nil {
			return nil, statements, err
		}
	}
	return result, statements, nil
}

// componentUseReferenceArgs binds the references an IN-list names, in the order
// its placeholders were numbered.
func componentUseReferenceArgs(references []int64) []any {
	args := make([]any, len(references))
	for index, reference := range references {
		args[index] = reference
	}
	return args
}

// foldAccessComponentUseBytes replaces Access's grouped LenB value with an exact
// maximum over the same component and relation group keys used by the SQL query.
// It retains only one largest byte count per output row while scanning payloads,
// and it joins through the same list pointer so it folds the same rows.
func (store *Store) foldAccessComponentUseBytes(ctx context.Context, rows []rowstore.Row, relationTable, listPointer, target string, references []int64, tables map[string]string, approved bool) (uint64, error) {
	filter, err := store.ownerApprovalFilter("c.", tables, approved)
	if err != nil {
		return 0, err
	}
	type groupKey struct{ owner, tn, language, seq, compType, relationOI, relationSeq string }
	textOf := func(row rowstore.Row, field string) string {
		if text, ok := row[field].Text(); ok {
			return text
		}
		return row[field].ReadText()
	}
	keyOf := func(row rowstore.Row) groupKey {
		return groupKey{textOf(row, "OWNER_OI"), textOf(row, "OWNER_TN"), textOf(row, "LANGUAGE_OI"), textOf(row, "SEQ_NUM"), textOf(row, "COMPTYPE"), textOf(row, "RELATION_OI"), textOf(row, "RELATION_SEQ")}
	}
	keys := make(map[groupKey]struct{}, len(rows))
	keyList := make([]groupKey, 0, len(rows))
	for _, row := range rows {
		key := keyOf(row)
		if _, held := keys[key]; !held {
			keys[key] = struct{}{}
			keyList = append(keyList, key)
		}
	}
	referenceMatch := store.config.QuoteIdentifier(target) + " = " + store.config.Parameter(1)
	if len(references) > 1 {
		placeholders := make([]string, len(references))
		for index := range references {
			placeholders[index] = store.config.Parameter(index + 1)
		}
		referenceMatch = store.config.QuoteIdentifier(target) + " in (" + strings.Join(placeholders, ",") + ")"
	}
	// The group keys bind five arguments each, so a level that names many
	// components is folded in batches the backend's argument budget allows.
	perBatch := 25
	if store.config.MaxParameters > 0 {
		perBatch = (store.config.MaxParameters - len(references)) / 5
	}
	if perBatch < 1 {
		perBatch = 1
	}
	relOI, relSeq := "rel.OI", "rel.SEQ_NUM"
	selects := []string{"c.OWNER_OI", "c.OWNER_TN", "c.LANGUAGE_OI", "c.SEQ_NUM", "c.COMPTYPE", relOI, relSeq, "c.CONTENT"}
	largest := make(map[groupKey]int64, len(keys))
	statements := uint64(0)
	for start := 0; start < len(keyList); start += perBatch {
		chunk := keyList[start:min(start+perBatch, len(keyList))]
		args := make([]any, 0, len(references)+len(chunk)*5)
		for _, reference := range references {
			args = append(args, reference)
		}
		clauses := make([]string, 0, len(chunk))
		for _, key := range chunk {
			ownerOI, err := strconv.ParseInt(key.owner, 10, 64)
			if err != nil {
				return statements, fmt.Errorf("component use owner OI %q is not a number", key.owner)
			}
			sequence, err := strconv.ParseInt(key.seq, 10, 64)
			if err != nil {
				return statements, fmt.Errorf("component use sequence %q is not a number", key.seq)
			}
			clause := "c.OWNER_OI = " + store.config.Parameter(len(args)+1)
			args = append(args, ownerOI)
			clause += " and c.OWNER_TN = " + store.config.Parameter(len(args)+1)
			args = append(args, key.tn)
			clause += " and c.LANGUAGE_OI = " + store.config.Parameter(len(args)+1)
			args = append(args, key.language)
			clause += " and c.SEQ_NUM = " + store.config.Parameter(len(args)+1)
			args = append(args, sequence)
			clause += " and c.COMPTYPE = " + store.config.Parameter(len(args)+1)
			args = append(args, key.compType)
			clauses = append(clauses, "("+clause+")")
		}
		query := "select " + strings.Join(selects, ", ") + " from " + store.config.TableName(relationTable) + " as rel inner join " + store.config.TableName("COMPONENT") + " as c on c." + store.config.QuoteIdentifier(listPointer) + " = rel.OI where rel." + referenceMatch + " and (" + strings.Join(clauses, " or ") + ")" + filter
		physicalRows, err := store.client.QueryRows(ctx, query, args...)
		statements++
		if err != nil {
			return statements, err
		}
		for physicalRows.Next() {
			values := make([]any, len(selects))
			destinations := make([]any, len(values))
			for i := range values {
				destinations[i] = &values[i]
			}
			if err := physicalRows.Scan(destinations...); err != nil {
				physicalRows.Close()
				return statements, err
			}
			row := rowstore.Row{}
			for i, field := range []string{"OWNER_OI", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE", "RELATION_OI", "RELATION_SEQ"} {
				row[field] = rowstore.TextValue(database.LegacyColumnText(values[i], ""))
			}
			key := keyOf(row)
			if _, ok := keys[key]; !ok {
				continue
			}
			var size int64
			switch body := values[7].(type) {
			case []byte:
				size = int64(len(body))
			case string:
				size = int64(len(body))
			case nil:
				continue
			default:
				physicalRows.Close()
				return statements, fmt.Errorf("COMPONENT CONTENT is not binary")
			}
			if size > largest[key] {
				largest[key] = size
			}
		}
		if err := physicalRows.Err(); err != nil {
			physicalRows.Close()
			return statements, err
		}
		if err := physicalRows.Close(); err != nil {
			return statements, err
		}
	}
	for _, row := range rows {
		size := largest[keyOf(row)]
		text := strconv.FormatInt(size, 10)
		row["CONTENT_BYTES"] = rowstore.TextValue(text).WithReadText(text)
	}
	return statements, nil
}

// ReadComponentUses extends the function and rule usage query with
// catalog-checked remaining columns and required integer scans.
func (store *Store) ReadComponentUses(ctx context.Context, request rowstore.ComponentUsesRequest) ([]rowstore.Row, uint64, error) {
	table, _ := store.catalog.Table("COMPONENT")
	relation := request.RelationTable != ""
	if relation {
		if request.RelationTable == "COMPONENT_X_FUNC" || request.RelationTable == "COMPONENT_X_RULE" || componentRelationTarget(request.RelationTable) != request.TargetColumn || request.TargetColumn == "" {
			return nil, 0, fmt.Errorf("unsupported component relation %s.%s", request.RelationTable, request.TargetColumn)
		}
		table, _ = store.catalog.Table(request.RelationTable)
	}
	column := request.Column
	if relation {
		column = request.TargetColumn
	}
	if _, ok := table.Column(column); !ok {
		return nil, 0, fmt.Errorf("invalid component reference %s", column)
	}
	references := request.ReferenceOIs
	if len(references) == 0 {
		references = []int64{request.ReferenceOI}
	}
	return store.readSourceComponentUses(ctx, references, request.Column, request.RelationTable, request.TargetColumn, relation, request.OwnerTables, request.Approved, true, request.Limit, request.Content)
}
