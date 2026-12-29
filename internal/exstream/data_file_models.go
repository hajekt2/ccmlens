package exstream

type DataFileDetails struct {
	Summary       DataFileSummary        `json:"summary"`
	Lifecycle     VariableLifecycle      `json:"lifecycle,omitempty"`
	Basic         DataFileBasic          `json:"basic,omitempty"`
	Advanced      DataFileAdvanced       `json:"advanced,omitempty"`
	SourceFiles   *DataFileSourceFiles   `json:"source_files,omitempty"`
	DataSources   DataFileSources        `json:"data_sources,omitempty"`
	XSLT          *DataFileXSLT          `json:"xslt_schema,omitempty"`
	WebService    *DataFileWebService    `json:"web_service,omitempty"`
	Interactive   DataFileInteractive    `json:"interactive,omitempty"`
	Layout        DataFileLayout         `json:"layout,omitempty"`
	XMLAttributes []DataFileXMLAttribute `json:"xml_attributes,omitempty"`
	WhereUsed     DataFileWhereUsed      `json:"where_used,omitempty"`
	Warnings      []string               `json:"warnings,omitempty"`
}

type DataFileSummary struct {
	OI             int64      `json:"oi"`
	Version        int64      `json:"version"`
	DisplayVersion string     `json:"display_version,omitempty"`
	Name           string     `json:"name"`
	Description    string     `json:"description,omitempty"`
	FolderOI       string     `json:"folder_oi,omitempty"`
	FolderPath     string     `json:"folder_path,omitempty"`
	Folder         *ObjectRef `json:"folder,omitempty"`
	TypeCode       string     `json:"type_code,omitempty"`
	Type           string     `json:"type,omitempty"`
}

type DataFileBasic struct {
	FileFormatCode            string    `json:"file_format_code,omitempty"`
	FileFormat                string    `json:"file_format,omitempty"`
	DataMappingMethodCode     string    `json:"data_mapping_method_code,omitempty"`
	DataMappingMethod         string    `json:"data_mapping_method,omitempty"`
	DataMappingSource         string    `json:"data_mapping_source,omitempty"`
	Delimiter                 string    `json:"delimiter,omitempty"`
	FieldsMayBeQuotedCode     string    `json:"fields_may_be_quoted_code,omitempty"`
	FieldsMayBeQuoted         string    `json:"fields_may_be_quoted,omitempty"`
	QuoteChar                 string    `json:"quote_char,omitempty"`
	ReferenceKeyLayoutCode    string    `json:"reference_key_layout_code,omitempty"`
	ReferenceKeyLayout        string    `json:"reference_key_layout,omitempty"`
	KeyVariableOI             string    `json:"key_variable_oi,omitempty"`
	KeyVariable               ObjectRef `json:"key_variable,omitempty"`
	RecordsPerCustomer        string    `json:"records_per_customer,omitempty"`
	RecordTypeIndicatorOffset string    `json:"record_type_indicator_offset,omitempty"`
	RecordTypeIndicatorSize   string    `json:"record_type_indicator_size,omitempty"`
}

