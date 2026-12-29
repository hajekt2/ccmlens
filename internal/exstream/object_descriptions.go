package exstream

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

type objectDescriptionSpec struct {
	kind   string
	table  string
	detail func(Store, context.Context, ObjectRef, map[string]string, string, dataFileLayoutPage) (any, error)
	assign func(*ObjectDescription, any)
}

var objectDescriptionSpecs = []objectDescriptionSpec{
	{
		kind:  "data_file",
		table: "EX_DATAFILE",
		detail: func(s Store, ctx context.Context, object ObjectRef, columns map[string]string, _ string, page dataFileLayoutPage) (any, error) {
			return s.dataFileDetails(ctx, object, columns, page)
		},
		assign: func(result *ObjectDescription, value any) {
			details := value.(DataFileDetails)
			result.DataFile = &details
		},
	},
	{
		kind:  "output_queue",
		table: "OUTPUT_QUEUE",
		detail: func(s Store, ctx context.Context, object ObjectRef, columns map[string]string, _ string, _ dataFileLayoutPage) (any, error) {
			return s.outputQueueDetails(ctx, object, columns)
		},
		assign: func(result *ObjectDescription, value any) {
			details := value.(OutputQueueDetails)
			result.OutputQueue = &details
		},
	},
}

func (s Store) objectDescription(ctx context.Context, name, mode, kind string) (ObjectDescription, error) {
	return s.objectDescriptionPage(ctx, name, mode, kind, dataFileLayoutPage{})
}

func (s Store) objectDescriptionPage(ctx context.Context, name, mode, kind string, page dataFileLayoutPage) (ObjectDescription, error) {
	for _, spec := range objectDescriptionSpecs {
		if spec.kind != kind {
			continue
		}
		result, err := s.namedObjectDescription(ctx, spec.kind, spec.table, name, mode)
		if err != nil {
			return result, err
		}
		details, err := spec.detail(s, ctx, result.Object, result.Columns, mode, page)
		if err != nil {
			return result, err
		}
		spec.assign(&result, details)
		return result, nil
	}
	return ObjectDescription{}, fmt.Errorf("unsupported object description kind %q", kind)
}

func (s Store) PageDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	result, header, stats, err := s.pageHeaderDescription(ctx, model, name, mode)
	if err != nil {
		return result, stats, err
	}
	if err := s.messageKindRefusal(ctx, "page", int64(header.OI), name); err != nil {
		return result, stats, err
	}
	details, err := s.pageDetails(ctx, result.Object, result.Columns, mode, header.EffectiveUseForContainerDesigns())
	if err != nil {
		return result, stats, err
	}
	details.UsedByDocs, err = s.pageDocumentUses(ctx, result.Object.OI, mode)
	if err != nil {
		return result, stats, err
	}
	result.Page = &details
	return result, stats, nil
}

func (s Store) pageHeaderDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, *designmodel.PageHeader, designmodel.LoadStats, error) {
	lookupLabel := name
	var header *designmodel.PageHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.PageByOI(ctx, oi, designmodel.VersionMode(mode))
	} else {
		header, stats, err = model.PageByName(ctx, name, designmodel.VersionMode(mode))
	}
	if err != nil {
		return ObjectDescription{}, nil, stats, err
	}
	if header == nil {
		return ObjectDescription{}, nil, stats, notFoundf("page %q not found for mode %q", lookupLabel, mode)
	}
	// Unlike variable settings, page views omit empty keys.
	// Keep populated text whitespace and raw CONTENT bytes unchanged.
	columns := descriptionReadColumns(header.ReadFields())
	for column, value := range columns {
		if strings.TrimSpace(value) == "" {
			delete(columns, column)
		}
	}
	object := ObjectRef{Role: "page", DXFElement: objectRefDXFElement("page"), DXFReference: objectRefDXFReference("page"), OI: int64(header.OI), Version: parseInt(columns["VERSION"]), DisplayVersion: displayVersion(parseInt(columns["VERSION"])), Name: columns["NAME"], Status: parseInt(columns["VERSION_STATUS"]), StatusLabel: VersionStatusLabel(parseInt(columns["VERSION_STATUS"]))}
	return ObjectDescription{Kind: "page", Table: "MESSAGE", Mode: mode, Object: object, Columns: columns}, header, stats, nil
}

func (s Store) VariableDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	result, header, stats, err := s.loadVariableHeaderDescription(ctx, model, name, mode)
	if err != nil {
		return result, stats, err
	}
	details, err := s.variableDetails(ctx, result.Object, result.Columns, header.Scalars(), mode)
	if err != nil {
		return result, stats, err
	}
	result.Variable = &details
	return result, stats, nil
}

func (s Store) loadVariableHeaderDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, *designmodel.VariableHeader, designmodel.LoadStats, error) {
	lookupLabel := name
	var header *designmodel.VariableHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.VariableByOI(ctx, oi, designmodel.VersionMode(mode))
	} else {
		header, stats, err = model.VariableByName(ctx, name, designmodel.VersionMode(mode))
	}
	if err != nil {
		return ObjectDescription{}, nil, stats, err
	}
	if header == nil {
		return ObjectDescription{}, nil, stats, notFoundf("variable %q not found for mode %q", lookupLabel, mode)
	}
	// Variable settings distinguish an unread column from a returned empty one.
	// Keep every key and preserve text/Memo/Blob whitespace, unlike other views.
	columns := descriptionReadColumns(header.ReadFields())
	object := ObjectRef{Role: "variable", DXFElement: objectRefDXFElement("variable"), DXFReference: objectRefDXFReference("variable"), OI: int64(header.OI), Version: parseInt(columns["VERSION"]), DisplayVersion: displayVersion(parseInt(columns["VERSION"])), Name: columns["NAME"], Status: parseInt(columns["VERSION_STATUS"]), StatusLabel: VersionStatusLabel(parseInt(columns["VERSION_STATUS"]))}
	return ObjectDescription{Kind: "variable", Table: "E_VARIABLE", Mode: mode, Object: object, Columns: columns}, header, stats, nil
}

func descriptionReadColumns(fields rowstore.Row) map[string]string {
	columns := make(map[string]string, len(fields))
	for column, value := range fields {
		text, ok := value.Text()
		if !ok {
			text, ok = value.Memo()
		}
		if !ok {
			if blob, present := value.Blob(); present {
				text = string(blob)
			} else {
				text = value.ReadText()
			}
		}
		columns[column] = text
	}
	return columns
}

func (s Store) DataFileDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.objectDescription(ctx, name, mode, "data_file")
}

// DataFileDescriptionPage describes one data file and one page of its layout.
// An offset with no limit asks for the default page, which is the whole layout
// only when the layout is no larger than that page.
func (s Store) DataFileDescriptionPage(ctx context.Context, name, mode string, offset, limit int) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.objectDescriptionPage(ctx, name, mode, "data_file", dataFileLayoutPage{Offset: offset, Limit: limit})
}

func (s Store) OutputQueueDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.objectDescription(ctx, name, mode, "output_queue")
}

func (s Store) LibraryComponentDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "library_component", "LIBRARYCOMPONENT", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "library-component"
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "component_type", column: "COMPTYPE"},
		{name: "locked_size", column: "SIZE_LOCKED"},
		{name: "locked_rotation", column: "ROTATION_LOCKED"},
		{name: "locked_rule", column: "RULE_LOCKED"},
		{name: "locked_position", column: "POS_LOCKED"},
		{name: "locked_position_x", column: "POS_HORIZ"},
		{name: "locked_position_y", column: "POS_VERT"},
		{name: "page_count", column: "NUM_PAGES"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: libraryComponentEnumLabel(property.column, value),
			})
		}
	}
	if ref := objectRefPropertyValue(result.Columns["STYLESHEET_OI"], details.References, "style_sheet"); ref != "" {
		details.Properties = append(details.Properties, ObjectProperty{Name: "stylesheet", Value: ref})
	}
	if ref := objectRefPropertyValue(result.Columns["RULE_OI"], details.References, "usage_rule"); ref != "" {
		details.Properties = append(details.Properties, ObjectProperty{Name: "usage_rule", Value: ref})
	}
	components, err := s.componentRefsForOwnerVersion(ctx, result.Object.OI, result.Object.Version, "87")
	if err != nil {
		return result, err
	}
	details.Components, err = s.contentComponents(ctx, components, 0, 0, 0, map[string]bool{})
	if err != nil {
		return result, err
	}
	details.DecodedContent, err = s.libraryComponentContentDecode(ctx, result.Object.OI, result.Object.Version)
	if err != nil {
		return result, err
	}
	// A component places this library component by naming it in LIBCOMP_OI. The detail
	// list stays the bounded read it always was, with the content fields that read
	// projects; the used-by list asks for every placement, the way `object where-used`
	// does, and names every object whose published version still places it.
	placedBy, placedByTruncated, allPlacedBy, err := describeComponentUseFamily(func(bound int) ([]ComponentUse, bool, error) {
		return s.componentUsesByRef(ctx, "LIBCOMP_OI", result.Object.OI, mode, bound)
	})
	if err != nil {
		return result, err
	}
	details.addComponentUses(placedBy, placedByTruncated)
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.describeUsedBy(ctx, result.Object.OI, "LIBRARYCOMPONENT", nil,
		[]describeComponentUseRead{{uses: allPlacedBy, role: WhereUsedComponent}})
	if err != nil {
		return result, err
	}
	result.Details = &details
	return result, nil
}

