package exstream

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var documentPageColumns = []string{
	"OI", "VERSION", "NAME", "VERSION_STATUS", "CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED",
	"TEMPLATE_OI", "PGTEMPLATE_OI", "STYLESHEET_OI", "RULE_OI", "FLOWTYPE", "FLOWTOPAGE_OI", "SIZE_X", "SIZE_Y", "PAGEORIENTATION", "PAGEDUPLEX", "ENABLECHECKSUM", "PAPERTYPE_OI", "PAPERTYPE_VAR_OI", "ID_VAR_OI", "HYPERLINK_VAR_OI", "ACCESS_LANG_VAR_OI", "WEIGHT_VAR_OI", "INIT_FUNCTION_OI", "VALIDATE_FUNC_OI", "EDITABLE_PROP_OI", "WEIGHT_SEL_TYPE", "HYPERLINK_TYPE", "LINKNEWWINDOW", "URL", "USER_ID", "ACCESS_LANG_OPTION", "MESSAGETYPE_OI", "PAGEPLACEMENT", "RENUMBERTEXT", "SENDDEFAULT", "DEFAULTBACKGROUND", "CANSPLITTEXT", "INTERNET", "JURISDICTIONUSE", "KEEP_NEXT", "KEEP_PREV", "WIDOWORPHAN", "TOPFLOWMARGIN", "FLOWMARGIN", "TRACKINGLEVEL", "TRACKBEGIN", "TRACKEND", "FORMTYPE", "TYPE_NAME", "GROUP_REQUIRED", "REV_TRACKING", "USE_FOR_CBD_ONLY", "DESIGNRES", "CAN_AGGR", "BINTERVIEW", "BWEBFORM",
}
var sectionParagraphColumns = []string{
	"OI", "VERSION", "NAME", "VERSION_STATUS", "CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED", "MSGPAGETYPE", "STYLESHEET_OI", "TEMPLATE_OI", "MESSAGETYPE_OI", "PGTEMPLATE_OI", "PAPERTYPE_OI", "PAPERTYPE_VAR_OI", "ID_VAR_OI", "INIT_FUNCTION_OI", "VALIDATE_FUNC_OI", "EDITABLE_PROP_OI", "RULE_OI", "FLOWTYPE", "FLOWTOPAGE_OI", "PAGEORIENTATION", "PAGEDUPLEX", "PAGEPLACEMENT", "RENUMBERTEXT", "SENDDEFAULT", "ENABLECHECKSUM", "DEFAULTBACKGROUND", "CANSPLITTEXT", "INTERNET", "JURISDICTIONUSE", "CAN_AGGR", "KEEP_NEXT", "KEEP_PREV", "WIDOWORPHAN", "TOPFLOWMARGIN", "FLOWMARGIN", "TRACKINGLEVEL", "TRACKBEGIN", "TRACKEND", "HYPERLINK_TYPE", "HYPERLINK_VAR_OI", "LINKNEWWINDOW", "URL", "USER_ID", "FORMTYPE", "TYPE_NAME", "GROUP_REQUIRED", "REV_TRACKING", "BINTERVIEW", "BWEBFORM", "ACCESS_LANG_OPTION", "ACCESS_LANG_VAR_OI", "USE_FOR_CBD_ONLY", "SIZE_X", "SIZE_Y", "DESIGNRES",
}

type messageResourceRef struct{ seq, refOI int64 }

func (s Store) messageResourceRelationRows(ctx context.Context, table, targetColumn string, owners []objectVersion, ownerOIs []int64) ([]messageResourceRef, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE resource relations require the shared read model")
	}
	projection := rowstore.Projection{Fields: []string{"SEQ_NUM", targetColumn}, NonNull: []string{targetColumn}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}}}
	if len(owners) > 0 {
		for _, owner := range owners {
			if predicate := messageOwnerPredicate(owner.OI, owner.Version); len(predicate) > 0 {
				projection.Any = append(projection.Any, predicate)
			}
		}
		if len(projection.Any) == 0 {
			return nil, nil
		}
		projection.Order = append(projection.Order, rowstore.OrderTerm{Column: "OWNER_VERSION"})
	} else {
		var values []rowstore.Value
		for _, oi := range ownerOIs {
			if oi >= math.MinInt32 && oi <= math.MaxInt32 {
				values = append(values, rowstore.Int32Value(int32(oi)))
			}
		}
		if len(values) == 0 {
			return nil, nil
		}
		projection.Predicate = rowstore.Predicate{{Column: "OWNER_OI", Values: values}}
	}
	projection.Order = append(projection.Order, rowstore.OrderTerm{Column: "SEQ_NUM"}, rowstore.OrderTerm{Column: targetColumn})
	rows, _, err := s.readModel.MessageRelationRows(ctx, table, projection)
	if err != nil {
		return nil, err
	}
	var result []messageResourceRef
	for _, row := range rows {
		seq, err := row.Integer("SEQ_NUM", false)
		if err != nil {
			return nil, err
		}
		ref, err := row.Integer(targetColumn, false)
		if err != nil {
			return nil, err
		}
		if ref != 0 {
			result = append(result, messageResourceRef{seq: seq, refOI: ref})
		}
	}
	return result, nil
}

