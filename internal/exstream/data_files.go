package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// defaultDataFileLayoutPageSize is the layout page `datafile describe` shows
// when the caller names no limit. It is a page size, not a bound on the file:
// the offset and limit flags reach every item of a larger layout.
const defaultDataFileLayoutPageSize = 100

// dataFileLayoutPage selects the layout items one data-file describe returns.
// A page is described against the same count the read returned, so Truncated
// and NextOffset speak about the page and not about a silent cap.
//
// Field selects only the rows one field reference names, which is what
// `--field` asks for: the page, the count and the truncation then speak about
// the matching rows rather than about the whole layout.
type dataFileLayoutPage struct {
	Offset int
	Limit  int
	Field  string
}

func (page dataFileLayoutPage) bounded() dataFileLayoutPage {
	if page.Limit <= 0 {
		page.Limit = defaultDataFileLayoutPageSize
	}
	if page.Offset < 0 {
		page.Offset = 0
	}
	return page
}

func (s Store) dataFileDetails(ctx context.Context, object ObjectRef, row map[string]string, page dataFileLayoutPage) (DataFileDetails, error) {
	page = page.bounded()
	aux, err := s.dataFileAux(ctx, object.OI, object.Version)
	if err != nil {
		return DataFileDetails{}, err
	}
	value := func(keys ...string) string {
		for _, key := range keys {
			if strings.TrimSpace(aux[key]) != "" {
				return aux[key]
			}
			if strings.TrimSpace(row[key]) != "" {
				return row[key]
			}
		}
		return ""
	}
	hasValue := func(keys ...string) bool {
		for _, key := range keys {
			if strings.TrimSpace(value(key)) != "" {
				return true
			}
		}
		return false
	}

	folderPath := ""
	var folderRef *ObjectRef
	if folderOI := parseInt(row["FOLDER_OI"]); folderOI != 0 {
		folders, err := s.folders(ctx)
		if err != nil {
			return DataFileDetails{}, err
		}
		folderPath = resolveFolderPath(folders, folderOI)
		folderRef = folderObjectRef(folders, folderOI)
	}

	details := DataFileDetails{
		Summary: DataFileSummary{
			OI:             object.OI,
			Version:        object.Version,
			DisplayVersion: object.DisplayVersion,
			Name:           object.Name,
			Description:    row["DESCRIPTION"],
			FolderOI:       row["FOLDER_OI"],
			FolderPath:     folderPath,
			Folder:         folderRef,
			TypeCode:       row["FILETYPE"],
			Type:           dataFileEnumLabel("FILETYPE", row["FILETYPE"]),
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
		Basic: DataFileBasic{
			FileFormatCode:            row["FILEFORMAT"],
			FileFormat:                dataFileEnumLabel("FILEFORMAT", row["FILEFORMAT"]),
			DataMappingMethodCode:     row["DATAMAPPINGTYPE"],
			DataMappingMethod:         dataFileEnumLabel("DATAMAPPINGTYPE", row["DATAMAPPINGTYPE"]),
			DataMappingSource:         firstNonEmpty(value("SAMPLEFILE"), value("LOCALFILE"), row["FILESPEC"]),
			Delimiter:                 row["DELIMITER"],
			FieldsMayBeQuotedCode:     row["QUOTED"],
			FieldsMayBeQuoted:         dataFileEnumLabel("BOOL", row["QUOTED"]),
			QuoteChar:                 row["QUOTECHAR"],
			ReferenceKeyLayoutCode:    row["LOOKUPTYPE"],
			ReferenceKeyLayout:        dataFileEnumLabel("LOOKUPTYPE", row["LOOKUPTYPE"]),
			KeyVariableOI:             row["KEYVARIABLE_OI"],
			RecordsPerCustomer:        row["RECSPERSET"],
			RecordTypeIndicatorOffset: row["FLAGCOLUMN"],
			RecordTypeIndicatorSize:   row["FLAGSIZE"],
		},
		Advanced: DataFileAdvanced{
			CharacterSetCode:           row["CHARSET"],
			CharacterSet:               dataFileEnumLabel("CHARSET", row["CHARSET"]),
			ByteOrderCode:              row["BYTEORDER"],
			ByteOrder:                  dataFileEnumLabel("BYTEORDER", row["BYTEORDER"]),
			IOTimeCode:                 row["IOTIME"],
			IOTime:                     dataFileEnumLabel("IOTIME", row["IOTIME"]),
			RecordTypeCode:             row["RECORDTYPE"],
			RecordType:                 dataFileEnumLabel("RECORDTYPE", row["RECORDTYPE"]),
			FixedRecordLength:          row["FLRECSIZE"],
			LimitDataMappingRecords:    row["NUMDATAMAPRECS"],
			HeaderCount:                row["NUMHEADERS"],
			ValidationRecordCode:       row["DOVERIFY"],
			ValidationRecord:           dataFileEnumLabel("BOOL", row["DOVERIFY"]),
			FileCanBeUpdatedCode:       row["UPDATEABLE"],
			FileCanBeUpdated:           dataFileEnumLabel("BOOL", row["UPDATEABLE"]),
			RuleOI:                     row["RULE_OI"],
			RuleRuntimeCode:            row["RULERUNTIME"],
			RuleRuntime:                dataFileEnumLabel("RULERUNTIME", row["RULERUNTIME"]),
			XMLNamespaceSupportCode:    row["E_NAMESPACE_MODE"],
			XMLNamespaceSupport:        dataFileEnumLabel("BOOL", row["E_NAMESPACE_MODE"]),
			XMLEndAtClosingTagCode:     row["XML_END_AT_END_TAG"],
			XMLEndAtClosingTag:         dataFileEnumLabel("BOOL", row["XML_END_AT_END_TAG"]),
			CompositionStructuringCode: row["STRUCT_SECT_COMP"],
			CompositionStructuring:     dataFileEnumLabel("BOOL", row["STRUCT_SECT_COMP"]),
			TransformXMLCode:           row["E_TRANSFORM_XML"],
			TransformXML:               dataFileEnumLabel("BOOL", row["E_TRANSFORM_XML"]),
			XSLFileVariableOI:          row["XSL_FILE_VAR_OI"],
		},
		SourceFiles: &DataFileSourceFiles{
			FileSpec:              row["FILESPEC"],
			LocalFile:             aux["LOCALFILE"],
			SampleFile:            aux["SAMPLEFILE"],
			LocalUpdateFile:       aux["LOCALUPDATEFILE"],
			UpdateFile:            aux["UPDATEFILE"],
			TestAlias:             aux["TESTALIAS"],
			ProductionAlias:       aux["PRODALIAS"],
			HasTestDSN:            hasValue("TESTDSN"),
			HasProductionDSN:      hasValue("PRODDSN"),
			HasTestUsername:       hasValue("TESTUSERNAME"),
			HasProductionUsername: hasValue("PRODUSERNAME"),
		},
		DataSources: DataFileSources{
			TestTypeCode:            row["TESTDATASOURCETYPE"],
			TestType:                dataFileEnumLabel("DATASOURCETYPE", row["TESTDATASOURCETYPE"]),
			TestFile:                firstNonEmpty(value("LOCALFILE"), value("SAMPLEFILE"), row["FILESPEC"]),
			TestValidateCode:        row["VALIDATE_XSD_TEST"],
			TestValidate:            dataFileEnumLabel("BOOL", row["VALIDATE_XSD_TEST"]),
			TestSchema:              value("TESTSCHEMA", "SCHEMA_FILE_TEST"),
			ProductionTypeCode:      row["PRODDATASOURCETYPE"],
			ProductionType:          dataFileEnumLabel("DATASOURCETYPE", row["PRODDATASOURCETYPE"]),
			ProductionFile:          firstNonEmpty(value("UPDATEFILE"), row["FILESPEC"]),
			ProductionValidateCode:  row["VALIDATE_XSD_PROD"],
			ProductionValidate:      dataFileEnumLabel("BOOL", row["VALIDATE_XSD_PROD"]),
			ProductionSchema:        value("PRODSCHEMA", "SCHEMA_FILE_PROD"),
			PackageProductionSchema: row["PKG_LOCAL_SCHEMA"],
		},
		XSLT: &DataFileXSLT{
			TransformXMLCode:              row["E_TRANSFORM_XML"],
			TransformXML:                  dataFileEnumLabel("BOOL", row["E_TRANSFORM_XML"]),
			XSLFileVariableOI:             row["XSL_FILE_VAR_OI"],
			TestXSLFile:                   aux["XSL_FILE_TEST"],
			ProductionXSLFile:             aux["XSL_FILE_PROD"],
			TestSchemaFile:                aux["SCHEMA_FILE_TEST"],
			ProductionSchemaFile:          aux["SCHEMA_FILE_PROD"],
			TestValidateCode:              row["VALIDATE_XSD_TEST"],
			TestValidate:                  dataFileEnumLabel("BOOL", row["VALIDATE_XSD_TEST"]),
			ProductionValidateCode:        row["VALIDATE_XSD_PROD"],
			ProductionValidate:            dataFileEnumLabel("BOOL", row["VALIDATE_XSD_PROD"]),
			PackageLocalXSLTCode:          row["PKG_LOCAL_XSLT"],
			PackageLocalXSLT:              dataFileEnumLabel("BOOL", row["PKG_LOCAL_XSLT"]),
			PackageLocalSchemaCode:        row["PKG_LOCAL_SCHEMA"],
			PackageLocalSchema:            dataFileEnumLabel("BOOL", row["PKG_LOCAL_SCHEMA"]),
			TestValidationNamespace:       aux["TESTVALIDATEXMLNS"],
			ProductionValidationNamespace: aux["PRODVALIDATEXMLNS"],
		},
		WebService: &DataFileWebService{
			HasTestURL:                 hasValue("WEBSVCTESTURL"),
			HasProductionURL:           hasValue("WEBSVCPRODURL"),
			TestURLVariableOI:          aux["TESTURLVAR"],
			ProductionURLVariableOI:    aux["PRODURLVAR"],
			HasTestSOAPAction:          hasValue("WEBSVCTESTACTION"),
			HasProductionSOAPAction:    hasValue("WEBSVCPRODACTION"),
			SOAPOperationName:          aux["SOAPOPERATIONNAME"],
			SchemaRootQName:            aux["SCHEMAROOTQNAME"],
			TestBitmask:                row["WEBSVCTESTBITMASK"],
			ProductionBitmask:          row["WEBSVCPRODBITMASK"],
			HTTPAuthEnabledCode:        aux["USEHTTPAUTH"],
			HTTPAuthEnabled:            dataFileEnumLabel("BOOL", aux["USEHTTPAUTH"]),
			HasStaticHTTPAuthUser:      hasValue("HTTPAUTHUSER"),
			HasStaticHTTPAuthPassword:  hasValue("HTTPAUTHPASS"),
			HTTPAuthUserVariableOI:     aux["HTTPAUTHUSERVAR"],
			HTTPAuthPasswordVariableOI: aux["HTTPAUTHPASSVAR"],
			HTTPHeadersVariableOI:      aux["HTTPHEADERSVAR"],
			HTTPResponseCodeVariableOI: aux["HTTPRESPCODEVAR"],
		},
		Interactive: DataFileInteractive{
			Description:          row["LDDESCRIPTION"],
			FileExtension:        row["LDEXTENSION"],
			PlaceholderOI:        row["LDPLACEHOLDER_OI"],
			ContentUseCode:       row["LDUSE"],
			ContentUse:           dataFileEnumLabel("LDUSE", row["LDUSE"]),
			EmbedCode:            row["LDEMBED"],
			Embed:                dataFileEnumLabel("BOOL", row["LDEMBED"]),
			EmbedFulfillmentCode: row["LDEMBED_FULFILL"],
			EmbedFulfillment:     dataFileEnumLabel("BOOL", row["LDEMBED_FULFILL"]),
			IOMask:               row["LDEMBED_IOMASK"],
		},
	}

	if keyOI := parseInt(row["KEYVARIABLE_OI"]); keyOI != 0 {
		ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "key_variable", keyOI)
		if err != nil {
			return details, err
		}
		details.Basic.KeyVariable = ref
	}
	if ruleOI := parseInt(row["RULE_OI"]); ruleOI != 0 {
		ref, ruleText, err := s.lookupLibraryRule(ctx, ruleOI)
		if err != nil {
			return details, err
		}
		details.Advanced.Rule = ruleFindingRef(ref)
		details.Advanced.RuleText = ruleText
		details.Advanced.HasRuleText = strings.TrimSpace(ruleText) != ""
	}
	if xslVarOI := parseInt(row["XSL_FILE_VAR_OI"]); xslVarOI != 0 && details.XSLT != nil {
		ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "xsl_file_variable", xslVarOI)
		if err != nil {
			return details, err
		}
		details.XSLT.XSLFileVariable = &ref
	}
	if details.WebService != nil {
		dataFileVariableRefs := []struct {
			oi     string
			role   string
			assign func(*ObjectRef)
		}{
			{details.WebService.TestURLVariableOI, "test_url_variable", func(ref *ObjectRef) { details.WebService.TestURLVariable = ref }},
			{details.WebService.ProductionURLVariableOI, "production_url_variable", func(ref *ObjectRef) { details.WebService.ProductionURLVariable = ref }},
			{details.WebService.HTTPAuthUserVariableOI, "http_auth_user_variable", func(ref *ObjectRef) { details.WebService.HTTPAuthUserVariable = ref }},
			{details.WebService.HTTPAuthPasswordVariableOI, "http_auth_password_variable", func(ref *ObjectRef) { details.WebService.HTTPAuthPasswordVariable = ref }},
			{details.WebService.HTTPHeadersVariableOI, "http_headers_variable", func(ref *ObjectRef) { details.WebService.HTTPHeadersVariable = ref }},
			{details.WebService.HTTPResponseCodeVariableOI, "http_response_code_variable", func(ref *ObjectRef) { details.WebService.HTTPResponseCodeVariable = ref }},
		}
		for _, item := range dataFileVariableRefs {
			if oi := parseInt(item.oi); oi != 0 {
				ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", item.role, oi)
				if err != nil {
					return details, err
				}
				item.assign(&ref)
			}
		}
	}
	if placeholderOI := parseInt(row["LDPLACEHOLDER_OI"]); placeholderOI != 0 {
		ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "placeholder_variable", placeholderOI)
		if err != nil {
			return details, err
		}
		details.Interactive.PlaceholderName = ref.Name
	}
	if details.XSLT != nil && !hasDataFileXSLT(*details.XSLT) {
		details.XSLT = nil
	}
	if details.WebService != nil && !hasDataFileWebService(*details.WebService) {
		details.WebService = nil
	}
	details.Layout, err = s.dataFileLayout(ctx, object.OI, object.Version, row, page)
	if err != nil {
		return details, err
	}
	details.XMLAttributes, err = s.dataFileXMLAttributes(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	nameLayoutAttributes(details.Layout.Items, details.XMLAttributes)
	details.WhereUsed, err = s.dataFileWhereUsed(ctx, object.OI)
	if err != nil {
		return details, err
	}
	details.Warnings = dataFileEnumWarnings(row, details.Layout.Items)
	return details, nil
}

