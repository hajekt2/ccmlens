package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) variableDetails(ctx context.Context, object ObjectRef, row map[string]string, scalar designmodel.VariableScalars, mode string) (VariableDetails, error) {
	folderPath := ""
	var folderRef *ObjectRef
	if folderOI := parseInt(row["FOLDER_OI"]); folderOI != 0 {
		folders, err := s.folders(ctx)
		if err != nil {
			return VariableDetails{}, err
		}
		folderPath = resolveFolderPath(folders, folderOI)
		folderRef = folderObjectRef(folders, folderOI)
	}

	// The same typed scalar facts drive descriptions, state settings and plans.
	// These DTOs format shared scalar and relation facts.
	settings := projectVariableSettings(scalar)
	details := VariableDetails{
		Summary: VariableSummary{
			OI:              object.OI,
			Version:         object.Version,
			DisplayVersion:  object.DisplayVersion,
			DXFElement:      "variable",
			Name:            object.Name,
			Description:     row["DESCRIPTION"],
			DesignCaption:   row["DESIGNCAPTION"],
			FolderOI:        row["FOLDER_OI"],
			FolderPath:      folderPath,
			Folder:          folderRef,
			ApplicationOI:   row["APPLICATION_OI"],
			ShowToUsersCode: row["SHOWTOUSERS"],
			ShowToUsers:     settings.ShowToUsers,
		},
		Lifecycle: VariableLifecycle{
			Status:             object.Status,
			StatusLabel:        object.StatusLabel,
			VersionDescription: row["VERSION_DESCRIPT"],
			Created:            row["EDIT_CREATED"],
			CreatedBy:          row["EDIT_CREATEDBY"],
			EditCount:          row["EDIT_EDITCOUNT"],
			EditedBy:           row["EDIT_EDITEDBY"],
			LastEdited:         row["EDIT_LASTEDITED"],
			SubmittedBy:        row["VERS_SUBMITTEDBY"],
			Submitted:          row["VERS_SUBMITTED"],
			ApprovedBy:         row["VERSION_APPROVEDBY"],
			Approved:           row["VERSION_APPROVED"],
			CheckoutStatus:     row["CHECKOUTSTATUS"],
			CheckoutUser:       row["CHECKOUTUSER"],
			CheckoutDate:       row["CHECKOUTDATE"],
			QuickfixStatus:     row["QUICKFIX_STATUS"],
			QuickfixVersion:    row["QUICKFIX_VERSION"],
		},
		Type:        settings.Type,
		Format:      settings.Format,
		Calculation: settings.Calculation,
		Validation:  settings.Validation,
		Lookup:      settings.Lookup,
		Placeholder: settings.Placeholder,
		Interactive: settings.Interactive,
		Privacy:     settings.Privacy,
	}
	var err error
	if oi := parseInt(details.Validation.FunctionOI); oi != 0 {
		if details.Validation.FunctionName, err = s.lookupNameByOI(ctx, "EFUNCTION", oi); err != nil {
			return details, err
		}
	}
	details.Warnings = variableEnumWarnings(row)

	details.Defaults, err = s.variableDefaults(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	details.Lookup.Rows, err = s.variableLookupRows(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	details.Dependencies, err = s.variableDependencies(ctx, object.OI, object.Version, scalar)
	if err != nil {
		return details, err
	}
	details.WhereUsed, err = s.variableWhereUsed(ctx, object.OI, mode, componentUseBound)
	return details, err
}

// selectNamedRow reads a named-object or content-reference row and omits
// NULL/whitespace-only values. Variable descriptions use the typed model and
// retain empty fields there.
func (s Store) selectNamedRow(ctx context.Context, table, name, mode string) (map[string]string, error) {
	if table == "EFUNCTION" {
		return s.functionDescriptionColumns(ctx, name, mode)
	}
	if table == "LIBRARYRULE" {
		return s.libraryRuleDescriptionColumns(ctx, name, mode)
	}
	if table == "OUTPUT_QUEUE" {
		return s.outputQueueDescriptionColumns(ctx, name, mode)
	}
	if table == "MESSAGE" {
		return s.messageDescriptionColumns(ctx, name, mode)
	}
	if strings.EqualFold(table, "LIBRARYCOMPONENT") {
		return s.libraryComponentDescriptionColumns(ctx, name, mode)
	}
	if strings.EqualFold(table, "EX_DATAFILE") {
		return s.dataFileDescriptionColumns(ctx, name, mode)
	}
	if strings.EqualFold(table, "SECTION") {
		if s.readModel == nil {
			return nil, fmt.Errorf("section reads require the shared read model")
		}
		section, _, err := s.readModel.SelectSection(ctx, name, designmodel.VersionMode(mode))
		if err != nil {
			return nil, err
		}
		if section == nil {
			label := name
			if parseInt(name) != 0 {
				label = "OI " + name
			}
			return nil, notFoundf("section %q not found for mode %q", label, mode)
		}
		columns := descriptionReadColumns(section.StoredFields())
		for column, value := range columns {
			if hint := section.Stored(column).ReadText(); hint != "" {
				columns[column] = hint
			}
			if strings.TrimSpace(value) == "" {
				delete(columns, column)
			}
		}
		return columns, nil
	}
	return s.selectNamedSupportRow(ctx, table, name, mode)
}

func (s Store) variableDefaults(ctx context.Context, oi, version int64) ([]VariableDefault, error) {
	exists, err := s.tableExists(ctx, "E_DEFAULT_VALUE")
	if err != nil || !exists {
		return nil, err
	}
	rows, _, err := s.readModel.VariableDefaults(ctx, oi, version)
	if err != nil {
		return nil, err
	}
	var items []VariableDefault
	var languageOIs []int64
	for _, row := range rows {
		language := variableRelationText(row.LanguageOI)
		item := VariableDefault{Seq: row.Seq, RefOI: language, LanguageOI: language, Value: variableRelationText(row.Value), NewValue: variableRelationText(row.NewValue)}
		if language == "0" {
			item.LanguageName = "Default"
		} else if id := parseInt(language); id != 0 {
			languageOIs = append(languageOIs, id)
		}
		items = append(items, item)
	}
	// The language behind each default is named in one batch after the cursor
	// closes. Naming it inside the open cursor would discard the error a
	// single-connection pool produces there, so the read would not fail - it would
	// wait out the context and return rows with no language name. One batch
	// afterwards is both cheaper and observable when it fails.
	if err := s.prefetchObjectRefs(ctx, "language", "E_LANGUAGE", languageOIs); err != nil {
		return nil, err
	}
	for i := range items {
		if languageOI := parseInt(items[i].LanguageOI); languageOI != 0 {
			if items[i].LanguageName, err = s.lookupNameByOI(ctx, "E_LANGUAGE", languageOI); err != nil {
				return nil, err
			}
		}
	}
	return items, nil
}

// Relation fields use sql.NullString, retaining whitespace-only
// text rather than the generic header's empty display text.
func variableRelationText(value rowstore.Value) string {
	if text, ok := value.Text(); ok {
		return text
	}
	text, _ := value.Memo()
	return text
}

func (s Store) variableLookupRows(ctx context.Context, oi, version int64) ([]VariableLookupRow, error) {
	exists, err := s.tableExists(ctx, "E_VAR_X_LOOKUP")
	if err != nil || !exists {
		return nil, err
	}
	rows, _, err := s.readModel.VariableLookupRows(ctx, oi, version)
	if err != nil {
		return nil, err
	}
	var items []VariableLookupRow
	for _, row := range rows {
		items = append(items, VariableLookupRow{Seq: row.Seq, LanguageOI: variableRelationText(row.LanguageOI), Abbrev: variableRelationText(row.Abbrev), Value: variableRelationText(row.Value)})
	}
	return items, nil
}

func (s Store) variableDependencyIDs(ctx context.Context, table string, oi, version int64) ([]int64, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	ids, _, err := s.readModel.OwnerReferenceIDs(ctx, table, oi, version)
	return ids, err
}

func (s Store) variableDependencies(ctx context.Context, oi, version int64, scalar designmodel.VariableScalars) (VariableDependencies, error) {
	var result VariableDependencies
	variableOIs, err := s.variableDependencyIDs(ctx, "E_VAR_X_E_VAR", oi, version)
	if err != nil {
		return result, err
	}
	result.Variables, err = s.resolveOIs(ctx, "variable", "E_VARIABLE", variableOIs)
	if err != nil {
		return result, err
	}
	functionOIs, err := s.variableDependencyIDs(ctx, "E_VAR_X_FUNC", oi, version)
	if err != nil {
		return result, err
	}
	valFunc, lookupOIs := designmodel.VariableScalarDependencyIDs(scalar)
	if valFunc != 0 {
		functionOIs = append(functionOIs, valFunc)
	}
	result.Functions, err = s.resolveOIs(ctx, "function", "EFUNCTION", uniqueInt64s(functionOIs))
	if err != nil {
		return result, err
	}
	result.LookupVariables, err = s.resolveOIs(ctx, "variable", "E_VARIABLE", uniqueInt64s(lookupOIs))
	return result, err
}

// variableWhereUsed answers what uses one variable. bound caps the component-run
// list the way every other describe list is capped; object where-used passes zero
// because it has to answer for every user. The used-by list reads every support
// reference, the formula reference where-used reads as its own family, and the
// holder of every component run, so the two commands name the same owners.
func (s Store) variableWhereUsed(ctx context.Context, oi int64, mode string, bound int) (VariableWhereUsed, error) {
	var result VariableWhereUsed
	appOIs, err := s.refOwnerOIs(ctx, "APPL_X_VARIABLE", "REF_OI", oi)
	if err != nil {
		return result, err
	}
	result.Applications, err = s.resolveOIs(ctx, "application", "APPLICATION", appOIs)
	if err != nil {
		return result, err
	}
	dataFileOIs, err := s.refOwnerOIs(ctx, "EX_DATAFILE_X_VAR", "REF_OI", oi)
	if err != nil {
		return result, err
	}
	result.DataFiles, err = s.resolveOIs(ctx, "data_file", "EX_DATAFILE", dataFileOIs)
	if err != nil {
		return result, err
	}
	parts, err := s.variableUsePartsAt(ctx, oi, mode, bound, nil)
	if err != nil {
		return result, err
	}
	result.Components, result.ComponentsTruncated = parts.Components, parts.ComponentsTruncated
	result.DataFileLayouts, result.DataFileLayoutsTruncated = parts.DataFileLayouts, parts.DataFileLayoutsTruncated
	result.Metadata, result.MetadataTruncated = parts.Metadata, parts.MetadataTruncated
	// A run held by an owner version the mode does not publish names no user, and a
	// holder beyond the bound above is still a user, so the used-by list reads the
	// runs the way the where-used walk does: with no bound. The walk reaches these
	// owners through the same holders this answer lists as components.
	holders, _, err := s.variableComponentUses(ctx, oi, 0)
	if err != nil {
		return result, err
	}
	result.Objects, result.ObjectsTruncated, err = s.describeUsedBy(ctx, oi, "E_VARIABLE", variableDescribeUses(),
		[]describeComponentUseRead{{uses: componentUsesOfRunHolders(holders), role: WhereUsedTextRun}})
	if err != nil {
		return result, err
	}
	return result, nil
}

// variableUseParts are the parts of variableWhereUsed that a reverse walk reads per
// variable: the component runs that hold a run of it, the data-file mappings that
// map it and the metadata uses that name it. A walk level reads them for a whole
// level of variables in one read per family (variableUsePartsLevel), which is why
// they are separate from the applications, data files and support owners the walk
// reads through its own families.
type variableUseParts struct {
	Components               []VariableComponentUse
	ComponentsTruncated      bool
	DataFileLayouts          []VariableDataFileLayoutUse
	DataFileLayoutsTruncated bool
	Metadata                 []VariableMetadataUse
	MetadataTruncated        bool
}

// variableUsePartsAt returns the describe parts of one variable, from the level
// read when the walk already read them for its whole level and one object at a
// time otherwise.
func (s Store) variableUsePartsAt(ctx context.Context, oi int64, mode string, bound int, shared *whereUsedLevelRead) (variableUseParts, error) {
	if shared != nil && shared.variables != nil {
		return shared.variables[oi], nil
	}
	parts, err := s.variableUsePartsLevel(ctx, []int64{oi}, mode, bound)
	if err != nil {
		return variableUseParts{}, err
	}
	return parts[oi], nil
}

// variableSupportUses names every relation and column that references a
// variable. The describe read resolves each owner to the selected version; the
// where-used walk filters the same list against the owner version the relation
// row actually belongs to.
//
// The reference registry registers four more owner families of this class: the
// search key an application builds from the variable
// (APPL_SEARCHKEY.VARIABLE_OI), the library search key the variable keys
// (E_LIBSEARCHKEY.VARIABLE_OI), the barcode build part that
// prints it (E_BARCODE_SECTION.REF_OI) and the output queue's five
// page header variables and its record header variable (OUTPUT_QUEUE.HH1VAR_OI
// to HH5VAR_OI and RECORDHEADERVAR_OI). Each role word is the one
// the forward reader already publishes for that column - the two search-key
// columns of `application describe` and `search key describe`, and the build part
// of `barcode describe` - so the use and the reference it reverses read alike. A
// search key and a barcode have no reverse walk of their own, so the two are
// reported and the impact stops there, like every other terminal user. The page
// template's variable list (PGTEMPL_X_E_VAR.REF_OI) is the fifth:
// `page template describe` already lists it as a referenced variable, and a
// variable named only there must not read as unused. This family is declared from
// the same relation registry as the others.
func variableSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "variable", Table: "E_VARIABLE", Column: "LOOKUPKEY_OI", Role: "lookup_key_variable"},
		{Kind: "variable", Table: "E_VARIABLE", Column: "LOOKUPOUT_OI", Role: "lookup_output_variable"},
		{Kind: "variable", Table: "E_VARIABLE", Column: "PDFPAGENUM_VAR_OI", Role: "pdf_page_number_variable"},
		storageObjectUse("library_component_variable", "library_component", "library_component_variable_reference"),
		{Kind: "rule", Table: "LIBRARYRULE", RelationTable: "LIBRARYRULE_X_VAR", Role: "rule_variable_reference"},
		{Kind: "function", Table: "EFUNCTION", RelationTable: "EFUNC_X_VAR", Role: "function_variable_reference"},
		{Kind: "data_file", Table: "EX_DATAFILE", Column: "KEYVARIABLE_OI", Role: "data_file_key_variable"},
		{Kind: "data_file", Table: "EX_DATAFILE", Column: "XSL_FILE_VAR_OI", Role: "data_file_xsl_file_variable"},
		{Kind: "document", Table: "DOCUMENT", Column: "PTVAR_OI", Role: "document_paper_type_variable"},
		{Kind: "document", Table: "DOCUMENT", Column: "MSGINCVAR_OI", Role: "document_message_include_variable"},
		{Kind: "document", Table: "DOCUMENT", Column: "PARAINCVAR_OI", Role: "document_paragraph_include_variable"},
		{Kind: "document", Table: "DOCUMENT", Column: "ID_VAR_OI", Role: "document_id_variable"},
		{Kind: "rule", Table: "LIBRARYRULE", Column: "CONDVAROI", Role: "rule_condition_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "CUSTVAR_OI", Role: "application_customer_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "CUSTKEYVAR_OI", Role: "application_customer_key_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "DOCINCVAR_OI", Role: "application_document_include_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "DOCSORTVAR_OI", Role: "application_document_sort_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "APPTITLEVAR_OI", Role: "application_title_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "CUSTOUTNAMEVAR_OI", Role: "application_customer_output_name_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "DOCOUTNAMEVAR_OI", Role: "application_document_output_name_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "PAGEOUTNAMEVAR_OI", Role: "application_page_output_name_variable"},
		{Kind: "application", Table: "APPLICATION", Column: "JURISDICTVAR_OI", Role: "application_jurisdiction_variable"},
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_SEARCHKEY", RelationColumn: "VARIABLE_OI", Role: "application_search_key_variable"},
		{Kind: "search_key", Table: "E_LIBSEARCHKEY", Column: "VARIABLE_OI", Role: "search_key_variable"},
		{Kind: "barcode", Table: "E_BARCODE", RelationTable: "E_BARCODE_SECTION", RelationColumn: "REF_OI", Role: "barcode_build_part_variable"},
		{Kind: "page", Table: "MESSAGE", Column: "WEIGHT_VAR_OI", Role: "page_weight_variable"},
		{Kind: "page", Table: "MESSAGE", Column: "ID_VAR_OI", Role: "page_id_variable"},
		{Kind: "page", Table: "MESSAGE", Column: "PAPERTYPE_VAR_OI", Role: "page_paper_type_variable"},
		{Kind: "page", Table: "MESSAGE", Column: "HYPERLINK_VAR_OI", Role: "page_hyperlink_variable"},
		{Kind: "page", Table: "MESSAGE", Column: "ACCESS_LANG_VAR_OI", Role: "page_accessibility_language_variable"},
		{Kind: "paper_type", Table: "E_PAPERTYPE", Column: "WEIGHT_VAR_OI", Role: "paper_type_weight_variable"},
		{Kind: "page_template", Table: "PAGETEMPLATE", Column: "PAPERTYPE_VAR_OI", Role: "page_template_paper_type_variable"},
		storageObjectUse("template_variable", "template", "template_variable"),
		storageObjectUse("page_template_variable", "page_template", "page_template_variable_reference"),
		{Kind: "banner_page", Table: "BANNER_PAGE", Column: "CHANGEVAR_OI", Role: "banner_page_change_variable"},
		{Kind: "output_device", Table: "OUTDEV", Column: "PDFOPENPWVAR_OI", Role: "output_device_pdf_open_password_variable"},
		{Kind: "output_device", Table: "OUTDEV", Column: "PDFEDITPWVAR_OI", Role: "output_device_pdf_edit_password_variable"},
		{Kind: "output_device", Table: "OUTDEV", Column: "XSL_FILE_VAR_OI", Role: "output_device_xsl_file_variable"},
		{Kind: "output_device", Table: "OUTDEV", Column: "PASSTHRU_VAR_OI", Role: "output_device_passthrough_variable"},
		{Kind: "inserter", Table: "INSERT_DEVICE", Column: "WEIGHT_VAR_OI", Role: "inserter_weight_variable"},
		{Kind: "editable_property", Table: "EDITABLE_PROPERTY", RelationTable: "ED_PROP_X_VAR", Role: "editable_property_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "FILENAMEVAR_OI", Role: "output_queue_filename_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "RECORDPREFIXVAR_OI", Role: "output_queue_record_prefix_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "CHANGEVAR_OI", Role: "output_queue_change_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "REPNAMEVAR_OI", Role: "output_queue_report_filename_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_TO_VAR_OI", Role: "output_queue_delivery_to_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_FROM_VAR_OI", Role: "output_queue_delivery_from_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_SUB_VAR_OI", Role: "output_queue_delivery_subject_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_CC_VAR_OI", Role: "output_queue_delivery_cc_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_BCC_VAR_OI", Role: "output_queue_delivery_bcc_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "DEL_ATTACH_VAR_OI", Role: "output_queue_delivery_attachment_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "HH1VAR_OI", Role: "output_queue_header_1_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "HH2VAR_OI", Role: "output_queue_header_2_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "HH3VAR_OI", Role: "output_queue_header_3_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "HH4VAR_OI", Role: "output_queue_header_4_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "HH5VAR_OI", Role: "output_queue_header_5_variable"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "RECORDHEADERVAR_OI", Role: "output_queue_record_header_variable"},
	}
}