func objectRefPropertyValue(rawOI string, refs []ObjectRef, role string) string {
	oi := parseInt(rawOI)
	if oi == 0 {
		return "0|"
	}
	for _, ref := range refs {
		if ref.Role != role || ref.OI != oi {
			continue
		}
		return strings.TrimSpace(strconv.FormatInt(ref.OI, 10) + "|" + ref.Name)
	}
	return strconv.FormatInt(oi, 10) + "|"
}

func (s Store) RuleDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "rule", "LIBRARYRULE", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "usage-rule"
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "owner_type", column: "OWNER_TN"},
		{name: "advanced", column: "ADVANCED"},
		{name: "max_copies", column: "MAXCOPIES"},
		{name: "watch_level", column: "WATCHLEVEL"},
		{name: "code_trace", column: "TRACELEVEL"},
		{name: "default_include", column: "DEFAULTINCLUDE"},
		{name: "in_library", column: "INLIBRARY"},
		{name: "live_data_execution", column: "LDEXECUTION"},
		{name: "condition_variable_oi", column: "CONDVAROI"},
		{name: "condition_bit", column: "CONDBIT"},
		{name: "condition_value", column: "CONDVALUE"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: ruleEnumLabel(property.column, value),
			})
		}
	}
	if err := s.enrichRuleObjectPropertyRefs(ctx, details.Properties); err != nil {
		return result, err
	}
	if varOI := parseInt(result.Columns["CONDVAROI"]); varOI != 0 {
		ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "condition_variable", varOI)
		if err != nil {
			return result, err
		}
		details.References = append(details.References, ref)
	}
	if condition, err := s.ruleConditionText(ctx, sql.NullString{String: result.Columns["CONDVAROI"], Valid: result.Columns["CONDVAROI"] != ""}, sql.NullString{String: result.Columns["CONDBIT"], Valid: result.Columns["CONDBIT"] != ""}, sql.NullString{String: result.Columns["CONDVALUE"], Valid: result.Columns["CONDVALUE"] != ""}); err != nil {
		return result, err
	} else {
		details.ConditionText = condition
	}
	ruleRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, RelationTable: "LIBRARYRULE_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "rule_variable_reference"},
		{Owners: []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, RelationTable: "LIBRARYRULE_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "rule_function_reference"},
	})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, ruleRefs...)
	if content, err := s.ruleDXFContent(ctx, result.Columns); err != nil {
		return result, err
	} else {
		details.DXFRuleContent = content
	}
	// A component holds a rule of its own in RULE_OI and reaches a rule list through
	// its rows of COMPONENT_X_RULE. COMPONENT.MANYRULE_OI holds that list's OI, so it
	// is never matched against the rule's OI. Each family publishes its bounded detail
	// rows, and asks for every row of the family when that list stops, so the
	// used-by list names every object whose published version still names the rule.
	ruleUses, ruleUsesTruncated, allRuleUses, err := describeComponentUseFamily(func(bound int) ([]ComponentUse, bool, error) {
		return s.componentUsesByRef(ctx, "RULE_OI", result.Object.OI, mode, bound)
	})
	if err != nil {
		return result, err
	}
	details.addComponentUses(ruleUses, ruleUsesTruncated)
	contentRuleUses, contentRuleUsesTruncated, allContentRuleUses, err := describeComponentUseFamily(func(bound int) ([]ComponentUse, bool, error) {
		return s.componentUsesByRelation(ctx, "COMPONENT_X_RULE", "RULE_OI", "content_rule_reference", result.Object.OI, mode, bound)
	})
	if err != nil {
		return result, err
	}
	details.addComponentUses(contentRuleUses, contentRuleUsesTruncated)
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.describeUsedBy(ctx, result.Object.OI, "LIBRARYRULE", []SupportObjectUse{
		{Kind: "document", Table: "DOCUMENT", Column: "RULE_OI", Role: "document_rule"},
		{Kind: "page", Table: "MESSAGE", Column: "RULE_OI", Role: "page_rule"},
		{Kind: "section", Table: "SECTION", Column: "RULE_OI", Role: "section_rule"},
		{Kind: "data_file", Table: "EX_DATAFILE", Column: "RULE_OI", Role: "data_file_rule"},
		{Kind: "banner_page", Table: "BANNER_PAGE", Column: "RULE_OI", Role: "banner_page_rule"},
		{Kind: "design_layer", Table: "DESIGN_LAYER", Column: "RULE_OI", Role: "design_layer_rule"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "RULE_OI", Role: "output_queue_rule"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "BREAK_RULE_OI", Role: "output_queue_break_rule"},
		storageObjectUse("library_component_rule", "library_component", "library_component_rule_reference"),
		{Kind: "library_component", Table: "LIBRARYCOMPONENT", Column: "RULE_OI", Role: "library_component_rule_direct"},
	}, []describeComponentUseRead{
		{uses: allRuleUses, role: WhereUsedRule},
		{uses: allContentRuleUses, role: WhereUsedRule},
	})
	if err != nil {
		return result, err
	}
	result.Details = &details
	return result, nil
}

func (s Store) ruleDXFContent(ctx context.Context, columns map[string]string) (string, error) {
	if text := strings.TrimSpace(descriptionLibraryRuleScalars(columns).DescriptionSource()); text != "" {
		return text, nil
	}
	varOI := parseInt(columns["CONDVAROI"])
	condValue := strings.TrimSpace(columns["CONDVALUE"])
	operator := ruleDXFConditionOperator(repositoryBoolCode(columns["CONDBIT"]))
	if varOI == 0 || condValue == "" || operator == "" {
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
	dataType, err := s.lookupVariableElementDataType(ctx, varOI)
	if err != nil {
		return "", err
	}
	action := "INCLUDE"
	if repositoryBoolCode(columns["DEFAULTINCLUDE"]) != 0 {
		action = "EXCLUDE"
	}
	return "IF(" + varName + " " + operator + " " + formatDXFRuleValue(condValue, dataType) + ") THEN\n     " + action + "\nENDIF", nil
}

func (s Store) lookupVariableElementDataType(ctx context.Context, oi int64) (int64, error) {
	exists, err := s.tableExists(ctx, "E_VARIABLE")
	if err != nil || !exists {
		return 0, err
	}
	columnSet, err := s.tableColumnSet(ctx, "E_VARIABLE")
	if err != nil {
		return 0, err
	}

	if !columnSet["ELEMDATATYPE"] {
		return 0, nil
	}
	rows, err := s.sourceMetadataRows(ctx, "E_VARIABLE", rowstore.Projection{Fields: []string{"ELEMDATATYPE"}, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues([]int64{oi})}}, Order: []rowstore.OrderTerm{{Column: "VERSION", Descending: true}}, Limit: 1})
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	row := rows[0]
	return parseInt(row["ELEMDATATYPE"]), nil
}

func ruleDXFConditionOperator(code int64) string {
	switch code {
	case 1:
		return "="
	default:
		return ""
	}
}

func formatDXFRuleValue(value string, dataType int64) string {
	value = strings.TrimSpace(value)
	if dataType == 1 || dataType == 2 {
		return value
	}
	if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
		return value
	}
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}

func (s Store) enrichRuleObjectPropertyRefs(ctx context.Context, properties []ObjectProperty) error {
	for i := range properties {
		if properties[i].Name != "condition_variable_oi" {
			continue
		}
		oi := parseInt(properties[i].Value)
		if oi == 0 {
			continue
		}
		name, err := s.lookupNameByOI(ctx, "E_VARIABLE", oi)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		properties[i].Code = properties[i].Value
		properties[i].Label = name
	}
	return nil
}

