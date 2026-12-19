package exstream

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/payload"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// How a reference names the row it points at.
//
// Almost every table answers with its own NAME column. FONT does not have one:
// it stores a face, a point size in tenths and style flags, and the name a font
// goes by is rendered from those. The rendering is the format's, owned once in
// internal/payload and shared with the package reader, because a compiled
// package renders the same label from the same four fields of its catalog row.
//
// Falling back to FACENAME alone is not an identity: every font of an application
// usually shares one face, so a reference resolved that way names several
// different objects with one string, and a repository and its package disagree
// about the name of every font they both hold.
//
// The columns are asked for rather than assumed. A repository whose FONT table
// carries no point size still resolves to the face, which is what the reader
// can prove, rather than to a label with a fabricated size in it.
func objectRefNameSelects(columnSet map[string]bool) []string {
	switch {
	case columnSet["NAME"]:
		return []string{"NAME"}
	case columnSet["FACENAME"] && columnSet["POINTSIZE2X"]:
		selects := []string{"FACENAME", "POINTSIZE2X"}
		for _, column := range []string{"BOLD", "ITALIC"} {
			if columnSet[column] {
				selects = append(selects, column)
			}
		}
		return selects
	case columnSet["FACENAME"]:
		return []string{"FACENAME as NAME"}
	}
	return nil
}

// objectRefName reads the name back out of a row the selects above produced.
func objectRefName(row map[string]string) string {
	if name, ok := row["NAME"]; ok {
		return name
	}
	face, ok := row["FACENAME"]
	if !ok {
		return ""
	}
	bold, _ := designmodel.FontFlag(row["BOLD"])
	italic, _ := designmodel.FontFlag(row["ITALIC"])
	return payload.FontLabel(face, parseInt(row["POINTSIZE2X"]), bold, italic)
}

func (s Store) resolveObjectRefs(ctx context.Context, kind, table string, refs map[string]string) ([]ObjectRef, error) {
	var result []ObjectRef
	roles := make([]string, 0, len(refs))
	for role := range refs {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	for _, role := range roles {
		oi, err := strconv.ParseInt(strings.TrimSpace(refs[role]), 10, 64)
		if err != nil || oi == 0 {
			continue
		}
		ref := ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: oi}
		resolved, err := s.lookupObjectRef(ctx, kind, table, role, oi)
		if err != nil {
			return nil, err
		}
		if resolved.OI != 0 {
			ref = resolved
		}
		result = append(result, ref)
	}
	return result, nil
}

// relationRef is one row of an owner-to-reference relation table: which
// target, at which sequence, and for the reads that need it, under which
// owner.
type relationRef struct {
	OwnerOI int64
	Seq     int64
	RefOI   int64
}

func relationRefOIs(refs []relationRef) []int64 {
	ois := make([]int64, 0, len(refs))
	for _, ref := range refs {
		ois = append(ois, ref.RefOI)
	}
	return ois
}