// variableFormulaUse is the reverse of the formula reference a variable stores in
// E_VAR_X_E_VAR.REF_OI. One row means the owner variable's formula names the
// described variable, so the owner is a used-by entry exactly as it is in
// `object where-used --kind variable`, which reads this family on its own.
var variableFormulaUse = SupportObjectUse{
	Kind: "variable", Table: "E_VARIABLE", RelationTable: "E_VAR_X_E_VAR", Role: WhereUsedFormula,
	ExcludeSelf: true,
}

// variableDescribeUses is the used-by read behind one variable description: every
// support reference the where-used walk reads, plus the formula family. The two
// commands then name the same owners from the same relation reader, and the
// published ceiling still spreads its entries across the families.
func variableDescribeUses() []SupportObjectUse {
	return append(variableSupportUses(), variableFormulaUse)
}

// variableMetadataUses reads both ways a metadata definition can name this
// variable: as its default value, and as the variable behind an applied value.
// bound caps each read and reports whether either read reached it, so a describe
// answer says when its metadata list is partial while a caller that must answer
// completely passes zero and gets every owner.
func (s Store) variableMetadataUses(ctx context.Context, oi int64, mode string, bound int) ([]VariableMetadataUse, bool, error) {
	var result []VariableMetadataUse
	definitionUses, defaultsCut, err := s.variableMetadataDefaultUses(ctx, oi, bound)
	if err != nil {
		return result, false, err
	}
	result = append(result, definitionUses...)
	valueUses, valuesCut, err := s.variableAppliedMetadataValueUses(ctx, oi, mode, bound)
	if err != nil {
		return result, false, err
	}
	result = append(result, valueUses...)
	return result, defaultsCut || valuesCut, nil
}