func (s Store) FunctionDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "function", "EFUNCTION", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "function"
	details.CodeText = descriptionFunctionScalars(result.Columns).DescriptionSource()
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "function_type", column: "EFUNCTIONTYPE"},
		{name: "return_data_type", column: "EDATATYPE"},
		{name: "trace_level", column: "ETRACELEVEL"},
		{name: "static", column: "BSTATIC"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: functionEnumLabel(property.column, value),
			})
		}
	}
	if strings.TrimSpace(details.CodeText) != "" {
		details.Properties = append(details.Properties, ObjectProperty{
			Name:  "code_length",
			Value: strconv.Itoa(utf8.RuneCountInString(details.CodeText)),
		})
		if calls := extractFunctionCalls(details.CodeText); len(calls) > 0 {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  "function_calls",
				Value: strings.Join(calls, ", "),
			})
		}
	}
	details.Arguments, err = s.functionArguments(ctx, result.Object.OI, result.Object.Version)
	if err != nil {
		return result, err
	}
	fileRefs, err := s.supportObjectReferences(ctx, "EFUNC_X_FILE", result.Object.OI, result.Object.Version, "data_file", "EX_DATAFILE", "function_file")
	if err != nil {
		return result, err
	}
	details.References = append(details.References, fileRefs...)
	functionRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, RelationTable: "EFUNC_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "function_variable_reference"},
		{Owners: []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, RelationTable: "EFUNC_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "function_call_reference"},
	})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, functionRefs...)
	varOIs, err := s.refOwnerOIs(ctx, "E_VAR_X_FUNC", "REF_OI", result.Object.OI)
	if err != nil {
		return result, err
	}
	validationVarOIs, err := s.refObjectOIs(ctx, "E_VARIABLE", "VALFUNC_OI", result.Object.OI)
	if err != nil {
		return result, err
	}
	varOIs = append(varOIs, validationVarOIs...)
	details.UsedByVars, err = s.resolveOIs(ctx, "variable", "E_VARIABLE", varOIs)
	if err != nil {
		return result, err
	}
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.supportObjectUsedBy(ctx, result.Object.OI, []SupportObjectUse{
		{Kind: "variable", Table: "E_VARIABLE", RelationTable: "E_VAR_X_FUNC", Role: "formula_function_variable"},
		{Kind: "variable", Table: "E_VARIABLE", Column: "VALFUNC_OI", Role: "validation_function_variable"},
		{Kind: "rule", Table: "LIBRARYRULE", RelationTable: "LIBRARYRULE_X_FUNC", Role: "rule_function_reference"},
		{Kind: "function", Table: "EFUNCTION", RelationTable: "EFUNC_X_FUNC", Role: "function_call_reference"},
		storageObjectUse("library_component_function", "library_component", "library_component_function_reference"),
		{Kind: "page", Table: "MESSAGE", Column: "INIT_FUNCTION_OI", Role: "page_init_function"},
		{Kind: "page", Table: "MESSAGE", Column: "VALIDATE_FUNC_OI", Role: "page_validate_function"},
	})
	if err != nil {
		return result, err
	}
	// A component calls a function in its rows of COMPONENT_X_FUNC; its
	// MANYFUNC_OI names that list, not a function.
	contentFunctionUses, contentFunctionTruncated, err := s.componentUsesByRelation(ctx, "COMPONENT_X_FUNC", "FUNCTION_OI", "content_function_reference", result.Object.OI, mode, componentUseBound)
	if err != nil {
		return result, err
	}
	details.addComponentUses(contentFunctionUses, contentFunctionTruncated)
	result.Details = &details
	return result, nil
}

func (s Store) functionArguments(ctx context.Context, oi, version int64) ([]FunctionArgument, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("FUNCTION arguments require the shared read model")
	}
	predicate := messageOwnerPredicate(oi, version)
	if len(predicate) == 0 {
		return nil, nil
	}
	columns, err := s.functionArgumentColumns(ctx)
	if err != nil {
		return nil, err
	}
	rows, _, _, err := s.readModel.FunctionArguments(ctx, rowstore.Projection{Predicate: predicate, Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}}}, false, columns)
	if err != nil {
		return nil, err
	}
	var result []FunctionArgument
	for _, row := range rows {
		item := FunctionArgument{Seq: parseInt(row.Text("SEQ_NUM")), RefOI: row.Text("REF_OI"), Name: row.Text("ARGNAME"), PassMethodCode: row.Text("PASSMETHOD"), DataTypeCode: row.Text("EDATATYPE"), DefaultValue: row.Text("STRDEFAULT")}
		item.PassMethod = functionArgumentPassMethodLabel(item.PassMethodCode)
		item.DataType = functionEnumLabel("EDATATYPE", item.DataTypeCode)
		// BARRAY and BOPTIONAL are catalog bits, so they read as the published
		// boolean rather than a stored 0/1 code.
		item.IsArray = truthyDBValue(row.Text("BARRAY"))
		item.IsOptional = truthyDBValue(row.Text("BOPTIONAL"))
		result = append(result, item)
	}
	return result, nil
}

func functionArgumentPassMethodLabel(code string) string {
	switch strings.TrimSpace(code) {
	case "0":
		return "by-reference"
	case "1":
		return "by-value"
	default:
		return ""
	}
}

func (s Store) FieldDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "field", "FORM_FIELD", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "field"
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "form_frame_type", column: "EFRAMETYPE"},
		{name: "line_color", column: "LINECOLOR"},
		{name: "line_color_type", column: "LINECOLORTYPE"},
		{name: "line_width", column: "ILINEWIDTH"},
		{name: "fill_color", column: "FILLCOLOR"},
		{name: "fill_color_type", column: "FILLCOLORTYPE"},
		{name: "spacing", column: "ISPACING"},
		{name: "form_height", column: "IHEIGHT"},
		{name: "form_width", column: "IWIDTH"},
		{name: "fill", column: "BFILL"},
		{name: "auto_size", column: "BAUTOSIZE"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: fieldEnumLabel(property.column, value),
			})
		}
	}
	// A component holds a field in its rows of COMPONENT_X_FIELD; its MANYFIELD_OI
	// names that list, not a field.
	contentFieldUses, contentFieldTruncated, err := s.componentUsesByRelation(ctx, "COMPONENT_X_FIELD", "REF_OI", "content_field_reference", result.Object.OI, mode, componentUseBound)
	if err != nil {
		return result, err
	}
	details.addComponentUses(contentFieldUses, contentFieldTruncated)
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.supportObjectUsedBy(ctx, result.Object.OI, supportUsedBy("form_field"))
	if err != nil {
		return result, err
	}
	result.Details = &details
	return result, nil
}

func (s Store) EditablePropertyDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "editable_property", "EDITABLE_PROPERTY", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	variableRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{{
		Owners:        []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}},
		RelationTable: "ED_PROP_X_VAR",
		Kind:          "variable",
		TargetTable:   "E_VARIABLE",
		Role:          "editable_property_variable",
	}})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, variableRefs...)
	fieldRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{{
		Owners:        []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}},
		RelationTable: "ED_PROP_X_FIELD",
		Kind:          "field",
		TargetTable:   "FORM_FIELD",
		Role:          "editable_property_field",
	}})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, fieldRefs...)
	functionRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{{
		Owners:        []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}},
		RelationTable: "ED_PROP_X_FUNC",
		Kind:          "function",
		TargetTable:   "EFUNCTION",
		Role:          "editable_property_function",
	}})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, functionRefs...)
	roleRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{{
		Owners:        []objectVersion{{OI: result.Object.OI, Version: result.Object.Version}},
		RelationTable: "ED_PROP_X_IROLE",
		Kind:          "internal_role",
		TargetTable:   "INTERACTIVE_ROLE",
		Role:          "editable_property_internal_role",
	}})
	if err != nil {
		return result, err
	}
	details.References = append(details.References, roleRefs...)
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.supportObjectUsedBy(ctx, result.Object.OI, supportUsedBy("editable_property"))
	if err != nil {
		return result, err
	}
	result.Details = &details
	return result, nil
}

func (s Store) HyperlinkAnchorDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "hyperlink_anchor", "HYPERLINK_ANCHOR", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "hyperlink-anchor"
	// A component names a hyperlink anchor in its rows of COMPONENT_X_HYPER; its
	// MANYHYPER_OI names that list, not an anchor.
	relationUses, relationUsesTruncated, err := s.componentUsesByRelation(ctx, "COMPONENT_X_HYPER", "HYPERLINK_ANCH_OI", "content_hyperlink_anchor_reference", result.Object.OI, mode, componentUseBound)
	if err != nil {
		return result, err
	}
	details.addComponentUses(relationUses, relationUsesTruncated)
	libraryUses, libraryUsesTruncated, err := s.supportObjectUsedBy(ctx, result.Object.OI, supportUsedBy("hyperlink_anchor"))
	if err != nil {
		return result, err
	}
	details.UsedByObjects = append(details.UsedByObjects, libraryUses...)
	details.UsedByObjectsTruncated = details.UsedByObjectsTruncated || libraryUsesTruncated
	result.Details = &details
	return result, nil
}