func (s Store) lookupOwnedObjectRefs(ctx context.Context, relTable, kind, targetTable, role string, ownerOI, ownerVersion int64) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, relTable)
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: relTable, Owners: []designmodel.RelationOwner{{OI: ownerOI, Version: ownerVersion}}, WithVersion: true, Fields: []string{"SEQ_NUM", "REF_OI"}, NonNullReference: true})
	if err != nil {
		return nil, err
	}
	owned, err := relationRefRows(rows)
	if err != nil {
		return nil, err
	}
	if err := s.prefetchObjectRefs(ctx, kind, targetTable, relationRefOIs(owned)); err != nil {
		return nil, err
	}

	var refs []ObjectRef
	for _, owned := range owned {
		ref, err := s.lookupObjectRef(ctx, kind, targetTable, fmt.Sprintf("%s_%d", role, owned.Seq), owned.RefOI)
		if err != nil {
			return refs, err
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// objectRefCacheKey scopes a cached reference by the mode it was resolved in,
// so an approved read and a latest read of the same object are two answers
// rather than whichever ran first.
func (s Store) objectRefCacheKey(table string, oi int64) string {
	if s.approvedOnly() {
		return fmt.Sprintf("%s:%s:%d", ModeApproved, strings.ToUpper(table), oi)
	}
	return fmt.Sprintf("%s:%d", strings.ToUpper(table), oi)
}

func (s Store) lookupObjectRef(ctx context.Context, kind, table, role string, oi int64) (ObjectRef, error) {
	cacheKey := s.objectRefCacheKey(table, oi)
	if s.cache != nil {
		if s.cache.objectRefs == nil {
			s.cache.objectRefs = map[string]ObjectRef{}
		} else if cached, ok := s.cache.objectRefs[cacheKey]; ok {
			cached.Role = role
			cached.DXFElement = objectRefDXFElement(kind)
			cached.DXFReference = objectRefDXFReference(kind)
			return cached, nil
		}
	}
	item := ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: oi}
	headers, err := s.readReferenceHeaders(ctx, table, []int64{oi})
	if err != nil {
		return item, err
	}
	if len(headers) != 0 {
		item = referenceObjectRef(headers[0], table, kind, role)
	}
	if s.cache != nil {
		cached := item
		cached.Role = kind
		s.cache.objectRefs[cacheKey] = cached
	}
	return item, nil
}

// prefetchObjectRefs fills the same cache used by lookupObjectRef, but resolves
// a bounded set of already-reachable OIs in batches instead of one query per OI.
func (s Store) prefetchObjectRefs(ctx context.Context, kind, table string, ois []int64) error {
	if len(ois) == 0 || s.cache == nil {
		return nil
	}
	if s.cache.objectRefs == nil {
		s.cache.objectRefs = map[string]ObjectRef{}
	}
	var pending []int64
	for _, oi := range uniqueInt64s(ois) {
		if oi == 0 {
			continue
		}
		key := s.objectRefCacheKey(table, oi)
		if _, ok := s.cache.objectRefs[key]; !ok {
			pending = append(pending, oi)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	headers, err := s.readReferenceHeaders(ctx, table, pending)
	if err != nil {
		return err
	}
	for _, header := range headers {
		s.cache.objectRefs[s.objectRefCacheKey(table, header.OI)] = referenceObjectRef(header, table, kind, kind)
	}
	for _, oi := range pending {
		key := s.objectRefCacheKey(table, oi)
		if _, found := s.cache.objectRefs[key]; !found {
			s.cache.objectRefs[key] = ObjectRef{Role: kind, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: oi}
		}
	}
	return nil
}

// repositoryRowValue gives catalog bit columns the same representation at every
// repository row-map boundary. Access/ODBC can return bool while SQLite returns
// an integer; the published spelling is the one rowstore.BoolText decides, NULL
// remains absent, and a malformed value fails the read. The catalog decides
// which columns are bits, so an ordinary integer column keeps its own code.
func repositoryRowValue(table, column string, value any) (string, error) {
	if repositoryBitColumn(table, column) {
		return repositoryBitValue(column, value)
	}
	return valueString(value), nil
}

// repositoryBitColumn reports whether the catalog declares table.column as a
// bit. ColumnType reads the shared descriptor, because this runs per column of
// every repository row map.
func repositoryBitColumn(table, column string) bool {
	bit, ok := catalog.Current().ColumnType(strings.ToUpper(table), strings.ToUpper(column))
	return ok && bit.Kind == catalog.TypeBool
}

// repositoryBitValue publishes a catalog bit as true or false whatever spelling
// the repository hands over. A row map can carry the driver's own bool
// or integer and the typed reads carry the published text, so both spellings are
// accepted here and neither decides the output.
func repositoryBitValue(column string, value any) (string, error) {
	if value == nil {
		return "", nil
	}
	if boolean, ok := value.(bool); ok {
		return repositoryBoolText(boolean), nil
	}

	var raw string
	switch v := value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		// ODBC returns narrow integer types; do not coerce unsigned values
		// through int64, which could wrap an out-of-domain value.
		raw = fmt.Sprint(v)
	case float64:
		if v == 0 || v == 1 {
			return repositoryBoolText(v == 1), nil
		}
		return "", fmt.Errorf("%s has invalid boolean value %v", strings.ToUpper(column), v)
	case string:
		raw = v
	case []byte:
		if v == nil {
			return "", nil
		}
		raw = string(v)
	default:
		return "", fmt.Errorf("%s has unsupported boolean value type %T", strings.ToUpper(column), value)
	}
	// Access stores true as -1, so that code is in the domain too; the shared bit
	// reader decides, not a local list of accepted codes.
	if state, ok := rowstore.BitState(raw); ok {
		return rowstore.BoolText(state), nil
	}
	return "", fmt.Errorf("%s has invalid boolean value %q", strings.ToUpper(column), raw)
}

// repositoryBoolText publishes a boolean in the spelling rowstore.BoolText
// decides, so a repository row map never spells a bit with its storage code.
func repositoryBoolText(value bool) string {
	if value {
		return rowstore.BoolText(rowstore.BoolTrue)
	}
	return rowstore.BoolText(rowstore.BoolFalse)
}

// repositoryBoolCode reads a boolean row-map value back as the 0/1 code that
// the rule logic compares, so the published spelling does not change what
// that logic decides. Text that states no boolean stays 0.
func repositoryBoolCode(value string) int64 {
	code, err := strconv.ParseInt(strings.TrimSpace(normalizedBoolCode(value)), 10, 64)
	if err != nil {
		return 0
	}
	return code
}

func objectRefDXFElement(kind string) string {
	switch strings.TrimSpace(kind) {
	case "application":
		return "application"
	case "document":
		return "document"
	case "page":
		return "page"
	case "section":
		return "section"
	case "paragraph":
		return "paragraph"
	case "message":
		return "message"
	case "variable":
		return "variable"
	case "rule":
		return "usage-rule"
	case "library_component":
		return "library-component"
	case "function":
		return "function"
	case "field":
		return "field"
	case "hyperlink_anchor":
		return "hyperlink-anchor"
	case "internal_role":
		return "interactive-role"
	default:
		return supportObjectDXFElement(kind)
	}
}

func objectRefDXFReference(kind string) string {
	switch strings.TrimSpace(kind) {
	case "language":
		return "language"
	case "message_type":
		return "message-type"
	case "page_template":
		return "page-template"
	case "template":
		return "message-template"
	case "search_key":
		return "search-key"
	default:
		return objectRefDXFElement(kind)
	}
}

func componentFindingDXFElement(kind string) string {
	return objectRefDXFElement(kind)
}

func componentFindingDXFReference(kind string) string {
	return objectRefDXFReference(kind)
}

// tableColumnSet reports which columns a table has, describing it once per
// store and answering from the cache afterwards.
//
// Every bulk read here builds its select list from this, because a repository
// from an earlier Exstream release is missing columns a later one has and
// naming one it does not have fails the whole query rather than the one member.
func (s Store) tableColumnSet(ctx context.Context, table string) (map[string]bool, error) {
	columns, _, err := s.physicalSchema().ColumnSet(ctx, table)
	return columns, err
}

func (s Store) lookupNameByOI(ctx context.Context, table string, oi int64) (string, error) {
	cacheKey := strings.ToUpper(strings.TrimSpace(table)) + ":" + strconv.FormatInt(oi, 10)
	if s.cache != nil {
		if s.cache.nameByOI == nil {
			s.cache.nameByOI = map[string]string{}
		} else if cached, ok := s.cache.nameByOI[cacheKey]; ok {
			return cached, nil
		}
		if cached, ok := s.cache.objectRefs[cacheKey]; ok {
			s.cache.nameByOI[cacheKey] = cached.Name
			return cached.Name, nil
		}
	}
	if s.readModel == nil {
		return "", fmt.Errorf("reference names require the shared read model")
	}
	headers, _, err := s.readModel.ReferenceNames(ctx, table, []int64{oi})
	if err != nil {
		return "", err
	}
	name := ""
	if len(headers) != 0 {
		name = referenceFieldText(headers[0].Fields["NAME"])
	}
	if s.cache != nil {
		s.cache.nameByOI[cacheKey] = name
	}
	return name, nil
}

func (s Store) lookupComponentFinding(ctx context.Context, kind string, oi int64) (ComponentFinding, error) {
	cacheKey := strings.TrimSpace(kind) + ":" + strconv.FormatInt(oi, 10)
	if s.cache != nil {
		if s.cache.componentLookupFindings == nil {
			s.cache.componentLookupFindings = map[string]ComponentFinding{}
		} else if cached, ok := s.cache.componentLookupFindings[cacheKey]; ok {
			return cached, nil
		}
	}
	table := componentFindingTable(kind)
	if table == "" {
		return ComponentFinding{Kind: kind, DXFElement: componentFindingDXFElement(kind), DXFReference: componentFindingDXFReference(kind), OI: oi}, nil
	}
	ref, err := s.lookupObjectRef(ctx, kind, table, kind, oi)
	if err != nil {
		return ComponentFinding{Kind: kind, DXFElement: componentFindingDXFElement(kind), DXFReference: componentFindingDXFReference(kind), OI: oi}, err
	}
	item := ComponentFinding{Kind: kind, DXFElement: componentFindingDXFElement(kind), DXFReference: componentFindingDXFReference(kind), OI: ref.OI, Version: ref.Version, Name: ref.Name, Status: ref.Status, StatusLabel: ref.StatusLabel}
	if s.cache != nil {
		s.cache.componentLookupFindings[cacheKey] = item
	}
	return item, nil
}

func (s Store) lookupLibraryRule(ctx context.Context, oi int64) (ComponentFinding, string, error) {
	if s.cache != nil {
		if s.cache.libraryRules == nil {
			s.cache.libraryRules = map[int64]libraryRuleLookup{}
		} else if cached, ok := s.cache.libraryRules[oi]; ok {
			return cached.item, cached.text, nil
		}
	}
	exists, err := s.tableExists(ctx, "LIBRARYRULE")
	if err != nil || !exists {
		return ComponentFinding{Kind: "rule", DXFElement: componentFindingDXFElement("rule"), DXFReference: componentFindingDXFReference("rule"), OI: oi}, "", err
	}
	rows, err := s.libraryRuleRows(ctx, rowstore.Projection{Fields: libraryRuleLookupFields, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues([]int64{oi})}}, Order: []rowstore.OrderTerm{{Column: "VERSION", Descending: true}}, Limit: 1})
	if err != nil {
		return ComponentFinding{}, "", err
	}
	item := ComponentFinding{Kind: "rule", DXFElement: componentFindingDXFElement("rule"), DXFReference: componentFindingDXFReference("rule"), OI: oi}
	var text string
	var conditionVariableOI, conditionBit, conditionValue string
	found := false
	if len(rows) != 0 {
		found = true
		row := rows[0]
		item.OI = parseInt(row["OI"])
		item.Version = parseInt(row["VERSION"])
		item.Name = row["NAME"]
		item.Status = parseInt(row["VERSION_STATUS"])
		item.StatusLabel = VersionStatusLabel(item.Status)
		item.AdvancedCode = row["ADVANCED"]
		item.Advanced = ruleEnumLabel("ADVANCED", item.AdvancedCode)
		item.DefaultIncludeCode = row["DEFAULTINCLUDE"]
		item.DefaultInclude = ruleEnumLabel("DEFAULTINCLUDE", item.DefaultIncludeCode)
		item.InLibraryCode = row["INLIBRARY"]
		item.InLibrary = ruleEnumLabel("INLIBRARY", item.InLibraryCode)
		item.MaxCopies = row["MAXCOPIES"]
		item.TraceLevelCode = row["TRACELEVEL"]
		item.TraceLevel = ruleEnumLabel("TRACELEVEL", item.TraceLevelCode)
		item.WatchLevelCode = row["WATCHLEVEL"]
		item.WatchLevel = ruleEnumLabel("WATCHLEVEL", item.WatchLevelCode)
		conditionVariableOI = row["CONDVAROI"]
		conditionBit = row["CONDBIT"]
		conditionValue = row["CONDVALUE"]
		text = descriptionLibraryRuleScalars(row).DescriptionSource()
	}
	// The adapter has closed the cursor before condition-variable reads.
	if found {
		conditionText, err := s.ruleConditionText(ctx,
			sql.NullString{String: conditionVariableOI, Valid: conditionVariableOI != ""},
			sql.NullString{String: conditionBit, Valid: conditionBit != ""},
			sql.NullString{String: conditionValue, Valid: conditionValue != ""},
		)
		if err != nil {
			return item, "", err
		}
		text = firstNonEmpty(text, conditionText)
	}
	if s.cache != nil {
		s.cache.libraryRules[oi] = libraryRuleLookup{item: item, text: text}
	}
	return item, text, nil
}