func (s Store) variableMetadataDefaultUses(ctx context.Context, variableOI int64, bound int) ([]VariableMetadataUse, bool, error) {
	exists, err := s.tableExists(ctx, "METADATA")
	if err != nil || !exists {
		return nil, false, err
	}
	for _, column := range []string{"OI", "NAME", "DEF_VALUE_VAR_OI"} {
		hasColumn, err := s.tableHasColumn(ctx, "METADATA", column)
		if err != nil || !hasColumn {
			return nil, false, err
		}
	}
	var optional []string
	for _, column := range []string{"DESCRIPTION", "DEF_VALUE_TEXT"} {
		hasColumn, err := s.tableHasColumn(ctx, "METADATA", column)
		if err != nil {
			return nil, false, err
		}
		if hasColumn {
			optional = append(optional, column)
		}
	}
	rows, _, err := s.readModel.VariableMetadataDefaults(ctx, variableOI, optional, componentUseReadLimit(bound))
	if err != nil {
		return nil, false, err
	}
	var result []VariableMetadataUse
	for _, row := range rows {
		result = append(result, VariableMetadataUse{Role: "metadata_default_variable", MetadataOI: row.MetadataOI,
			MetadataDXFElement: objectRefDXFElement("metadata"), MetadataDXFReference: objectRefDXFReference("metadata"),
			MetadataName: variableRelationText(row.Name), MetadataDescription: variableRelationText(row.Description), DefaultValueText: variableRelationText(row.Value)})
	}
	kept, truncated := readWithinComponentUseBound(result, bound)
	return kept, truncated, nil
}