// FolderDescription is a published view over the model's projected header,
// folder graph and stored-row counts.
func (s Store) FolderDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	header, stats, err := s.selectFolderHeader(ctx, model, name)
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	object := ObjectRef{
		Role:         "folder",
		DXFElement:   objectRefDXFElement("folder"),
		DXFReference: objectRefDXFReference("folder"),
		OI:           int64(header.OI),
		Name:         header.Name.ReadText(),
	}
	// A folder row stores no lifecycle code: a folder whose FOLDER_OI is the
	// Trashcan folder is in the Trashcan.
	stateFromFolderLink(&object, "FOLDER", header.StoredFields())
	details, detailStats, err := s.folderDetails(ctx, object, header)
	mergeReadStats(&stats, detailStats)
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	return ObjectDescription{
		Kind:   "folder",
		Table:  "FOLDER",
		Mode:   mode,
		Object: object,
		Folder: &details,
	}, stats, nil
}

func (s Store) StyleSheetDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "style_sheet",
		Table:           "STYLE_SHEET",
		TypeColumns:     []string{"STYLECONTROL", "ENFORCED"},
		PropertyColumns: []string{"STYLECONTROL", "ENFORCED"},
		RefColumns: map[string]SupportObjectRef{
			// DEFAULTSTYLE_OI is a STYLES number, not a STYLE_SHEET number: its values name
			// a style the sheet's own STYLE_USE rows carry, and no reference is registered at
			// STYLE_SHEET for this column.
			"DEFAULTSTYLE_OI": {Kind: "style", Table: "STYLES", Role: "default_style"},
		},
		UsedBy: []SupportObjectUse{
			{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_STYLESHEET", Role: "application_style_sheet"},
			{Kind: "page", Table: "MESSAGE", Column: "STYLESHEET_OI", Role: "page_style_sheet"},
			{Kind: "page_template", Table: "PAGETEMPLATE", Column: "STYLESHEET_OI", Role: "page_template_style_sheet"},
			{Kind: "page_template", Table: "PAGETEMPLATE", Column: "DEFSTYLESHEET_OI", Role: "page_template_default_style_sheet"},
			{Kind: "template", Table: "E_TEMPLATE", Column: "STYLESHEET_OI", Role: "template_style_sheet"},
			{Kind: "template", Table: "E_TEMPLATE", Column: "DEFSTYLESHEET_OI", Role: "template_default_style_sheet"},
			{Kind: "message_type", Table: "MESSAGETYPE", Column: "DEFSTYLESHEET_OI", Role: "message_type_default_style_sheet"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	result.Details.StyleUses, err = s.styleUses(ctx, result.Object)
	return result, err
}

func (s Store) StyleDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "style",
		Table:           "STYLES",
		TypeColumns:     []string{"SCOPE", "SUBTYPE"},
		PropertyColumns: []string{"SCOPE", "SUBTYPE"},
		RefColumns: map[string]SupportObjectRef{
			"NEXTSTYLE_OI": {Kind: "style", Table: "STYLES", Role: "next_style"},
		},
	})
}

func (s Store) CascadingStyleSheetDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "cascading_stylesheet",
		Table:           "CASCADING_STYLE",
		TypeColumns:     []string{"STORAGE_TYPE", "INSERTION_TYPE"},
		PropertyColumns: []string{"STORAGE_TYPE", "INSERTION_TYPE", "TEST_FILE_NAME", "PROD_FILE_NAME"},
		ContentColumn:   "STORED_CSS",
		RefColumns: map[string]SupportObjectRef{
			"RULE_OI":          {Kind: "rule", Table: "LIBRARYRULE", Role: "usage_rule"},
			"FILE_NAME_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "file_name_variable"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	result.Details.ContentText = result.Columns["STORED_CSS"]
	return result, nil
}

func (s Store) PaperTypeDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "paper_type",
		Table:           "E_PAPERTYPE",
		TypeColumns:     []string{"WEIGHT_SEL_TYPE", "WEIGHT_UOM", "COLORTYPE"},
		PropertyColumns: []string{"SIZE_X", "SIZE_Y", "WEIGHT_AMT", "WEIGHT_UOM", "WEIGHT_SEL_TYPE", "FORM", "COLOR", "COLORTYPE", "METAFORM", "PSFORM", "PCLFORM", "HTMLBACKGROUND", "HTMLBACKPOSITION", "NUPCOUNT", "MEDIASOURCE", "FORMDEFNUP", "VDXMEDIA", "DUPLEXSUFFIX", "PDFVTMEDIA"},
		RefColumns: map[string]SupportObjectRef{
			"WEIGHT_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "weight_variable"},
		},
	})
}

func (s Store) PageTemplateDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:             "page_template",
		Table:            "PAGETEMPLATE",
		TypeColumns:      []string{"PAGEORIENTATION", "PAGEPLACEMENT", "FRAMETYPE"},
		PropertyColumns:  []string{"PAGEORIENTATION", "DUPLEX", "FLOWMARGIN", "PAGEPLACEMENT", "ENABLECHECKSUM", "TOPFLOWMARGIN", "RESTRICTFONTS", "RESTRICTVARS", "RESTRICTGROUPS", "OBJADD", "OBJMOVE", "OBJRESIZE", "OBJROTATE", "OBJDYNAMIC", "OBJRULE", "OBJDELETE", "USESYSTEMDESIGN", "DESIGNRES", "DEFAULTFONT", "DEFAULTFONTSIZE", "DEFAULTFONTBOLD", "DEFAULTFONTITALIC", "DEFAULTTAB"},
		ContentColumn:    "THUMBNAIL",
		ComponentOwnerTN: "175",
		RefColumns: map[string]SupportObjectRef{
			"PAPERTYPE_OI":     {Kind: "paper_type", Table: "E_PAPERTYPE", Role: "paper_type"},
			"PAPERTYPE_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "paper_type_variable"},
			"STYLESHEET_OI":    {Kind: "style_sheet", Table: "STYLE_SHEET", Role: "style_sheet"},
			"DEFSTYLESHEET_OI": {Kind: "style_sheet", Table: "STYLE_SHEET", Role: "default_style_sheet"},
			"MESSAGETYPE_OI":   {Kind: "message_type", Table: "MESSAGETYPE", Role: "message_type"},
		},
		UsedBy: []SupportObjectUse{
			{Kind: "page", Table: "MESSAGE", Column: "PGTEMPLATE_OI", Role: "page_template"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	refs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_variable", "variable", "page_template_variable"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_style", "style", "page_template_style_reference"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_barcode", "barcode", "page_template_barcode"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_named_color", "named_color", "page_template_named_color"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_color_family", "color_family", "page_template_color_family"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "page_template_font", "font", "page_template_font"),
	})
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, refs...)
	result.Details.DecodedContent, err = s.pageTemplateContentDecode(ctx, result.Object.OI, result.Object.Version)
	return result, err
}

func (s Store) TemplateDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "message_template",
		Table:           "E_TEMPLATE",
		TypeColumns:     []string{"FRAMETYPE", "DUPLEX"},
		PropertyColumns: []string{"FRAMETYPE", "DUPLEX", "CANSUBDIVIDE", "GROWTH", "MARGIN_TOP", "MARGIN_RIGHT", "MARGIN_BOTTOM", "MARGIN_LEFT", "FLOWMARGIN", "SIZE_X", "SIZE_Y", "MUSTMATCHFRAME", "USESYSTEMDESIGN", "DESIGNRES", "DEFAULTFONT", "DEFAULTFONTSIZE", "DEFAULTFONTBOLD", "DEFAULTFONTITALIC", "DEFAULTTAB", "RESTRICTVARS", "RESTRICTGROUPS", "RESTRICTFONTS", "OBJADD", "OBJMOVE", "OBJRESIZE", "OBJROTATE", "OBJDYNAMIC", "OBJRULE", "OBJDELETE"},
		ContentColumn:   "THUMBNAIL",
		RefColumns: map[string]SupportObjectRef{
			"STYLESHEET_OI":    {Kind: "style_sheet", Table: "STYLE_SHEET", Role: "style_sheet"},
			"DEFSTYLESHEET_OI": {Kind: "style_sheet", Table: "STYLE_SHEET", Role: "default_style_sheet"},
			"MESSAGETYPE_OI":   {Kind: "message_type", Table: "MESSAGETYPE", Role: "message_type"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	refs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "template_barcode", "barcode", "template_barcode"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "template_variable", "variable", "template_variable"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "template_named_color", "named_color", "template_named_color"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "template_color_family", "color_family", "template_color_family"),
		storageResourceRelation([]objectVersion{{OI: result.Object.OI, Version: result.Object.Version}}, "template_font", "font", "template_font"),
	})
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, refs...)
	return result, nil
}