// codeIsStoredDefault reports whether a code column holds its stored default.
// An ordinary code column holds 0; a catalog bit publishes false instead, so
// an all-default block stays hidden whichever spelling it carries.
func codeIsStoredDefault(code string) bool {
	switch strings.TrimSpace(code) {
	case "", "0", "false":
		return true
	default:
		return false
	}
}

func hasDataFileXSLT(v DataFileXSLT) bool {
	return !codeIsStoredDefault(v.TransformXMLCode) ||
		strings.TrimSpace(v.XSLFileVariableOI) != "" ||
		strings.TrimSpace(v.TestXSLFile) != "" ||
		strings.TrimSpace(v.ProductionXSLFile) != "" ||
		strings.TrimSpace(v.TestSchemaFile) != "" ||
		strings.TrimSpace(v.ProductionSchemaFile) != "" ||
		!codeIsStoredDefault(v.TestValidateCode) ||
		!codeIsStoredDefault(v.ProductionValidateCode) ||
		!codeIsStoredDefault(v.PackageLocalXSLTCode) ||
		!codeIsStoredDefault(v.PackageLocalSchemaCode) ||
		strings.TrimSpace(v.TestValidationNamespace) != "" ||
		strings.TrimSpace(v.ProductionValidationNamespace) != ""
}