// variableAppliedMetadataValueUses reads the metadata values that name this
// variable, at every owner version the selected mode admits. See
// metadataAppliedValues for why the mode filters versions rather than picking
// one. bound is the caller's: describe keeps the list it publishes and says when
// the read reached its bound, while object where-used passes zero and has to name
// every owner.
func (s Store) variableAppliedMetadataValueUses(ctx context.Context, variableOI int64, mode string, bound int) ([]VariableMetadataUse, bool, error) {
	for _, table := range []string{"OBJECT_X_METADATA", "METADATA"} {
		exists, err := s.tableExists(ctx, table)
		if err != nil || !exists {
			return nil, false, err
		}
	}
	for _, column := range []string{"OWNER_TN", "OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "VALUE_VARIABLE_OI"} {
		hasColumn, err := s.tableHasColumn(ctx, "OBJECT_X_METADATA", column)
		if err != nil || !hasColumn {
			return nil, false, err
		}
	}
	spec := rowstore.VariableMetadataRead{VariableOI: variableOI, Approved: mode == "approved", OwnerTables: map[string]string{}, Limit: componentUseReadLimit(bound)}
	for _, field := range []struct{ table, column string }{{"METADATA", "NAME"}, {"METADATA", "DESCRIPTION"}, {"OBJECT_X_METADATA", "VALUE_TEXT"}} {
		hasColumn, err := s.tableHasColumn(ctx, field.table, field.column)
		if err != nil {
			return nil, false, err
		}
		if hasColumn {
			spec.Fields = append(spec.Fields, field.column)
		}
	}
	loadOwnerTables := func(tns map[string]bool) error {
		for tn, table := range designmodel.MetadataOwnerTables() {
			if tns != nil && !tns[tn] {
				continue
			}
			exists, err := s.tableExists(ctx, table)
			if err != nil {
				return err
			}
			if exists {
				spec.OwnerTables[tn] = table
			}
		}
		return nil
	}
	// Approved mode needs all present tables before its pre-cap SQL predicate.
	// Latest mode discovers only the owner tables named by the drained rows.
	if spec.Approved {
		if err := loadOwnerTables(nil); err != nil {
			return nil, false, err
		}
	}
	rows, _, err := s.readModel.VariableMetadataValueRows(ctx, spec)
	if err != nil {
		return nil, false, err
	}
	if !spec.Approved {
		tns := map[string]bool{}
		for _, row := range rows {
			tns[strings.TrimSpace(variableRelationText(row.OwnerTN))] = true
		}
		if err := loadOwnerTables(tns); err != nil {
			return nil, false, err
		}
	}
	rows, _, err = s.readModel.ResolveVariableMetadataOwners(ctx, spec, rows)
	if err != nil {
		return nil, false, err
	}
	result := make([]VariableMetadataUse, 0, len(rows))
	for _, row := range rows {
		tn := variableRelationText(row.OwnerTN)
		kind := metadataOwnerKind(tn)
		item := VariableMetadataUse{Role: "metadata_value_variable", OwnerTN: tn, OwnerKind: kind,
			OwnerOI: row.OwnerOI, OwnerVersion: row.OwnerVersion, OwnerDisplayVersion: displayVersion(row.OwnerVersion), Seq: row.Seq,
			OwnerDXFElement: objectRefDXFElement(kind), OwnerDXFReference: objectRefDXFReference(kind),
			MetadataOI: row.MetadataOI, MetadataName: variableRelationText(row.Name), MetadataDescription: variableRelationText(row.Description), ValueText: variableRelationText(row.Value),
			MetadataDXFElement: objectRefDXFElement("metadata"), MetadataDXFReference: objectRefDXFReference("metadata")}
		item.OwnerName = row.Owner["NAME"].ReadText()
		result = append(result, item)
	}
	kept, truncated := readWithinComponentUseBound(result, bound)
	return kept, truncated, nil
}