// MessageTypeDescription projects the typed scalar header before shared
// reference/usage enrichment. The model releases its connection first.
func (s Store) MessageTypeDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	if mode != "latest" && mode != "approved" {
		return ObjectDescription{}, designmodel.LoadStats{}, fmt.Errorf("unsupported message type mode %q", mode)
	}
	lookupLabel := name
	var header *designmodel.MessageTypeHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.MessageTypeByOI(ctx, oi)
	} else {
		header, stats, err = model.MessageTypeByName(ctx, name)
	}
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	if header == nil {
		return ObjectDescription{}, stats, notFoundf("message_type %q not found for mode %q", lookupLabel, mode)
	}
	object := ObjectRef{Role: "message_type", DXFElement: objectRefDXFElement("message_type"), DXFReference: objectRefDXFReference("message_type"), OI: int64(header.OI), Name: header.Name.ReadText()}
	stateFromFolderLink(&object, "MESSAGETYPE", header.ReadFields())
	columns := map[string]string{}
	for column, value := range header.ReadFields() {
		if text := value.ReadText(); strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	result := ObjectDescription{Kind: "message_type", Table: "MESSAGETYPE", Mode: mode, Object: object, Columns: columns}
	details, err := s.supportObjectDetails(ctx, result, SupportObjectOptions{
		Kind:  "message_type",
		Table: "MESSAGETYPE",
		RefColumns: map[string]SupportObjectRef{
			"DEFSTYLESHEET_OI": {Kind: "style_sheet", Table: "STYLE_SHEET", Role: "default_style_sheet"},
		},
		// OUTPUT_Q_X_MESSAGE.REF_OI is registered at MESSAGE, so the queue's bundle
		// page is a page and never a message type: a queue whose page number equals this
		// message type's OI is not a user of it.
	})
	if err != nil {
		return result, stats, err
	}
	result.Details = &details
	return result, stats, nil
}

func (s Store) MetadataDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "metadata",
		Table:           "METADATA",
		TypeColumns:     []string{"SYS_METADATA_TYPE", "VALUE_DISALLOWED", "USE_IN_CONT_AUTH"},
		PropertyColumns: []string{"DEF_VALUE_TEXT", "VALUE_DISALLOWED", "SYS_METADATA_TYPE", "USE_IN_CONT_AUTH"},
		RefColumns: map[string]SupportObjectRef{
			"DEF_VALUE_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "default_value_variable"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	appendMetadataDeclarationProperties(result.Columns, result.Details)
	values, valuesTruncated, err := s.metadataAppliedValues(ctx, result.Object.OI, mode)
	if err != nil {
		return result, err
	}
	pageValues, err := s.pageComponentMetadataUses(ctx, result.Object.OI, mode)
	if err != nil {
		return result, err
	}
	values = append(values, pageValues...)
	result.Details.MetadataValues = values
	result.Details.MetadataValuesTruncated = valuesTruncated
	for _, value := range values {
		result.Details.UsedByObjects = append(result.Details.UsedByObjects, ObjectRef{
			Role:           value.Role,
			DXFElement:     objectRefDXFElement(value.OwnerKind),
			DXFReference:   objectRefDXFReference(value.OwnerKind),
			OI:             value.OwnerOI,
			Version:        value.OwnerVersion,
			DisplayVersion: value.OwnerDisplayVersion,
			Name:           value.OwnerName,
		})
	}
	return result, nil
}

// pageComponentMetadataUses reads the page components that carry a value for a
// metadata declaration, at every page version the selected mode admits. See
// metadataAppliedValues for why the mode filters versions rather than picking
// one.
func (s Store) pageComponentMetadataUses(ctx context.Context, metadataOI int64, mode string) ([]MetadataValueUse, error) {
	exists, err := s.tableExists(ctx, "MESSAGE_X_COMPMETA")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.messageRelationRows(ctx, "MESSAGE_X_COMPMETA", []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "VALUE_TEXT", "VALUE_VARIABLE_OI"}, messageReferencePredicate(metadataOI), []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}})
	if err != nil {
		return nil, err
	}
	var result []MetadataValueUse
	var variableOIs []int64
	for _, row := range rows {
		owner, err := row.Integer("OWNER_OI", false)
		if err != nil {
			return nil, err
		}
		version, err := row.Integer("OWNER_VERSION", false)
		if err != nil {
			return nil, err
		}
		seq, err := row.Integer("SEQ_NUM", false)
		if err != nil {
			return nil, err
		}
		result = append(result, MetadataValueUse{Role: "page_component_metadata", OwnerKind: "page", OwnerDXFElement: "page", OwnerDXFReference: "page", OwnerOI: owner, OwnerVersion: version, OwnerDisplayVersion: displayVersion(version), Seq: seq, ValueText: row.Text("VALUE_TEXT"), MetadataOI: metadataOI})
		variableOIs = append(variableOIs, parseInt(row.Text("VALUE_VARIABLE_OI")))
	}
	ownerOIs := make([]int64, 0, len(result))
	for _, item := range result {
		ownerOIs = append(ownerOIs, item.OwnerOI)
	}
	if err := s.prefetchObjectRefs(ctx, "page", "MESSAGE", ownerOIs); err != nil {
		return result, err
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", variableOIs); err != nil {
		return result, err
	}
	// The relation names an exact page version, so the mode is answered by
	// reading that version's status rather than by resolving the page. The
	// owner name still comes from lookupObjectRef, which is identity rather
	// than version.
	owners := make([]relationOwner, 0, len(result))
	for _, item := range result {
		owners = append(owners, relationOwner{OI: item.OwnerOI, Version: item.OwnerVersion})
	}
	_, excluded, err := s.relationOwnerRefs(ctx, owners, pageComponentOwnerTables, mode)
	if err != nil {
		return result, err
	}
	selected := make([]MetadataValueUse, 0, len(result))
	for i := range result {
		if excluded[relationOwnerKey(owners[i])] {
			continue
		}
		owner, err := s.lookupObjectRef(ctx, "page", "MESSAGE", "page_component_metadata", result[i].OwnerOI)
		if err != nil {
			return result, err
		}
		result[i].OwnerName = owner.Name
		if oi := variableOIs[i]; oi != 0 {
			ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "page_component_metadata_value", oi)
			if err != nil {
				return result, err
			}
			result[i].ValueVariable = &ref
		}
		selected = append(selected, result[i])
	}
	return selected, nil
}

// scanPageComponentMetadataUses drains the relation cursor and closes it
// before the pages and value variables it names are read.
func appendMetadataDeclarationProperties(columns map[string]string, details *LibraryObject) {
	if details == nil {
		return
	}
	details.Properties = append(details.Properties, ObjectProperty{
		Name:  "default_value",
		Value: columns["DEF_VALUE_TEXT"],
	})
	if value, ok := columns["VALUE_DISALLOWED"]; ok {
		details.Properties = append(details.Properties, ObjectProperty{
			Name:  "no_value",
			Value: value,
			Code:  value,
			Label: boolCodeLabel(value),
		})
	}
}

// NamedFlowDescription projects a typed header, then runs the shared
// component and page-frame enrichment. The model closes its read transaction
// first, so enrichment also works with one Access connection.
func (s Store) NamedFlowDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	lookupLabel := name
	var header *designmodel.NamedFlowHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.NamedFlowByOI(ctx, oi, designmodel.VersionMode(mode))
	} else {
		header, stats, err = model.NamedFlowByName(ctx, name, designmodel.VersionMode(mode))
	}
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	if header == nil {
		return ObjectDescription{}, stats, notFoundf("named_flow %q not found for mode %q", lookupLabel, mode)
	}
	object := ObjectRef{Role: "named_flow", DXFElement: objectRefDXFElement("named_flow"), DXFReference: objectRefDXFReference("named_flow"), OI: int64(header.OI), Name: header.Name.ReadText()}
	columns := map[string]string{}
	for column, value := range header.ReadFields() {
		if text := value.ReadText(); strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	// A row that stores no status code still publishes the label its family
	// gives an unrecorded one, the way `object list` publishes it.
	if status, label := rowStatus("NAMED_FLOW", columns); label != "" {
		object.Status = status
		object.StatusLabel = label
	}
	result := ObjectDescription{Kind: "named_flow", Table: "NAMED_FLOW", Mode: mode, Object: object, Columns: columns}
	details, err := s.supportObjectDetails(ctx, result, SupportObjectOptions{Kind: "named_flow", Table: "NAMED_FLOW"})
	if err != nil {
		return result, stats, err
	}
	result.Details = &details
	return result, stats, nil
}