type DataFileAdvanced struct {
	CharacterSetCode           string    `json:"character_set_code,omitempty"`
	CharacterSet               string    `json:"character_set,omitempty"`
	ByteOrderCode              string    `json:"byte_order_code,omitempty"`
	ByteOrder                  string    `json:"byte_order,omitempty"`
	IOTimeCode                 string    `json:"io_time_code,omitempty"`
	IOTime                     string    `json:"io_time,omitempty"`
	RecordTypeCode             string    `json:"record_type_code,omitempty"`
	RecordType                 string    `json:"record_type,omitempty"`
	FixedRecordLength          string    `json:"fixed_record_length,omitempty"`
	LimitDataMappingRecords    string    `json:"limit_data_mapping_records,omitempty"`
	HeaderCount                string    `json:"header_count,omitempty"`
	ValidationRecordCode       string    `json:"validation_record_code,omitempty"`
	ValidationRecord           string    `json:"validation_record,omitempty"`
	FileCanBeUpdatedCode       string    `json:"file_can_be_updated_code,omitempty"`
	FileCanBeUpdated           string    `json:"file_can_be_updated,omitempty"`
	RuleOI                     string    `json:"rule_oi,omitempty"`
	Rule                       ObjectRef `json:"rule,omitempty"`
	RuleText                   string    `json:"rule_text,omitempty"`
	HasRuleText                bool      `json:"has_rule_text"`
	RuleRuntimeCode            string    `json:"rule_runtime_code,omitempty"`
	RuleRuntime                string    `json:"rule_runtime,omitempty"`
	XMLNamespaceSupportCode    string    `json:"xml_namespace_support_code,omitempty"`
	XMLNamespaceSupport        string    `json:"xml_namespace_support,omitempty"`
	XMLEndAtClosingTagCode     string    `json:"xml_end_at_closing_tag_code,omitempty"`
	XMLEndAtClosingTag         string    `json:"xml_end_at_closing_tag,omitempty"`
	CompositionStructuringCode string    `json:"composition_structuring_code,omitempty"`
	CompositionStructuring     string    `json:"composition_structuring,omitempty"`
	TransformXMLCode           string    `json:"transform_xml_code,omitempty"`
	TransformXML               string    `json:"transform_xml,omitempty"`
	XSLFileVariableOI          string    `json:"xsl_file_variable_oi,omitempty"`
}

type DataFileSources struct {
	TestTypeCode            string `json:"test_type_code,omitempty"`
	TestType                string `json:"test_type,omitempty"`
	TestFile                string `json:"test_file,omitempty"`
	TestValidateCode        string `json:"test_validate_code,omitempty"`
	TestValidate            string `json:"test_validate,omitempty"`
	TestSchema              string `json:"test_schema,omitempty"`
	ProductionTypeCode      string `json:"production_type_code,omitempty"`
	ProductionType          string `json:"production_type,omitempty"`
	ProductionFile          string `json:"production_file,omitempty"`
	ProductionValidateCode  string `json:"production_validate_code,omitempty"`
	ProductionValidate      string `json:"production_validate,omitempty"`
	ProductionSchema        string `json:"production_schema,omitempty"`
	PackageProductionSchema string `json:"package_production_schema,omitempty"`
}

type DataFileSourceFiles struct {
	FileSpec              string `json:"file_spec,omitempty"`
	LocalFile             string `json:"local_file,omitempty"`
	SampleFile            string `json:"sample_file,omitempty"`
	LocalUpdateFile       string `json:"local_update_file,omitempty"`
	UpdateFile            string `json:"update_file,omitempty"`
	TestAlias             string `json:"test_alias,omitempty"`
	ProductionAlias       string `json:"production_alias,omitempty"`
	HasTestDSN            bool   `json:"has_test_dsn,omitempty"`
	HasProductionDSN      bool   `json:"has_production_dsn,omitempty"`
	HasTestUsername       bool   `json:"has_test_username,omitempty"`
	HasProductionUsername bool   `json:"has_production_username,omitempty"`
}

type DataFileXSLT struct {
	TransformXMLCode              string     `json:"transform_xml_code,omitempty"`
	TransformXML                  string     `json:"transform_xml,omitempty"`
	XSLFileVariableOI             string     `json:"xsl_file_variable_oi,omitempty"`
	XSLFileVariable               *ObjectRef `json:"xsl_file_variable,omitempty"`
	TestXSLFile                   string     `json:"test_xsl_file,omitempty"`
	ProductionXSLFile             string     `json:"production_xsl_file,omitempty"`
	TestSchemaFile                string     `json:"test_schema_file,omitempty"`
	ProductionSchemaFile          string     `json:"production_schema_file,omitempty"`
	TestValidateCode              string     `json:"test_validate_code,omitempty"`
	TestValidate                  string     `json:"test_validate,omitempty"`
	ProductionValidateCode        string     `json:"production_validate_code,omitempty"`
	ProductionValidate            string     `json:"production_validate,omitempty"`
	PackageLocalXSLTCode          string     `json:"package_local_xslt_code,omitempty"`
	PackageLocalXSLT              string     `json:"package_local_xslt,omitempty"`
	PackageLocalSchemaCode        string     `json:"package_local_schema_code,omitempty"`
	PackageLocalSchema            string     `json:"package_local_schema,omitempty"`
	TestValidationNamespace       string     `json:"test_validation_namespace,omitempty"`
	ProductionValidationNamespace string     `json:"production_validation_namespace,omitempty"`
}