// applyMetadataOwner copies over the parts of a resolved owner the metadata
// reads take, which is every part the owner actually answered for.
func applyMetadataOwner(owner ObjectRef, name, dxfElement, dxfReference *string, version *int64, ownerDisplayVersion *string) {
	if owner.Name != "" {
		*name = owner.Name
	}
	if owner.DXFElement != "" {
		*dxfElement = owner.DXFElement
	}
	if owner.DXFReference != "" {
		*dxfReference = owner.DXFReference
	}
	if owner.Version != 0 {
		*version = owner.Version
		*ownerDisplayVersion = owner.DisplayVersion
	}
}

func metadataOwnerKind(ownerTN string) string {
	domain, _ := designmodel.RelationOwnerDomainForTable("OBJECT_X_METADATA")
	return domain.Kind(strings.TrimSpace(ownerTN))
}

// variableDataFileLayoutUses reads the DATAAREA and XMLAREA mapping rows that
// name this variable, each at the data-file version its mode selects. The
// published list is bounded the way every describe list is; object where-used
// passes zero because it has to answer for every user.
func (s Store) variableDataFileLayoutUses(ctx context.Context, oi int64, mode string, bound int) ([]VariableDataFileLayoutUse, bool, error) {
	var result []VariableDataFileLayoutUse
	truncated := false
	for _, source := range variableLayoutSources {
		found, err := s.variableDataFileLayoutUsesFromTable(ctx, source.table, source.includeLogical, []int64{oi}, mode, bound)
		if err != nil {
			return result, truncated, err
		}
		kept, cut := readWithinComponentUseBound(found[oi], bound)
		result = append(result, kept...)
		truncated = truncated || cut
	}
	return result, truncated, nil
}