func hasDataFileWebService(v DataFileWebService) bool {
	return v.HasTestURL ||
		v.HasProductionURL ||
		strings.TrimSpace(v.TestURLVariableOI) != "" ||
		strings.TrimSpace(v.ProductionURLVariableOI) != "" ||
		v.HasTestSOAPAction ||
		v.HasProductionSOAPAction ||
		strings.TrimSpace(v.SOAPOperationName) != "" ||
		strings.TrimSpace(v.SchemaRootQName) != "" ||
		!codeIsStoredDefault(v.TestBitmask) ||
		!codeIsStoredDefault(v.ProductionBitmask) ||
		!codeIsStoredDefault(v.HTTPAuthEnabledCode) ||
		v.HasStaticHTTPAuthUser ||
		v.HasStaticHTTPAuthPassword ||
		strings.TrimSpace(v.HTTPAuthUserVariableOI) != "" ||
		strings.TrimSpace(v.HTTPAuthPasswordVariableOI) != "" ||
		strings.TrimSpace(v.HTTPHeadersVariableOI) != "" ||
		strings.TrimSpace(v.HTTPResponseCodeVariableOI) != ""
}

func (s Store) dataFileAux(ctx context.Context, oi, version int64) (map[string]string, error) {
	result := map[string]string{}
	exists, err := s.tableExists(ctx, "EX_DATAFILE_AUX")
	if err != nil || !exists {
		return result, err
	}
	if s.readModel == nil {
		return result, fmt.Errorf("datafiles require the shared read model")
	}
	header, err := s.readModel.DataFileAux(ctx, oi, version)
	if err != nil {
		return result, err
	}
	for column, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			result[column] = value
		}
	}
	return result, nil
}