type DataFileWebService struct {
	HasTestURL                 bool       `json:"has_test_url,omitempty"`
	HasProductionURL           bool       `json:"has_production_url,omitempty"`
	TestURLVariableOI          string     `json:"test_url_variable_oi,omitempty"`
	TestURLVariable            *ObjectRef `json:"test_url_variable,omitempty"`
	ProductionURLVariableOI    string     `json:"production_url_variable_oi,omitempty"`
	ProductionURLVariable      *ObjectRef `json:"production_url_variable,omitempty"`
	HasTestSOAPAction          bool       `json:"has_test_soap_action,omitempty"`
	HasProductionSOAPAction    bool       `json:"has_production_soap_action,omitempty"`
	SOAPOperationName          string     `json:"soap_operation_name,omitempty"`
	SchemaRootQName            string     `json:"schema_root_qname,omitempty"`
	TestBitmask                string     `json:"test_bitmask,omitempty"`
	ProductionBitmask          string     `json:"production_bitmask,omitempty"`
	HTTPAuthEnabledCode        string     `json:"http_auth_enabled_code,omitempty"`
	HTTPAuthEnabled            string     `json:"http_auth_enabled,omitempty"`
	HasStaticHTTPAuthUser      bool       `json:"has_static_http_auth_user,omitempty"`
	HasStaticHTTPAuthPassword  bool       `json:"has_static_http_auth_password,omitempty"`
	HTTPAuthUserVariableOI     string     `json:"http_auth_user_variable_oi,omitempty"`
	HTTPAuthUserVariable       *ObjectRef `json:"http_auth_user_variable,omitempty"`
	HTTPAuthPasswordVariableOI string     `json:"http_auth_password_variable_oi,omitempty"`
	HTTPAuthPasswordVariable   *ObjectRef `json:"http_auth_password_variable,omitempty"`
	HTTPHeadersVariableOI      string     `json:"http_headers_variable_oi,omitempty"`
	HTTPHeadersVariable        *ObjectRef `json:"http_headers_variable,omitempty"`
	HTTPResponseCodeVariableOI string     `json:"http_response_code_variable_oi,omitempty"`
	HTTPResponseCodeVariable   *ObjectRef `json:"http_response_code_variable,omitempty"`
}

type DataFileInteractive struct {
	Description          string `json:"description,omitempty"`
	FileExtension        string `json:"file_extension,omitempty"`
	PlaceholderOI        string `json:"placeholder_oi,omitempty"`
	PlaceholderName      string `json:"placeholder_name,omitempty"`
	ContentUseCode       string `json:"content_use_code,omitempty"`
	ContentUse           string `json:"content_use,omitempty"`
	EmbedCode            string `json:"embed_code,omitempty"`
	Embed                string `json:"embed,omitempty"`
	EmbedFulfillmentCode string `json:"embed_fulfillment_code,omitempty"`
	EmbedFulfillment     string `json:"embed_fulfillment,omitempty"`
	IOMask               string `json:"io_mask,omitempty"`
}

// Offset and NextOffset page the order: the caller asked for the page starting
// at Offset, and NextOffset names the page after one that did not reach
// ItemCount. Both are absent on the first, complete page.
type DataFileLayout struct {
	Kind       string               `json:"kind,omitempty"`
	ItemCount  int                  `json:"item_count"`
	Offset     int                  `json:"offset,omitempty"`
	NextOffset int                  `json:"next_offset,omitempty"`
	Records    []DataFileRecord     `json:"records,omitempty"`
	Items      []DataFileLayoutItem `json:"items,omitempty"`
	Truncated  bool                 `json:"truncated"`
}