// variableDataFileLayoutUsesLevel reads the data-file layout rows that map every
// variable one walk level holds, one statement per mapping table for the whole
// level, and groups them by the variable each row maps. The level read names the
// same selected version the single-variable read does, so the walk and the
// describe list answer alike.
func (s Store) variableDataFileLayoutUsesLevel(ctx context.Context, ois []int64, mode string) (map[int64][]VariableDataFileLayoutUse, error) {
	result := make(map[int64][]VariableDataFileLayoutUse, len(ois))
	for _, source := range variableLayoutSources {
		found, err := s.variableDataFileLayoutUsesFromTable(ctx, source.table, source.includeLogical, ois, mode, 0)
		if err != nil {
			return nil, err
		}
		for ref, items := range found {
			result[ref] = append(result[ref], items...)
		}
	}
	return result, nil
}

// variableLayoutSources names the two mapping tables a data file maps a variable
// in. XMLAREA rows carry the logical path DATAAREA rows do not.
var variableLayoutSources = []struct {
	table          string
	includeLogical bool
}{
	{table: "DATAAREA"},
	{table: "XMLAREA", includeLogical: true},
}

// variableDataFileLayoutUsesFromTable reads the data-file layout rows that map
// the named variables, at the one data-file version the mode selects: the newest
// stored version, or the approved version with the newest-version fallback for a
// data file that holds none. It is the version `datafile describe` returns and the
// one `object where-used` names, so the describe list and the walk agree, and it
// groups the rows by the variable each one maps.
//
// A mapping row belongs to the data-file version that stores it, not to the
// variable, so a variable keeps one list per stored version of the file, and a
// superseded Trashcan or Archived version is not a user of the variable. The
// filter belongs in the statement rather than in a pass over the returned rows
// because the read carries the caller's row cap: across every historical version
// one variable can map more rows than the bound, so filtering afterwards would
// let a historical version's rows spend the bound and push the current rows out.
// A caller that names many variables passes zero, because a cap applies to the
// whole batch.
func (s Store) variableDataFileLayoutUsesFromTable(ctx context.Context, table string, includeLogical bool, ois []int64, mode string, bound int) (map[int64][]VariableDataFileLayoutUse, error) {
	result := make(map[int64][]VariableDataFileLayoutUse, len(ois))
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return result, err
	}
	for _, column := range []string{"OWNER_OI", "OWNER_VERSION", "RECORD_NUM", "SEQ_NUM", "VARIABLE_OI"} {
		hasColumn, err := s.tableHasColumn(ctx, table, column)
		if err != nil || !hasColumn {
			return result, err
		}
	}
	spec := rowstore.VariableLayoutRead{Table: table, Approved: mode == "approved", Limit: componentUseReadLimit(bound)}
	if len(ois) == 1 {
		spec.VariableOI = ois[0]
	} else {
		spec.VariableOIs = ois
	}
	optional := []string{"USAGE", "FORMATTYPE", "OFFSETCOLUMN", "LENGTH"}
	if includeLogical {
		optional = append(optional, "LOGICALPATH")
	}
	for _, column := range optional {
		hasColumn, err := s.tableHasColumn(ctx, table, column)
		if err != nil {
			return result, err
		}
		if hasColumn {
			spec.Fields = append(spec.Fields, column)
		}
	}
	rows, _, err := s.readModel.VariableLayoutUses(ctx, spec)
	if err != nil {
		return result, err
	}
	for _, row := range rows {
		item := VariableDataFileLayoutUse{Table: row.Table, DataFileOI: row.OwnerOI, DataFileVersion: row.OwnerVersion,
			DisplayVersion: displayVersion(row.OwnerVersion), DataFileName: variableRelationText(row.Name), Status: row.Status, StatusLabel: VersionStatusLabel(row.Status),
			RecordNum: row.RecordNum, Seq: row.Seq, UsageCode: variableRelationText(row.Usage), FormatTypeCode: variableRelationText(row.FormatType),
			Offset: variableRelationText(row.Offset), Length: variableRelationText(row.Length), LogicalPath: variableRelationText(row.LogicalPath), ownerPresent: row.OwnerPresent}
		item.Usage = dataFileEnumLabel("USAGE", item.UsageCode)
		item.FormatType = variableEnumLabel("FORMATTYPE", item.FormatTypeCode)
		result[row.VariableOI] = append(result[row.VariableOI], item)
	}
	return result, nil
}