func (s Store) dataFileLayout(ctx context.Context, oi, version int64, row map[string]string, page dataFileLayoutPage) (DataFileLayout, error) {
	records, err := s.dataFileRecords(ctx, oi, version)
	if err != nil {
		return DataFileLayout{}, err
	}
	xml := row["FILEFORMAT"] == "10"
	kind := dataFileEnumLabel("FILEFORMAT", row["FILEFORMAT"])
	if xml {
		kind = "xml"
	}
	if strings.TrimSpace(page.Field) != "" {
		if xml {
			return s.xmlDataFileFieldLayout(ctx, oi, version, records, page)
		}
		return s.recordDataFileFieldLayout(ctx, oi, version, kind, records, page)
	}
	if xml {
		layout, err := s.xmlDataFileLayout(ctx, oi, version, page)
		layout.Records = records
		return layout, err
	}
	layout, err := s.recordDataFileLayout(ctx, oi, version, kind, records, page)
	layout.Records = records
	return layout, err
}

// xmlDataFileFieldLayout lists only the XML layout rows one field reference
// names, paged over those rows.
func (s Store) xmlDataFileFieldLayout(ctx context.Context, oi, version int64, records []DataFileRecord, page dataFileLayoutPage) (DataFileLayout, error) {
	layout, err := s.dataFileWholeLayout(ctx, oi, version, "xml", true, "XMLLAYOUT")
	layout.Records = records
	if err != nil {
		return layout, err
	}
	return pageDataFieldLayout(layout, page), nil
}