type DataFileRecord struct {
	RecordNum      int64  `json:"record_num"`
	Indicator      string `json:"indicator,omitempty"`
	Section        string `json:"section,omitempty"`
	IsNewCustomer  bool   `json:"is_new_customer,omitempty"`
	IsNewRecipient bool   `json:"is_new_recipient,omitempty"`
	IsNewAccount   bool   `json:"is_new_account,omitempty"`
	FirstOnly      bool   `json:"first_only,omitempty"`
	IgnoreRecord   bool   `json:"ignore_record,omitempty"`
	IOTimeCode     string `json:"io_time_code,omitempty"`
	IOTime         string `json:"io_time,omitempty"`
}

type DataFileLayoutItem struct {
	RecordNum       int64                  `json:"record_num,omitempty"`
	TagNum          int64                  `json:"tag_num,omitempty"`
	RecordIndicator string                 `json:"record_indicator,omitempty"`
	Seq             int64                  `json:"seq"`
	NodeType        string                 `json:"node_type,omitempty"`
	Name            string                 `json:"name,omitempty"`
	TagName         string                 `json:"tag_name,omitempty"`
	Description     string                 `json:"description,omitempty"`
	LayoutPath      string                 `json:"layout_path,omitempty"`
	MatchLevels     string                 `json:"match_levels,omitempty"`
	TagTypeCode     string                 `json:"tag_type_code,omitempty"`
	VariableOI      string                 `json:"variable_oi,omitempty"`
	VariableName    string                 `json:"variable_name,omitempty"`
	DataType        string                 `json:"data_type,omitempty"`
	FormatTypeCode  string                 `json:"format_type_code,omitempty"`
	FormatType      string                 `json:"format_type,omitempty"`
	ArrayIndex      string                 `json:"array_index,omitempty"`
	UsageCode       string                 `json:"usage_code,omitempty"`
	Usage           string                 `json:"usage,omitempty"`
	Begin           string                 `json:"begin,omitempty"`
	Length          string                 `json:"length,omitempty"`
	LogicalPath     string                 `json:"logical_path,omitempty"`
	NewCustomer     bool                   `json:"new_customer,omitempty"`
	NewRecipient    bool                   `json:"new_recipient,omitempty"`
	Ignore          bool                   `json:"ignore,omitempty"`
	SectionUseCode  string                 `json:"section_use_code,omitempty"`
	SectionUse      string                 `json:"section_use,omitempty"`
	SectionName     string                 `json:"section_name,omitempty"`
	IncludeAll      bool                   `json:"include_all,omitempty"`
	Standalone      bool                   `json:"standalone,omitempty"`
	RequiredAttrs   bool                   `json:"required_attributes,omitempty"`
	Attributes      []DataFileXMLAttribute `json:"attributes,omitempty"`

	// AttributeName is the XML attribute of the tag the variable reads. It is
	// absent when the variable reads the text of the element.
	AttributeName string `json:"attribute_name,omitempty"`
	// AttributeIndex is the zero-based position the mapping stores for that
	// attribute. It stands without a name when the tag lists no such attribute.
	AttributeIndex *int64 `json:"attribute_index,omitempty"`
}

type DataFileXMLAttribute struct {
	TagNum   int64  `json:"tag_num"`
	Seq      int64  `json:"seq"`
	Name     string `json:"name,omitempty"`
	Value    string `json:"value,omitempty"`
	Required bool   `json:"required"`
}

type DataFileWhereUsed struct {
	Applications []ObjectRef `json:"applications,omitempty"`
	Objects      []ObjectRef `json:"objects,omitempty"`
	// ObjectsTruncated says that the used-by read behind Objects reached the
	// published ceiling `object where-used` uses, so more objects use this data file
	// than the list shows.
	ObjectsTruncated bool `json:"objects_truncated,omitempty"`
}