// metadataAppliedValues reads the objects that carry a value for a metadata
// declaration, at every owner version the selected mode admits.
//
// Unlike the placement reads, this list reports each owner version as its own
// entry rather than resolving to one, which is the right shape here: a value
// applied at v1 and changed at v2 is two facts, not one superseded by another.
// What the mode decides is which of those versions are in scope at all, the
// same way documentApplications and applicationIncludedBy use it. The read is
// bounded like every other describe "used by" list and reports whether its
// bound cut rows, so the answer says when the owners listed are not all of
// them.
func (s Store) metadataAppliedValues(ctx context.Context, metadataOI int64, mode string) ([]MetadataValueUse, bool, error) {
	for _, table := range []string{"OBJECT_X_METADATA", "METADATA"} {
		exists, err := s.tableExists(ctx, table)
		if err != nil || !exists {
			return nil, false, err
		}
	}
	for _, column := range []string{"OWNER_TN", "OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI"} {
		hasColumn, err := s.tableHasColumn(ctx, "OBJECT_X_METADATA", column)
		if err != nil || !hasColumn {
			return nil, false, err
		}
	}
	result, variableOIs, truncated, err := s.metadataAppliedValueRows(ctx, metadataOI, mode, componentUseBound)
	if err != nil {
		return nil, false, err
	}
	owners := metadataOwnersOf(result)
	resolved, excluded, err := s.relationOwnerRefs(ctx, owners, metadataOwnerTables, mode)
	if err != nil {
		return result, truncated, err
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", variableOIs); err != nil {
		return result, truncated, err
	}
	selected := make([]MetadataValueUse, 0, len(result))
	for i := range result {
		key := relationOwnerKey(owners[i])
		if excluded[key] {
			continue
		}
		applyMetadataOwner(resolved[key], &result[i].OwnerName,
			&result[i].OwnerDXFElement, &result[i].OwnerDXFReference,
			&result[i].OwnerVersion, &result[i].OwnerDisplayVersion)
		if oi := variableOIs[i]; oi != 0 {
			ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "metadata_value_variable", oi)
			if err != nil {
				return result, truncated, err
			}
			result[i].ValueVariable = &ref
		}
		selected = append(selected, result[i])
	}
	return selected, truncated, nil
}

// metadataOwnersOf names the owner of every value in a batch, in the batch's
// own order, so the resolved owners can be applied by a straight walk.
func metadataOwnersOf(values []MetadataValueUse) []relationOwner {
	owners := make([]relationOwner, 0, len(values))
	for _, value := range values {
		owners = append(owners, relationOwner{TN: value.OwnerTN, OI: value.OwnerOI, Version: value.OwnerVersion})
	}
	return owners
}

func (s Store) LanguageDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, languageDescriptionOptions())
}

func languageDescriptionOptions() SupportObjectOptions {
	return SupportObjectOptions{
		Kind:            "language",
		Table:           "E_LANGUAGE",
		TypeColumns:     []string{"ACCESSIBILITY_LANG", "ACCESS_LANG_OPTION", "ACCESS_LANG_STRING", "LANG_SYSTEM_TAG"},
		PropertyColumns: []string{"MONTHSHORT01", "MONTHSHORT02", "MONTHSHORT03", "MONTHSHORT04", "MONTHSHORT05", "MONTHSHORT06", "MONTHSHORT07", "MONTHSHORT08", "MONTHSHORT09", "MONTHSHORT10", "MONTHSHORT11", "MONTHSHORT12", "MONTHLONG01", "MONTHLONG02", "MONTHLONG03", "MONTHLONG04", "MONTHLONG05", "MONTHLONG06", "MONTHLONG07", "MONTHLONG08", "MONTHLONG09", "MONTHLONG10", "MONTHLONG11", "MONTHLONG12", "WEEKDAYSHORT1", "WEEKDAYSHORT2", "WEEKDAYSHORT3", "WEEKDAYSHORT4", "WEEKDAYSHORT5", "WEEKDAYSHORT6", "WEEKDAYSHORT7", "WEEKDAYLONG1", "WEEKDAYLONG2", "WEEKDAYLONG3", "WEEKDAYLONG4", "WEEKDAYLONG5", "WEEKDAYLONG6", "WEEKDAYLONG7", "THOUSANDS", "MILLIONS", "BILLIONS", "DICTIONARY", "HYPHENLANG", "LOCALEXFILE", "PRODEXFILE", "LOCALCASEFILE", "PRODCASEFILE", "USCRIPT", "UDIGITS", "LANGUAGEBAR", "ACCESSIBILITY_LANG", "LANG_DBCS_MODE", "ACCESS_LANG_STRING", "LANG_SYSTEM_TAG", "ACCESS_LANG_OPTION"},
		RefColumns: map[string]SupportObjectRef{
			"ACCESS_LANG_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "accessibility_language_variable"},
		},
	}
}

func (s Store) BannerPageDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:        "banner_page",
		Table:       "BANNER_PAGE",
		TypeColumns: []string{"BANNER_TYPE", "PLACEAFTER"},
		RefColumns: map[string]SupportObjectRef{
			"PAGE_OI":      {Kind: "page", Table: "MESSAGE", Role: "page"},
			"RULE_OI":      {Kind: "rule", Table: "LIBRARYRULE", Role: "rule"},
			"CHANGEVAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "change_variable"},
		},
	})
}

func (s Store) OutputDeviceDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "output_device",
		Table:           "OUTDEV",
		TypeColumns:     []string{"PDLTYPE", "COLORTYPE", "DUPLEX", "RESOLUTION", "YRESOLUTION"},
		PropertyColumns: []string{"BINS", "PDLTYPE", "DUPLEX", "MODEL", "RESOLUTION", "YRESOLUTION", "COLORTYPE", "FILESUPPORT", "IMAGERES", "TEXTMODE", "GROUPMODE", "FONTMAPMODE", "LANGLEVEL", "PDFCOMPRESS", "PDFBINARY", "PDFOUTLINE", "INCSTDFONTS", "RASTERIZE", "COLORSPACE", "USEORIGINALIMG", "DRAWASIMAGE", "SPOTCOLORS", "SPOTCONTROL", "FORCECHARPOS", "IMAGEPROCESSING", "OPTIMIZE", "OUTFORMATMODE", "VARDISPLAYMODE", "XML_ENCODING", "TEXTPOSCALC", "TEXTPOSADJUST", "LDFONTS", "LDINCIMAGES", "LDINCDATA", "LDALLOWEDUSE", "LDENCCONTENT", "LDENCDATA", "INCLUDERESUSED", "SHOWBLACKLINES", "HTMLREVISIONS", "HTMLGRAPHICS", "COMPONENT_FORMAT", "RUN_XSLT_ENGINE", "OUTPUT_IMAGES", "USE_OBJ_STREAM", "USE_CDATA", "XML_CELL_SEP_TYPE", "XML_CELL_SEP_STR", "XML_IMG_PATH_TYPE", "XML_IMG_PATH_STR", "VERSION_COMPATIBLE", "ENABLE_ADV_METDATA", "CONTAINER_ONLY", "EMAIL_PLAIN_TEXT", "HTML_VERSION", "CSS_FILE_PREFIX", "HTML_EMAIL_ALIGN", "EXTERNALJAVASCRIPT", "HTML_PASSTHRU", "PDF_SHOW_CUST_NUM", "HTML_BGCOLORFILL", "HTML_BGCOLOR", "HTML_BGCOLORTYPE", "GEN_ASIS_MEDIANAME", "ACROFORM"},
		ContentColumn:   "CONTENT",
		RefColumns: map[string]SupportObjectRef{
			"PDFOPENPWVAR_OI":  {Kind: "variable", Table: "E_VARIABLE", Role: "pdf_open_password_variable"},
			"PDFEDITPWVAR_OI":  {Kind: "variable", Table: "E_VARIABLE", Role: "pdf_edit_password_variable"},
			"XSL_FILE_VAR_OI":  {Kind: "variable", Table: "E_VARIABLE", Role: "xsl_file_variable"},
			"PASSTHRU_VAR_OI":  {Kind: "variable", Table: "E_VARIABLE", Role: "passthrough_variable"},
			"LDDATAFILE_OI":    {Kind: "data_file", Table: "EX_DATAFILE", Role: "live_data_file"},
			"USER_ENCODING_OI": {Kind: "encoding", Table: "USER_ENCODING", Role: "output_device_encoding"},
			// OUTDEV.CONTAINER_LABEL_OI is registered at CONTAINER_LABEL.
			"CONTAINER_LABEL_OI": {Kind: "container_label", Table: "CONTAINER_LABEL", Role: "container_label"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	binRefs, err := s.supportObjectReferences(ctx, "OUTDEV_X_BINCONT", result.Object.OI, result.Object.Version, "bin_content", "BIN_CONTENTS", "output_device_bin_content")
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, binRefs...)
	// The device's character coverage, resolved through its user encoding. It
	// is on the device rather than only on the encoding because the device is
	// what an operator asks about: the question is whether this printer can
	// produce the characters the design uses.
	coverage, err := s.userEncodingCoverage(ctx, parseInt(result.Columns["USER_ENCODING_OI"]))
	if err != nil {
		return result, err
	}
	result.Details.EncodingCoverage = coverage
	return result, nil
}