// recordDataFileFieldLayout lists only the record layout rows one field
// reference names, paged over those rows.
func (s Store) recordDataFileFieldLayout(ctx context.Context, oi, version int64, kind string, records []DataFileRecord, page dataFileLayoutPage) (DataFileLayout, error) {
	layout, err := s.dataFileWholeLayout(ctx, oi, version, kind, false, "DATAAREA")
	layout.Records = records
	if err != nil {
		return layout, err
	}
	return pageDataFieldLayout(layout, page), nil
}

// pageDataFieldLayout keeps the rows a field reference names and returns one
// page of them. ItemCount is the number of matching rows, so a caller can tell
// "the field is absent" from "the page ended first".
func pageDataFieldLayout(layout DataFileLayout, page dataFileLayoutPage) DataFileLayout {
	page = page.bounded()
	matched := matchDataFieldRows(layout.Items, parseDataFieldQuery(page.Field))
	result := DataFileLayout{Kind: layout.Kind, ItemCount: len(matched), Records: layout.Records}
	start := page.Offset
	if start > len(matched) {
		start = len(matched)
	}
	end := start + page.Limit
	if end > len(matched) {
		end = len(matched)
	}
	result.Items = matched[start:end]
	if page.Offset > 0 {
		result.Offset = page.Offset
	}
	if end < len(matched) {
		result.Truncated = true
		result.NextOffset = end
	}
	return result
}