// prefetchLibraryRules fills the rule-detail cache for reachable rule OIs in
// bounded batches. It deliberately retains lookupLibraryRule's latest-version
// semantics and caches misses because MANYRULE_OI can refer to a variable.
func (s Store) prefetchLibraryRules(ctx context.Context, ois []int64) error {
	if len(ois) == 0 || s.cache == nil {
		return nil
	}
	if s.cache.libraryRules == nil {
		s.cache.libraryRules = map[int64]libraryRuleLookup{}
	}
	if s.cache.objectRefs == nil {
		s.cache.objectRefs = map[string]ObjectRef{}
	}
	var pending []int64
	for _, oi := range uniqueInt64s(ois) {
		if oi == 0 {
			continue
		}
		if _, ok := s.cache.libraryRules[oi]; !ok {
			pending = append(pending, oi)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	exists, err := s.tableExists(ctx, "LIBRARYRULE")
	if err != nil || !exists {
		return err
	}
	type pendingRule struct {
		item                 ComponentFinding
		ruleText, legacyText string
		condVar, condBit     string
		condValue            string
	}
	loaded := map[int64]pendingRule{}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pending) {
			end = len(pending)
		}
		rows, err := s.libraryRuleRows(ctx, rowstore.Projection{Fields: libraryRuleLookupFields, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(pending[start:end])}}, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION", Descending: true}}})
		if err != nil {
			return err
		}
		for _, row := range rows {
			oi := parseInt(row["OI"])
			if _, ok := loaded[oi]; ok {
				continue
			}
			item := ComponentFinding{
				Kind:               "rule",
				DXFElement:         componentFindingDXFElement("rule"),
				DXFReference:       componentFindingDXFReference("rule"),
				OI:                 oi,
				Version:            parseInt(row["VERSION"]),
				Name:               row["NAME"],
				Status:             parseInt(row["VERSION_STATUS"]),
				AdvancedCode:       row["ADVANCED"],
				DefaultIncludeCode: row["DEFAULTINCLUDE"],
				InLibraryCode:      row["INLIBRARY"],
				MaxCopies:          row["MAXCOPIES"],
				TraceLevelCode:     row["TRACELEVEL"],
				WatchLevelCode:     row["WATCHLEVEL"],
			}
			item.StatusLabel = VersionStatusLabel(item.Status)
			item.Advanced = ruleEnumLabel("ADVANCED", item.AdvancedCode)
			item.DefaultInclude = ruleEnumLabel("DEFAULTINCLUDE", item.DefaultIncludeCode)
			item.InLibrary = ruleEnumLabel("INLIBRARY", item.InLibraryCode)
			item.TraceLevel = ruleEnumLabel("TRACELEVEL", item.TraceLevelCode)
			item.WatchLevel = ruleEnumLabel("WATCHLEVEL", item.WatchLevelCode)
			loaded[oi] = pendingRule{item: item, ruleText: descriptionLibraryRuleScalars(row).DescriptionSource(), condVar: row["CONDVAROI"], condBit: row["CONDBIT"], condValue: row["CONDVALUE"]}
		}
	}
	var conditionVariableOIs []int64
	for _, rule := range loaded {
		conditionVariableOIs = append(conditionVariableOIs, parseInt(rule.condVar))
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", conditionVariableOIs); err != nil {
		return err
	}
	for _, oi := range pending {
		rule, ok := loaded[oi]
		if !ok {
			s.cache.libraryRules[oi] = libraryRuleLookup{item: ComponentFinding{Kind: "rule", DXFElement: componentFindingDXFElement("rule"), DXFReference: componentFindingDXFReference("rule"), OI: oi}}
			continue
		}
		conditionText, err := s.ruleConditionText(ctx, sql.NullString{String: rule.condVar, Valid: rule.condVar != ""}, sql.NullString{String: rule.condBit, Valid: rule.condBit != ""}, sql.NullString{String: rule.condValue, Valid: rule.condValue != ""})
		if err != nil {
			return err
		}
		text := firstNonEmpty(rule.ruleText, rule.legacyText, conditionText)
		s.cache.libraryRules[oi] = libraryRuleLookup{item: rule.item, text: text}
		cacheKey := fmt.Sprintf("LIBRARYRULE:%d", oi)
		s.cache.objectRefs[cacheKey] = ruleFindingRef(rule.item)
	}
	return nil
}