func (s Store) BinContentDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "bin_content",
		Table:           "BIN_CONTENTS",
		TypeColumns:     []string{"BINS"},
		PropertyColumns: []string{"BINS", "BIN_PPD_FILE"},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	paperRefs, err := s.supportObjectReferences(ctx, "OUTDEV_X_PAPER", result.Object.OI, result.Object.Version, "paper_type", "E_PAPERTYPE", "bin_content_paper_type")
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, paperRefs...)
	return result, nil
}

func (s Store) InserterDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "inserter",
		Table:           "INSERT_DEVICE",
		TypeColumns:     []string{"BINS", "MODEL", "BINACTION", "BCSIDE1", "BCSIDE2", "BCSIDE3"},
		PropertyColumns: []string{"BINS", "MODEL", "BINACTION", "ENVWEIGHT_AMT", "ENVWEIGHT_UOM", "BCSIDE1", "BCSIDE2", "BCSIDE3", "WEIGHT_SEL_TYPE"},
		RefColumns: map[string]SupportObjectRef{
			"WEIGHT_VAR_OI": {Kind: "variable", Table: "E_VARIABLE", Role: "weight_variable"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	barcodes, err := s.supportObjectReferences(ctx, "INSERT_DEV_X_BAR", result.Object.OI, result.Object.Version, "barcode", "E_BARCODE", "inserter_barcode")
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, barcodes...)
	return result, nil
}

func (s Store) BarcodeDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:        "barcode",
		Table:       "E_BARCODE",
		TypeColumns: []string{"TYPE", "BARCODE_USE"},
		PropertyColumns: []string{
			"TYPE", "ORIENTATION", "LOCATION_X", "LOCATION_Y", "HEIGHT", "WIDTH", "BARCODE_USE",
			"MAPSTRING", "MAPBASE", "THICKBAR", "SPACEBAR", "HRITYPE", "DESIGNSTR",
			"HRI_X", "HRI_Y", "HRI_ORIENT", "HRI_RELATIVE", "HRI_BCOCA", "HRI_BCOCA_NOASTER",
			"CORNER", "DMDATATYPE", "DMERRORLEVEL", "DMBLOCKSIZE", "DMSIZEX", "DMSIZEY", "TYPETOMAKE",
			"ERRORLEVEL417", "COMPACTION417", "NUMCOLS417", "NUMROWS417", "BCOCA_CHECK_DIGIT",
			"MODULEWIDTH", "QRSYMBVERSION", "QRERRORLEVEL", "QRMASKPATTERN", "BDRAW_LINES",
			"BAR_SIZE_0", "BAR_SIZE_1", "BAR_SIZE_2", "BAR_SIZE_3",
			"SPACE_SIZE_0", "SPACE_SIZE_1", "SPACE_SIZE_2", "SPACE_SIZE_3",
		},
		RefColumns: map[string]SupportObjectRef{
			"FONT_OI":    {Kind: "font", Table: "FONT", Role: "font_face"},
			"HRIFONT_OI": {Kind: "font", Table: "FONT", Role: "hri_font_face"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	result.Details.BarcodeParts, err = s.barcodeBuildParts(ctx, result.Object)
	return result, err
}

func (s Store) SearchKeyDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:        "search_key",
		Table:       "E_LIBSEARCHKEY",
		TypeColumns: []string{"KEYTYPE", "KEYPLACEMENT", "KEYMETHOD"},
		PropertyColumns: []string{
			"KEYCLASS", "KEYNAME", "STATICVALUE", "KEYTYPE", "KEYPLACEMENT",
			"KEYPDL", "KEYMETHOD", "KEYTIMING", "WHICHPAGES", "KEYLENGTH",
			"NOTCREATEEMPTY", "INCLUDEBANNERS", "WHERE_INCLUDE",
		},
		RefColumns: map[string]SupportObjectRef{
			"VARIABLE_OI":    {Kind: "variable", Table: "E_VARIABLE", Role: "search_key_variable"},
			"PAGE_OI":        {Kind: "page", Table: "MESSAGE", Role: "search_key_page"},
			"OUTPUTQUEUE_OI": {Kind: "output_queue", Table: "OUTPUT_QUEUE", Role: "search_key_output_queue"},
		},
	})
}

func (s Store) DesignLayerDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:        "design_layer",
		Table:       "DESIGN_LAYER",
		TypeColumns: []string{"EUSE", "ELIVEVISIBILITY", "ELIVEPRINTVISIB"},
		PropertyColumns: []string{
			"EUSE", "ELIVEVISIBILITY", "ELIVEPRINTVISIB", "QUICKFIX_STATUS", "QUICKFIX_VERSION",
		},
		RefColumns: map[string]SupportObjectRef{
			"RULE_OI": {Kind: "rule", Table: "LIBRARYRULE", Role: "design_layer_rule"},
		},
		ComponentUsedBy: []string{"DESIGNLAYER_OI"},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	deviceRefs, err := s.supportObjectReferences(ctx, "DESIGN_X_OUTDEV", result.Object.OI, result.Object.Version, "output_device", "OUTDEV", "design_layer_output_device")
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, deviceRefs...)
	return result, nil
}

func (s Store) NamedColorDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "named_color",
		Table:           "NAMED_COLOR",
		TypeColumns:     []string{"ECOLORTYPE", "COLOR_TYPE"},
		PropertyColumns: []string{"ECOLORTYPE", "COLOR_TYPE", "COLORVALUE", "COLOR_NAME", "SPOT_TINT_PERC", "IS_SPOT_BASE"},
		RefColumns: map[string]SupportObjectRef{
			"COLOR_FAMILY_OI": {Kind: "color_family", Table: "COLOR_FAMILY", Role: "color_family"},
		},
	})
}

func (s Store) ColorFamilyDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	if mode != "latest" && mode != "approved" {
		return ObjectDescription{}, designmodel.LoadStats{}, fmt.Errorf("unsupported color family mode %q", mode)
	}
	lookupLabel := name
	var header *designmodel.ColorFamilyHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.ColorFamilyByOI(ctx, oi)
	} else {
		header, stats, err = model.ColorFamilyByName(ctx, name)
	}
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	if header == nil {
		return ObjectDescription{}, stats, notFoundf("color_family %q not found for mode %q", lookupLabel, mode)
	}
	columns := map[string]string{}
	for column, value := range header.ReadFields() {
		if text := value.ReadText(); strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	// The scalar view omits whitespace-only values, including NAME.
	object := ObjectRef{Role: "color_family", DXFElement: objectRefDXFElement("color_family"), DXFReference: objectRefDXFReference("color_family"), OI: int64(header.OI), Name: columns["NAME"]}
	stateFromFolderLink(&object, "COLOR_FAMILY", header.ReadFields())
	result := ObjectDescription{Kind: "color_family", Table: "COLOR_FAMILY", Mode: mode, Object: object, Columns: columns}
	details, err := s.supportObjectDetails(ctx, result, SupportObjectOptions{
		Kind:            "color_family",
		Table:           "COLOR_FAMILY",
		TypeColumns:     []string{"COLOR_TYPE", "ECOLORMODEL"},
		PropertyColumns: []string{"COLOR_TYPE", "ECOLORMODEL", "COLORVALUE"},
	})
	if err != nil {
		return result, stats, err
	}
	result.Details = &details
	return result, stats, nil
}

func (s Store) FontDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	header, stats, err := s.selectFontHeader(ctx, model, name)
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	row := map[string]string{}
	for column, value := range header.ReadFields() {
		if text := value.ReadText(); strings.TrimSpace(text) != "" {
			row[column] = text
		}
	}
	object := ObjectRef{
		Role: "font",
		OI:   parseInt(row["OI"]),
		Name: objectRefName(row),
	}
	result := ObjectDescription{
		Kind:    "font",
		Table:   "FONT",
		Mode:    mode,
		Object:  object,
		Columns: row,
	}
	details := LibraryObject{
		Summary: object,
	}
	for _, column := range []string{
		"TYPE", "DOUBLEBYTE", "FACENAME", "POINTSIZE2X", "CODEPAGE", "BOLD", "ITALIC", "UNDERLINE", "STRIKETHRU",
		"CHARSET", "PITCH", "FAMILY", "DESIGNRES", "ASCENT", "DESCENT", "LEADING", "BREAKCHAR", "NUMWIDTHS",
		"NUMKERNINGPAIRS", "NUM_KERNING_PAIRS", "NUMKERNING1CHARS", "UNDERSIZE", "UNDERPOS", "STRIKESIZE",
		"STRIKEPOS", "VERSIONNUM", "UNDERLINETYPE",
	} {
		value := strings.TrimSpace(row[column])
		if value == "" {
			continue
		}
		property := ObjectProperty{
			Name:  fontPropertyName(column),
			Value: value,
		}
		if label := fontEnumLabel(column, value); label != "" {
			property.Code = value
			property.Label = label
		}
		details.Properties = append(details.Properties, property)
	}
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.supportObjectUsedBy(ctx, object.OI, supportUsedBy("font"))
	if err != nil {
		return result, stats, err
	}
	result.Details = &details
	return result, stats, nil
}