func (s Store) dataFileRecords(ctx context.Context, oi, version int64) ([]DataFileRecord, error) {
	exists, err := s.tableExists(ctx, "LAYOUT")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.dataFileRows(ctx, "LAYOUT", rowstore.DataFileRead{OwnerColumn: "OWNER_OI", Owners: []int64{oi}, Version: &version, Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}}})
	if err != nil {
		return nil, err
	}
	var records []DataFileRecord
	for _, row := range rows {
		records = append(records, DataFileRecord{
			RecordNum: parseInt(row.Text("SEQ_NUM")), Indicator: row.Text("INDICATOR"), Section: row.Text("SECTION"),
			IsNewCustomer: truthyDBValue(row.Text("ISNEWCUSTOMER")), IsNewRecipient: truthyDBValue(row.Text("ISNEWRECIPIENT")),
			IsNewAccount: truthyDBValue(row.Text("ISNEWACCOUNT")), FirstOnly: truthyDBValue(row.Text("FIRSTONLY")), IgnoreRecord: truthyDBValue(row.Text("IGNOREREC")),
			IOTimeCode: row.Text("IOTIME"), IOTime: dataFileEnumLabel("IOTIME", row.Text("IOTIME")),
		})
	}
	return records, nil
}

func recordIndicatorMap(records []DataFileRecord) map[int64]string {
	result := map[int64]string{}
	for _, record := range records {
		if record.Indicator != "" {
			result[record.RecordNum] = record.Indicator
		}
	}
	return result
}

func (s Store) xmlDataFileLayout(ctx context.Context, oi, version int64, page dataFileLayoutPage) (DataFileLayout, error) {
	return s.readDataFileLayout(ctx, oi, version, "xml", true, nil, page)
}

func (s Store) dataFileXMLAttributes(ctx context.Context, oi, version int64) ([]DataFileXMLAttribute, error) {
	exists, err := s.tableExists(ctx, "XMLATTRIB")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.dataFileRows(ctx, "XMLATTRIB", rowstore.DataFileRead{OwnerColumn: "OWNER_OI", Owners: []int64{oi}, Version: &version, Order: []rowstore.OrderTerm{{Column: "TAG_NUM"}, {Column: "SEQ_NUM"}}})
	if err != nil {
		return nil, err
	}
	var attributes []DataFileXMLAttribute
	for _, row := range rows {
		attributes = append(attributes, DataFileXMLAttribute{TagNum: parseInt(row.Text("TAG_NUM")), Seq: parseInt(row.Text("SEQ_NUM")), Name: row.Text("ATTNAME"), Value: row.Text("ATTVALUE"), Required: truthyDBValue(row.Text("ISREQUIRED"))})
	}
	return attributes, nil
}

func (s Store) recordDataFileLayout(ctx context.Context, oi, version int64, kind string, records []DataFileRecord, page dataFileLayoutPage) (DataFileLayout, error) {
	if kind == "" {
		kind = "record"
	}
	return s.readDataFileLayout(ctx, oi, version, kind, false, recordIndicatorMap(records), page)
}

func (s Store) dataFileRows(ctx context.Context, table string, spec rowstore.DataFileRead) ([]designmodel.ScalarReadRow, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("datafiles require the shared read model")
	}
	rows, _, err := s.readModel.DataFileRows(ctx, table, spec)
	return rows, err
}