func (s Store) messageExactRows(ctx context.Context, selects string, owners []objectVersion) (map[string]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE exact rows require the shared read model")
	}
	var pairs []designmodel.ObjectVersion
	for _, owner := range owners {
		if owner.OI == 0 || owner.Version == 0 || owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
			continue
		}
		pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
	}
	fields := strings.Split(selects, ",")
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	rows, _, err := s.readModel.MessageExactRows(ctx, fields, pairs)
	if err != nil {
		return nil, err
	}
	result := map[string]map[string]string{}
	for _, message := range rows {
		row := map[string]string{}
		for _, field := range fields {
			row[field] = message.Text(field)
		}
		key := objectVersionKey(parseInt(row["OI"]), parseInt(row["VERSION"]))
		if _, held := result[key]; !held {
			result[key] = row
		}
	}
	return result, nil
}

func (s Store) batchedMessageRuleRows(ctx context.Context, ois []int64, column string, fields []string, visit func(map[string]string)) error {
	if s.readModel == nil {
		return fmt.Errorf("MESSAGE rule labels require the shared read model")
	}
	for start := 0; start < len(ois); start += s.batchSize() {
		rows, _, err := s.readModel.MessageHistories(ctx, fields, column, ois[start:min(start+s.batchSize(), len(ois))], "", nil)
		if err != nil {
			return err
		}
		for _, row := range rows {
			values := make(map[string]string, len(fields))
			for _, field := range fields {
				values[field] = row.Text(field)
			}
			visit(values)
		}
	}
	return nil
}

func (s Store) contentTreeMessageColumnRefs(ctx context.Context, owners []objectVersion, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	if len(owners) == 0 {
		return nil, nil
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE owner references require the shared read model")
	}
	pairs := make([]designmodel.ObjectVersion, 0, len(owners))
	for _, owner := range owners {
		if owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
			continue
		}
		pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
	}
	fields := make([]string, len(refs))
	for i, ref := range refs {
		fields[i] = ref.Column
	}
	rows, _, err := s.readModel.MessageOwnerFields(ctx, fields, pairs)
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, row := range rows {
		for _, mapping := range refs {
			oi := parseInt(row.Text(mapping.Column))
			if oi == 0 {
				continue
			}
			ref, err := s.lookupObjectRef(ctx, mapping.Kind, mapping.TargetTable, mapping.Role, oi)
			if err != nil {
				return nil, err
			}
			result = append(result, ref)
		}
	}
	return result, nil
}

func (s Store) cacheMessageCurrentObjects(ctx context.Context, ois []int64, mode string) error {
	if s.readModel == nil {
		return fmt.Errorf("MESSAGE content traversal requires the shared read model")
	}
	rows, _, err := s.readModel.MessageHistories(ctx, []string{"OI", "VERSION", "NAME"}, "OI", ois, designmodel.VersionMode(mode), []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION", Descending: true}})
	if err != nil {
		return err
	}
	for _, row := range rows {
		oi, err := messageReadInteger(row, "OI", false)
		if err != nil {
			return err
		}
		version, err := messageReadInteger(row, "VERSION", false)
		if err != nil {
			return err
		}
		key := contentObjectCacheKey("MESSAGE", mode, oi)
		if _, held := s.cache.contentObjects[key]; held {
			continue
		}
		s.cache.contentObjects[key] = contentHierarchyObject{OI: oi, Version: version, Name: row.Text("NAME")}
	}
	for _, oi := range ois {
		key := contentObjectCacheKey("MESSAGE", mode, oi)
		if _, held := s.cache.contentObjects[key]; !held {
			s.cache.contentObjects[key] = contentHierarchyObject{}
		}
	}
	return nil
}

func messageOwnerPredicate(oi, version int64) rowstore.Predicate {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version < math.MinInt32 || version > math.MaxInt32 {
		return nil
	}
	return rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}, {Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(version))}}}
}
func messageReferencePredicate(oi int64) rowstore.Predicate {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil
	}
	return rowstore.Predicate{{Column: "REF_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
}

func (s Store) messageRelationRows(ctx context.Context, table string, fields []string, predicate rowstore.Predicate, order []rowstore.OrderTerm) ([]designmodel.MessageOwnedRow, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE relations require the shared read model")
	}
	rows, _, err := s.readModel.MessageRelationRows(ctx, table, rowstore.Projection{Fields: fields, Predicate: predicate, Order: order})
	return rows, err
}

func (s Store) messageDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE descriptions require the shared read model")
	}
	row, _, err := s.readModel.MessageDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if row == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("%s %q not found for mode %q", objectKindForTable("MESSAGE"), label, mode)
	}
	columns := map[string]string{}
	for column, value := range row {
		text, err := repositoryRowValue("MESSAGE", column, value)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	return columns, nil
}

func (s Store) messageTargets(ctx context.Context, fields []string, ois []int64, mode string) ([]designmodel.MessageScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE targets require the shared read model")
	}
	rows, _, err := s.readModel.MessageTargets(ctx, fields, ois, designmodel.VersionMode(mode))
	return rows, err
}