// componentEntryReadGrowth widens the COMPONENT_X_VAR entry read of a bounded
// answer. A heavily used variable keeps its historical entries: the run moved to
// another list and the old entry stayed, and COMPONENT keeps one row per owner
// version. A bounded answer therefore cannot spend its bound on entries, because
// the entries that survive resolution can be fewer than it publishes; it reads a
// wider window until the answer has bound holders or the entries run out.
const componentEntryReadGrowth = 8

// variableComponentUses reads the components that hold a run of one variable.
// bound caps how many holders the answer publishes and reports whether more
// current holders exist; a caller that must answer completely passes zero.
//
// Two rows say who holds a run. The COMPONENT_X_VAR entry names the list that holds
// it, the entry's position in that list, and the run's extent in the component text;
// the COMPONENT row whose MANYVAR_OI names that list names the owner - a paragraph
// or page (a MESSAGE row), a library component or a page template - and the stored
// version of that owner that holds the list, and its own SEQ_NUM is the component's
// position in that owner's composition. The list row's OWNER_OI cannot name an owner
// by itself: it carries no owner table and no owner version, and MESSAGE,
// LIBRARYCOMPONENT and PAGETEMPLATE issue object numbers independently, so
// resolving that number as a paragraph names whichever MESSAGE row shares it and
// attributes the run to the newest version whether or not that version still holds it.
//
// The store's selected mode decides which owner version may be named, through the
// same published-version filter every other component-use read applies: a run that
// an owner's published version no longer holds names no user. Holders publish in the
// order the list read returns its entries, and a list two components name publishes
// the run once per holder.
//
// A bounded answer reads entries, resolves them to holders and filters the versions,
// and only then applies its bound, so a current holder is never displaced by the
// historical entries that share its variable. The entry read orders by the owner number
// the list row stores, then the entry position, then the list pointer, so a wider window
// returns the rows it already read and answers what one wider read would.
func (s Store) variableComponentUses(ctx context.Context, oi int64, bound int) ([]VariableComponentUse, bool, error) {
	hasComponents, exists, err := s.variableComponentTables(ctx)
	if err != nil || !exists {
		return nil, false, err
	}
	window := componentUseReadLimit(bound)
	for {
		entries, _, err := s.readModel.VariableComponentUses(ctx, []int64{oi}, window)
		if err != nil {
			return nil, false, err
		}
		holders, err := s.variableComponentHolders(ctx, entries[oi], hasComponents)
		if err != nil {
			return nil, false, err
		}
		if bound > 0 && len(holders) > bound {
			// Current holders beyond the bound exist, whichever entries are still unread.
			return holders[:bound], true, nil
		}
		if bound <= 0 || len(entries[oi]) < window {
			// The entries ran out, so this answer names every current holder.
			return holders, false, nil
		}
		window *= componentEntryReadGrowth
	}
}