func (s Store) readDataFileLayout(ctx context.Context, oi, version int64, kind string, xml bool, indicators map[int64]string, page dataFileLayoutPage) (DataFileLayout, error) {
	page = page.bounded()
	layout := DataFileLayout{Kind: kind, Offset: page.Offset}
	table := "DATAAREA"
	if xml {
		table = "XMLLAYOUT"
	}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return layout, err
	}
	if s.readModel == nil {
		return layout, fmt.Errorf("datafiles require the shared read model")
	}
	rows, _, err := s.readModel.DataFileLayoutRows(ctx, rowstore.DataFileLayoutRead{XML: xml, OI: oi, Version: version, Offset: page.Offset, Limit: page.Limit})
	if err != nil {
		return layout, err
	}
	for _, row := range rows {
		item := DataFileLayoutItem{
			RecordNum: parseInt(row.Text("RECORD_NUM")), Seq: parseInt(row.Text("SEQ_NUM")), NodeType: "variable",
			Begin: row.Text("OFFSETCOLUMN"), Length: row.Text("LENGTH"), ArrayIndex: row.Text("ARRAYINDEX"),
			UsageCode: row.Text("USAGE"), Usage: dataFileEnumLabel("USAGE", row.Text("USAGE")),
			FormatTypeCode: row.Text("FORMATTYPE"), FormatType: variableEnumLabel("FORMATTYPE", row.Text("FORMATTYPE")),
			VariableName: row.Text("VARIABLE_NAME"), Name: row.Text("VARIABLE_NAME"),
		}
		if oi := parseInt(row.Text("VARIABLE_OI")); oi != 0 {
			item.VariableOI = fmt.Sprint(oi)
		}
		if xml {
			item.TagNum = parseInt(row.Text("TAG_NUM"))
			if row.Stored("SEQ_NUM").IsNull() {
				item.Seq = item.TagNum
			}
			// The tag is the field's own name in the source feed, so it is kept
			// apart from Name, which names the variable the tag maps. A dialect
			// that joins the variable publishes that name here; the tag stays
			// available either way.
			item.TagName = firstNonEmpty(row.Text("TAGNAME255"), row.Text("TAGNAME"))
			item.Name = item.TagName
			if item.VariableOI == "" {
				item.NodeType = "tag"
			} else if !s.dialect.IsAccess() {
				item.Name = item.VariableName
			}
			item.LayoutPath, item.MatchLevels, item.TagTypeCode = row.Text("LEVELTEXT"), row.Text("MATCHLEVELS"), row.Text("TAGTYPE")
			item.NewCustomer, item.NewRecipient, item.Ignore = truthyDBValue(row.Text("NEWCUSTOMER")), truthyDBValue(row.Text("NEWRECIPIENT")), truthyDBValue(row.Text("IGNORETAG"))
			item.SectionUseCode, item.SectionUse, item.SectionName = row.Text("SECTIONUSE"), dataFileEnumLabel("SECTIONUSE", row.Text("SECTIONUSE")), row.Text("SECTIONNAME")
			item.IncludeAll, item.Standalone, item.RequiredAttrs = truthyDBValue(row.Text("INCLUDEALL")), truthyDBValue(row.Text("STANDALONE")), truthyDBValue(row.Text("REQDATTRIBS"))
			item.LogicalPath = row.Text("LOGICALPATH")
			if part, ok := dataFileCount(row.Text("WORDINDEX"), true); ok && part != designstate.ElementTextPart {
				item.AttributeIndex = &part
			}
			if !row.Stored("NUMLEVELS").IsNull() && item.LayoutPath == "" {
				item.LayoutPath = fmt.Sprintf("%s levels", row.Text("NUMLEVELS"))
			}
		} else {
			item.RecordIndicator = indicators[item.RecordNum]
		}
		layout.Items = append(layout.Items, item)
	}
	if s.dialect.IsAccess() {
		if err := s.nameLayoutVariables(ctx, layout.Items); err != nil {
			return layout, err
		}
	}
	layout.ItemCount, err = s.countLayoutRows(ctx, table, oi, version)
	if err != nil {
		return layout, err
	}
	// The count and the items are the same unit, so a page that stops before it
	// is the truncation this reports, and NextOffset names the page after it.
	layout.Truncated = page.Offset+len(layout.Items) < layout.ItemCount
	if layout.Truncated {
		layout.NextOffset = page.Offset + len(layout.Items)
	}
	return layout, nil
}