// Match the existing required int64 and nullable sql.NullInt64 view contracts.
// Scalar presentation keeps whitespace; integer parsing does not repair it.
func messageReadInteger(message designmodel.MessageScalars, column string, required bool) (int64, error) {
	value := message.Stored(column)
	if value.IsNull() {
		if required {
			return 0, fmt.Errorf("MESSAGE %s must not be NULL", column)
		}
		return 0, nil
	}
	return strconv.ParseInt(message.Text(column), 10, 64)
}
func messageTargetIntegers(message designmodel.MessageScalars) (oi, version, status, contentBytes int64, err error) {
	oi, err = messageReadInteger(message, "OI", true)
	if err != nil {
		return
	}
	version, err = messageReadInteger(message, "VERSION", true)
	if err != nil {
		return
	}
	status, err = messageReadInteger(message, "VERSION_STATUS", false)
	if err != nil {
		return
	}
	contentBytes, err = messageReadInteger(message, rowstore.MessageContentBytes, false)
	return
}

func projectSectionParagraphTarget(message designmodel.MessageScalars) (sectionParagraphTarget, error) {
	oi, version, status, contentBytes, err := messageTargetIntegers(message)
	if err != nil {
		return sectionParagraphTarget{}, err
	}
	item := sectionParagraphTarget{OI: oi, Version: version, Status: status, ContentBytes: contentBytes,
		Name: message.Text("NAME"), CheckoutStatus: message.Text("CHECKOUTSTATUS"), CheckoutUser: message.Text("CHECKOUTUSER"), Created: message.Text("EDIT_CREATED"), LastEdited: message.Text("EDIT_LASTEDITED"), TypeCode: message.Text("MSGPAGETYPE"), TemplateOI: message.Text("TEMPLATE_OI"), MessageTypeOI: message.Text("MESSAGETYPE_OI"), PageTemplateOI: message.Text("PGTEMPLATE_OI"), PaperTypeOI: message.Text("PAPERTYPE_OI"),
		// Each reference field takes the column named in its own suffix, never the
		// column next to it. The page path binds the same columns.
		PaperTypeVariableOI: message.Text("PAPERTYPE_VAR_OI"), IDVariableOI: message.Text("ID_VAR_OI"), InitFunctionOI: message.Text("INIT_FUNCTION_OI"), ValidateFunctionOI: message.Text("VALIDATE_FUNC_OI"),
		EditablePropertyOI: message.Text("EDITABLE_PROP_OI"), RuleOI: message.Text("RULE_OI"), StyleSheetOI: message.Text("STYLESHEET_OI"), FlowTypeCode: message.Text("FLOWTYPE"), FlowToPageOI: message.Text("FLOWTOPAGE_OI"), OrientationCode: message.Text("PAGEORIENTATION"), DuplexCode: message.Text("PAGEDUPLEX"), PagePlacementCode: message.Text("PAGEPLACEMENT"), RenumberTextCode: message.Text("RENUMBERTEXT"), SendDefaultCode: message.Text("SENDDEFAULT"), ChecksumCode: message.Text("ENABLECHECKSUM"), DefaultBackgroundCode: message.Text("DEFAULTBACKGROUND"), CanSplitTextCode: message.Text("CANSPLITTEXT"), InternetCode: message.Text("INTERNET"), JurisdictionUseCode: message.Text("JURISDICTIONUSE"), AggregateDataCode: message.Text("CAN_AGGR"), KeepWithNextCode: message.Text("KEEP_NEXT"), KeepWithPreviousCode: message.Text("KEEP_PREV"), WidowOrphan: message.Text("WIDOWORPHAN"), TopFlowMargin: message.Text("TOPFLOWMARGIN"), BottomFlowMargin: message.Text("FLOWMARGIN"), TrackingLevel: message.Text("TRACKINGLEVEL"), TrackBegin: message.Text("TRACKBEGIN"), TrackEnd: message.Text("TRACKEND"), HyperlinkType: message.Text("HYPERLINK_TYPE"), HyperlinkVarOI: message.Text("HYPERLINK_VAR_OI"), HyperlinkOpensWindowCode: message.Text("LINKNEWWINDOW"), URL: message.Text("URL"), UserIdentifier: message.Text("USER_ID"), FormType: message.Text("FORMTYPE"), TypeNameCode: message.Text("TYPE_NAME"), GroupRequiredCode: message.Text("GROUP_REQUIRED"), RevisionTrackingCode: message.Text("REV_TRACKING"), InteractiveInterviewCode: message.Text("BINTERVIEW"), WebFormCode: message.Text("BWEBFORM"), AccessibilityLanguageOptionCode: message.Text("ACCESS_LANG_OPTION"), AccessibilityLanguageVariableOI: message.Text("ACCESS_LANG_VAR_OI"), UseForCBDOnlyCode: message.Text("USE_FOR_CBD_ONLY"), SizeX: message.Text("SIZE_X"), SizeY: message.Text("SIZE_Y"), DesignResolution: message.Text("DESIGNRES"), HasContent: message.Text(rowstore.MessageContentPresent) == "1",
	}
	return item, nil
}