// variableComponentUsesLevel reads the component runs of every variable one walk
// level holds in one statement, then resolves each variable's holders in the order
// the level read returned them.
func (s Store) variableComponentUsesLevel(ctx context.Context, ois []int64) (map[int64][]VariableComponentUse, error) {
	result := make(map[int64][]VariableComponentUse, len(ois))
	hasComponents, exists, err := s.variableComponentTables(ctx)
	if err != nil || !exists {
		return result, err
	}
	entries, _, err := s.readModel.VariableComponentUses(ctx, ois, 0)
	if err != nil {
		return nil, err
	}
	for _, oi := range ois {
		holders, err := s.variableComponentHolders(ctx, entries[oi], hasComponents)
		if err != nil {
			return nil, err
		}
		result[oi] = holders
	}
	return result, nil
}

// variableComponentTables reports whether the component run tables exist: whether
// COMPONENT_X_VAR is there at all, and whether COMPONENT can name a holder. A list
// row can outlive the component that names it. Nothing stored then says who holds
// the run, so it names no owner rather than an owner guessed from the list row's
// number.
func (s Store) variableComponentTables(ctx context.Context) (hasComponents, exists bool, err error) {
	if exists, err = s.tableExists(ctx, "COMPONENT_X_VAR"); err != nil || !exists {
		return false, false, err
	}
	hasComponents, err = s.tableExists(ctx, "COMPONENT")
	return hasComponents, true, err
}

// variableComponentHolders publishes every entry whose list a component names and
// whose owner version the selected mode publishes, in the order the entries came
// back. hasComponents says whether COMPONENT exists to name a holder at all.
func (s Store) variableComponentHolders(ctx context.Context, entries []designmodel.VariableComponentUse, hasComponents bool) ([]VariableComponentUse, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	lists := make([]int64, 0, len(entries))
	extents := make(map[componentListEntry]componentRunExtent, len(entries))
	for _, entry := range entries {
		lists = append(lists, entry.ListOI)
		extents[componentListEntry{listOI: entry.ListOI, seq: entry.ListSeq}] = componentRunExtent{length: variableRelationText(entry.Length), offset: variableRelationText(entry.Offset)}
	}
	holders := map[int64][]designmodel.ComponentListOwner{}
	if hasComponents {
		owners, _, err := s.readModel.ComponentListOwners(ctx, "MANYVAR_OI", lists)
		if err != nil {
			return nil, err
		}
		for _, owner := range owners {
			holders[owner.ListOI] = append(holders[owner.ListOI], owner)
		}
	}
	uses := make([]ComponentUse, 0, len(entries))
	for _, entry := range entries {
		for _, holder := range holders[entry.ListOI] {
			// RelationOI and RelationSeq carry the list row back to the published item:
			// they are the two columns that key it.
			uses = append(uses, ComponentUse{
				OwnerTN: holder.OwnerTN, OwnerOI: holder.OwnerOI, OwnerVersion: holder.OwnerVersion, Seq: holder.Seq,
				RelationOI: holder.ListOI, RelationSeq: entry.ListSeq,
			})
		}
	}
	uses, err := s.selectedComponentUses(ctx, uses)
	if err != nil {
		return nil, err
	}
	items := make([]VariableComponentUse, 0, len(uses))
	for _, use := range uses {
		extent := extents[componentListEntry{listOI: use.RelationOI, seq: use.RelationSeq}]
		items = append(items, VariableComponentUse{
			ComponentOI: use.RelationOI, Seq: use.Seq,
			OwnerOI: use.OwnerOI, OwnerVersion: use.OwnerVersion, OwnerName: use.OwnerName,
			Length: extent.length, Offset: extent.offset,
			OwnerTN: use.OwnerTN, OwnerKind: componentOwnerKind(use.OwnerTN),
		})
	}
	return items, nil
}

// componentListEntry identifies one COMPONENT_X_VAR row by the two columns that key
// it: the list it belongs to and the entry's position in that list.
type componentListEntry struct{ listOI, seq int64 }

// componentRunExtent keeps the extent of the run in the component text, which the
// list row stores beside the entry.
type componentRunExtent struct{ length, offset string }