// dataFilePlacementRelations names the relation rows that place a data file in an
// application. They are registered against EX_DATAFILE, and they are users
// with a reverse walk of their own, so they are not part of dataFileSupportUses:
// `datafile describe` prints the applications that place the file beside the
// objects that reference it, while `object where-used` walks them as users.
var dataFilePlacementRelations = []SupportObjectUse{
	{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_DATAFILE", Role: WhereUsedPlacement},
}

func (s Store) dataFileWhereUsed(ctx context.Context, oi int64) (DataFileWhereUsed, error) {
	var result DataFileWhereUsed
	appOIs, err := s.refOwnerOIs(ctx, "APPL_X_DATAFILE", "REF_OI", oi)
	if err != nil {
		return result, err
	}
	result.Applications, err = s.resolveOIs(ctx, "application", "APPLICATION", appOIs)
	if err != nil {
		return result, err
	}
	result.Objects, result.ObjectsTruncated, err = s.supportObjectUsedBy(ctx, oi, dataFileSupportUses())
	return result, err
}

// dataFileSupportUses names every column and relation that references a data
// file, and it is the one list both commands read: `object describe` resolves each
// owner to the selected version, and `object where-used --kind data_file` walks the
// same list filtered against the version the stored row belongs to. A function
// that reads the file names it in its rows of EFUNC_X_FILE, the only column
// registered from a function to a data file; the same rows are the files
// `function describe` prints. A function has a reverse walk, so the impact
// continues from it.
func dataFileSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "REPORTFILE_OI", Role: "output_queue_report_file"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "SORTFILE_OI", Role: "output_queue_sort_file"},
		{Kind: "output_device", Table: "OUTDEV", Column: "LDDATAFILE_OI", Role: "output_device_live_data_file"},
		{Kind: "function", Table: "EFUNCTION", RelationTable: "EFUNC_X_FILE", Role: "function_file"},
	}
}

func (s Store) refOwnerOIs(ctx context.Context, table, refColumn string, refOI int64) ([]int64, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("reverse references require the shared read model")
	}
	ids, _, err := s.readModel.ReferencingOwners(ctx, table, refColumn, refOI)
	return ids, err
}

// nameLayoutVariables names the variable behind every layout item in one batch,
// after the cursor that produced the items is closed.
//
// The Access bodies named them inside that cursor, one query per item. On a
// profile that allows a single connection that is a deadlock, and the error it
// produced was discarded, so the read returned items with no variable name
// rather than failing.
func (s Store) nameLayoutVariables(ctx context.Context, items []DataFileLayoutItem) error {
	ois := make([]int64, 0, len(items))
	for _, item := range items {
		ois = append(ois, parseInt(item.VariableOI))
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", ois); err != nil {
		return err
	}
	for i := range items {
		oi := parseInt(items[i].VariableOI)
		if oi == 0 {
			continue
		}
		name, err := s.lookupNameByOI(ctx, "E_VARIABLE", oi)
		if err != nil {
			return err
		}
		items[i].VariableName = name
		items[i].Name = name
	}
	return nil
}

// nameLayoutAttributes names the attribute behind each layout item that reads
// one. The stored index counts the attributes of the item's tag in stored order.
func nameLayoutAttributes(items []DataFileLayoutItem, attributes []DataFileXMLAttribute) {
	byTag := map[int64][]string{}
	for _, attribute := range attributes {
		byTag[attribute.TagNum] = append(byTag[attribute.TagNum], attribute.Name)
	}
	for i := range items {
		index, names := items[i].AttributeIndex, byTag[items[i].TagNum]
		if index != nil && *index >= 0 && *index < int64(len(names)) {
			items[i].AttributeName = names[*index]
		}
	}
}

func (s Store) countLayoutRows(ctx context.Context, table string, oi, version int64) (int, error) {
	if s.readModel == nil {
		return 0, fmt.Errorf("datafiles require the shared read model")
	}
	return s.readModel.CountDataFileLayout(ctx, table, oi, version)
}