func (s Store) ruleConditionText(ctx context.Context, condVarOI sql.NullString, condBit sql.NullString, condValue sql.NullString) (string, error) {
	varOI := parseInt(condVarOI.String)
	if varOI == 0 || strings.TrimSpace(condValue.String) == "" {
		return "", nil
	}
	varName := strconv.FormatInt(varOI, 10)
	ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "condition_variable", varOI)
	if err != nil {
		return "", err
	}
	if ref.Name != "" {
		varName = ref.Name
	}
	conditionCode := repositoryBoolCode(condBit.String)
	operator := ruleConditionOperator(conditionCode)
	if operator == "" {
		operator = fmt.Sprintf("condition[%d]", conditionCode)
	}
	return strings.TrimSpace(varName + " " + operator + " " + condValue.String), nil
}

func ruleConditionOperator(code int64) string {
	switch code {
	case 1:
		return "equals"
	default:
		return ""
	}
}

func ruleFindingRef(ref ComponentFinding) ObjectRef {
	return ObjectRef{
		Role:           "rule",
		DXFElement:     objectRefDXFElement("rule"),
		DXFReference:   objectRefDXFReference("rule"),
		OI:             ref.OI,
		Version:        ref.Version,
		DisplayVersion: displayVersion(ref.Version),
		Name:           ref.Name,
		Status:         ref.Status,
		StatusLabel:    ref.StatusLabel,
	}
}

func resolveFolderPath(folders map[int64]FolderInfo, folderOI int64) string {
	var parts []string
	seen := map[int64]bool{}
	for folderOI != 0 {
		if seen[folderOI] {
			parts = append([]string{"<cycle>"}, parts...)
			break
		}
		seen[folderOI] = true
		folder, ok := folders[folderOI]
		if !ok {
			parts = append([]string{fmt.Sprintf("<missing:%d>", folderOI)}, parts...)
			break
		}
		parts = append([]string{folder.Name}, parts...)
		folderOI = folder.ParentOI
	}
	return "/" + strings.Join(parts, "/")
}

func folderObjectRef(folders map[int64]FolderInfo, folderOI int64) *ObjectRef {
	if folderOI == 0 {
		return nil
	}
	ref := ObjectRef{
		Role:         "folder",
		DXFElement:   objectRefDXFElement("folder"),
		DXFReference: objectRefDXFReference("folder"),
		OI:           folderOI,
		Name:         resolveFolderPath(folders, folderOI),
	}
	if folder, ok := folders[folderOI]; ok && strings.TrimSpace(folder.Name) != "" {
		ref.Name = folder.Name
	}
	return &ref
}