// selectFontHeader finds the one FONT row a name identifies.
//
// Three things can be given, because three things name a font. An OI is exact.
// A rendered label - "Arial 9pt Bold ()", what every command reports for a
// font and what the stored report prints - identifies one row where the
// repository holds one. A bare face name still resolves, to the lowest OI
// carrying that face; it names a family rather than an object, so it can only
// ever be an arbitrary pick among the rows sharing it.
func (s Store) selectFontHeader(ctx context.Context, model *designmodel.Model, name string) (*designmodel.FontHeader, designmodel.LoadStats, error) {
	oi := parseInt(name)
	lookupLabel := "OI " + name
	var labelStats designmodel.LoadStats
	if oi == 0 {
		var err error
		oi, labelStats, err = s.fontOIForLabel(ctx, name)
		if err != nil {
			return nil, labelStats, err
		}
		lookupLabel = name
	}
	var header *designmodel.FontHeader
	var stats designmodel.LoadStats
	var err error
	if oi != 0 {
		header, stats, err = model.FontByOI(ctx, oi)
	} else {
		header, stats, err = model.FontByFace(ctx, name)
	}
	stats.Batches += labelStats.Batches
	stats.RowsRead += labelStats.RowsRead
	stats.Statements += labelStats.Statements
	if err != nil {
		return nil, stats, err
	}
	if header == nil {
		return nil, stats, notFoundf("font %q not found", lookupLabel)
	}
	return header, stats, nil
}

// fontOIForLabel resolves a rendered font label to the row it names, and
// reports zero when the name is not one.
//
// The label is composed from four columns rather than stored, so it cannot be
// matched in SQL without writing the composition a second time, in a dialect
// that has to hold for SQLite, SQL Server and Access alike. The name columns
// are read instead and the same renderer every other command uses decides the
// match, so there is exactly one definition of what a font is called.
func (s Store) fontOIForLabel(ctx context.Context, name string) (int64, designmodel.LoadStats, error) {
	// Every rendered label ends in the angle list, so a name that does not is a
	// face and needs no scan.
	if !strings.HasSuffix(name, "()") {
		return 0, designmodel.LoadStats{}, nil
	}
	columnSet, err := s.tableColumnSet(ctx, "FONT")
	if err != nil {
		return 0, designmodel.LoadStats{}, err
	}
	if !columnSet["FACENAME"] || !columnSet["POINTSIZE2X"] {
		return 0, designmodel.LoadStats{}, nil
	}
	if s.readModel == nil {
		return 0, designmodel.LoadStats{}, fmt.Errorf("font labels require the shared read model")
	}
	fields := append([]string{"OI"}, objectRefNameSelects(columnSet)...)
	var oi int64
	stats, err := s.readModel.ScanFontLabels(ctx, fields, func(values rowstore.Row) (bool, error) {
		row := map[string]string{}
		for field, value := range values {
			row[field] = referenceFieldText(value)
		}
		if objectRefName(row) != name {
			return true, nil
		}
		oi = parseInt(row["OI"])
		return false, nil
	})
	return oi, stats, err
}

func (s Store) FontFaceDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:  "font_face",
		Table: "FONTFACE",
		TypeColumns: []string{
			"FONTAVAILABLE", "SIZERESTRICTED", "SPECIALTYPE", "LDCUSTOM", "USE_HTML_FALLBACK", "HTML_GENERIC_FONT",
		},
		PropertyColumns: []string{
			"FONTAVAILABLE", "SIZERESTRICTED", "ALLOWBOLD", "ALLOWITALIC", "ALLOWUNDERLINE", "ALLOWSTRIKETHRU",
			"RESOURCEPREFIX", "SIZE1", "SIZE2", "SIZE3", "SIZE4", "SIZE5", "SIZE6", "SIZE7", "SIZE8", "SIZE9",
			"SIZE10", "SIZE11", "SIZE12", "SIZE13", "SIZE14", "SIZE15", "SIZE16", "SIZE17", "SIZE18", "SIZE19",
			"SIZE20", "SPECIALTYPE", "LDCUSTOM", "USE_HTML_FALLBACK", "HTML_FALLBACK_FONT", "HTML_GENERIC_FONT",
		},
	})
	if err != nil {
		return result, err
	}
	fonts, err := s.supportObjectReferences(ctx, "FONTFACE_X_FONT", result.Object.OI, result.Object.Version, "font", "FONT", "font_face_font")
	if err != nil {
		return result, err
	}
	if result.Details != nil {
		result.Details.References = append(result.Details.References, fonts...)
		result.Details.FontFaceSizes, err = s.fontFaceSizes(ctx, result.Object.OI)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func (s Store) CampaignDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:        "campaign",
		Table:       "CAMPAIGN",
		TypeColumns: []string{"TYPE", "RUNPLAN", "PRIORITYTYPE"},
		PropertyColumns: []string{
			"TYPE", "RUNPLAN", "ALWAYSFIRST", "ALLMSGTOGETHER", "EXCLUSIVITY",
			"MAXSENDS", "PRIORITY", "WASSENT", "FREQUENCY", "MAXTOTALTIMES",
			"MAXJOBTIMES", "TRACKINGLEVEL", "TARGET_METHOD", "TRACKBEGIN", "TRACKEND",
			"USERSORT1", "USERSORT2", "USERSORT3", "PRIORITYTYPE",
			"PRIORITY_FORMULA", "UNTILRESPONSE", "ACTIVITYAFTER", "TARGETACTIVITY",
			"INFILE", "RULETIMING", "WHICHDOCS", "RULESECTION", "CANBEUSEDINLIVE",
		},
		RefColumns: map[string]SupportObjectRef{
			"RULE_OI":     {Kind: "rule", Table: "LIBRARYRULE", Role: "usage_rule"},
			"CAMPAIGN_OI": {Kind: "campaign", Table: "CAMPAIGN", Role: "previous_campaign"},
			// MESSAGE.TEASER_OI is registered at MESSAGE: the campaign's teaser is a page,
			// not another campaign.
			"TEASER_OI": {Kind: "message", Table: "MESSAGE", Role: "teaser_message"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	messages, err := s.supportObjectReferences(ctx, "CAMPAIGN_X_MESSAGE", result.Object.OI, result.Object.Version, "message", "MESSAGE", "campaign_message")
	if err != nil {
		return result, err
	}
	result.Details.References = append(result.Details.References, messages...)
	return result, nil
}

func (s Store) ContainerLabelDescription(ctx context.Context, model *designmodel.Model, name, mode string) (ObjectDescription, designmodel.LoadStats, error) {
	s = s.WithMode(mode).WithReadModel(model)
	if mode != "latest" && mode != "approved" {
		return ObjectDescription{}, designmodel.LoadStats{}, fmt.Errorf("unsupported container label mode %q", mode)
	}
	lookupLabel := name
	var header *designmodel.ContainerLabelHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.ContainerLabelByOI(ctx, oi)
	} else {
		header, stats, err = model.ContainerLabelByName(ctx, name)
	}
	if err != nil {
		return ObjectDescription{}, stats, err
	}
	if header == nil {
		return ObjectDescription{}, stats, notFoundf("container_label %q not found for mode %q", lookupLabel, mode)
	}
	object := ObjectRef{Role: "container_label", DXFElement: objectRefDXFElement("container_label"), DXFReference: objectRefDXFReference("container_label"), OI: int64(header.OI), Name: header.Name.ReadText()}
	stateFromFolderLink(&object, "CONTAINER_LABEL", header.ReadFields())
	columns := map[string]string{}
	for column, value := range header.ReadFields() {
		if text := value.ReadText(); strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	result := ObjectDescription{Kind: "container_label", Table: "CONTAINER_LABEL", Mode: mode, Object: object, Columns: columns}
	details, err := s.supportObjectDetails(ctx, result, SupportObjectOptions{
		Kind:  "container_label",
		Table: "CONTAINER_LABEL",
	})
	if err != nil {
		return result, stats, err
	}
	result.Details = &details
	styleSheets, err := s.supportObjectReferences(ctx, "CONTAINERLBL_X_CSS", result.Object.OI, result.Object.Version, "cascading_style_sheet", "CASCADING_STYLE", "container_label_cascading_style_sheet")
	if err != nil {
		return result, stats, err
	}
	result.Details.References = append(result.Details.References, styleSheets...)
	return result, stats, nil
}
