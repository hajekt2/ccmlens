package exstream

type VariableDetails struct {
	Summary      VariableSummary      `json:"summary"`
	Lifecycle    VariableLifecycle    `json:"lifecycle,omitempty"`
	Type         VariableType         `json:"type,omitempty"`
	Format       VariableFormat       `json:"format,omitempty"`
	Calculation  VariableCalculation  `json:"calculation,omitempty"`
	Validation   VariableValidation   `json:"validation,omitempty"`
	Lookup       VariableLookup       `json:"lookup,omitempty"`
	Defaults     []VariableDefault    `json:"defaults,omitempty"`
	Placeholder  VariablePlaceholder  `json:"placeholder,omitempty"`
	Interactive  VariableInteractive  `json:"interactive,omitempty"`
	Privacy      VariablePrivacy      `json:"privacy,omitempty"`
	Dependencies VariableDependencies `json:"dependencies,omitempty"`
	WhereUsed    VariableWhereUsed    `json:"where_used,omitempty"`
	Warnings     []string             `json:"warnings,omitempty"`
}

type VariableSummary struct {
	OI              int64      `json:"oi"`
	Version         int64      `json:"version"`
	DisplayVersion  string     `json:"display_version,omitempty"`
	DXFElement      string     `json:"dxf_element,omitempty"`
	Name            string     `json:"name"`
	Description     string     `json:"description,omitempty"`
	DesignCaption   string     `json:"design_caption,omitempty"`
	FolderOI        string     `json:"folder_oi,omitempty"`
	FolderPath      string     `json:"folder_path,omitempty"`
	Folder          *ObjectRef `json:"folder,omitempty"`
	ApplicationOI   string     `json:"application_oi,omitempty"`
	ShowToUsersCode string     `json:"show_to_users_code,omitempty"`
	ShowToUsers     string     `json:"show_to_users,omitempty"`
}

type VariableLifecycle struct {
	Status             int64  `json:"status,omitempty"`
	StatusLabel        string `json:"status_label,omitempty"`
	VersionDescription string `json:"version_description,omitempty"`
	Created            string `json:"created,omitempty"`
	CreatedBy          string `json:"created_by,omitempty"`
	EditCount          string `json:"edit_count,omitempty"`
	EditedBy           string `json:"edited_by,omitempty"`
	LastEdited         string `json:"last_edited,omitempty"`
	SubmittedBy        string `json:"submitted_by,omitempty"`
	Submitted          string `json:"submitted,omitempty"`
	ApprovedBy         string `json:"approved_by,omitempty"`
	Approved           string `json:"approved,omitempty"`
	CheckoutStatus     string `json:"checkout_status,omitempty"`
	CheckoutUser       string `json:"checkout_user,omitempty"`
	CheckoutDate       string `json:"checkout_date,omitempty"`
	QuickfixStatus     string `json:"quickfix_status,omitempty"`
	QuickfixVersion    string `json:"quickfix_version,omitempty"`
}

type VariableType struct {
	ElementDataTypeCode      string `json:"element_data_type_code,omitempty"`
	ElementDataType          string `json:"element_data_type,omitempty"`
	IsArray                  bool   `json:"is_array"`
	MultivaluedCode          string `json:"multivalued_code,omitempty"`
	ArrayTypeCode            string `json:"array_type_code,omitempty"`
	ArrayType                string `json:"array_type,omitempty"`
	ArrayMax                 string `json:"array_max,omitempty"`
	ArrayResetCode           string `json:"array_reset_code,omitempty"`
	ArrayReset               string `json:"array_reset,omitempty"`
	ResetName                string `json:"reset_name,omitempty"`
	MinSelect                string `json:"min_select,omitempty"`
	MaxSelect                string `json:"max_select,omitempty"`
	LanguageDependentCode    string `json:"language_dependent_code,omitempty"`
	LanguageDependent        string `json:"language_dependent,omitempty"`
	CanSetSystemVariableCode string `json:"can_set_system_variable_code,omitempty"`
	CanSetSystemVariable     string `json:"can_set_system_variable,omitempty"`
	LanguageLayerOptions     string `json:"language_layer_options,omitempty"`
	IsCASResourceCode        string `json:"is_cas_resource_code,omitempty"`
	IsCASResource            string `json:"is_cas_resource,omitempty"`
}

type VariableFormat struct {
	FormatTypeCode            string `json:"format_type_code,omitempty"`
	FormatType                string `json:"format_type,omitempty"`
	FormatString              string `json:"format_string,omitempty"`
	DisplayString             string `json:"display_string,omitempty"`
	Digits                    string `json:"digits,omitempty"`
	ThousandsSymbol           string `json:"thousands_symbol,omitempty"`
	DecimalSymbol             string `json:"decimal_symbol,omitempty"`
	ZeroFormatCode            string `json:"zero_format_code,omitempty"`
	ZeroFormat                string `json:"zero_format,omitempty"`
	ZeroString                string `json:"zero_string,omitempty"`
	NegativeFormatCode        string `json:"negative_format_code,omitempty"`
	NegativeFormat            string `json:"negative_format,omitempty"`
	CurrencySymbol            string `json:"currency_symbol,omitempty"`
	CurrencyPositionCode      string `json:"currency_position_code,omitempty"`
	UseLocaleSymbolCode       string `json:"use_locale_symbol_code,omitempty"`
	UseLocaleSymbol           string `json:"use_locale_symbol,omitempty"`
	CurrencyAfterNumberCode   string `json:"currency_after_number_code,omitempty"`
	CurrencyAfterNumber       string `json:"currency_after_number,omitempty"`
	CurrencyAfterNegativeCode string `json:"currency_after_negative_code,omitempty"`
	CurrencyAfterNegative     string `json:"currency_after_negative,omitempty"`
	CurrencyInParenthesesCode string `json:"currency_in_parentheses_code,omitempty"`
	CurrencyInParentheses     string `json:"currency_in_parentheses,omitempty"`
	ConvertYenCode            string `json:"convert_yen_code,omitempty"`
	ConvertYen                string `json:"convert_yen,omitempty"`
	UseLegacyBehaviorCode     string `json:"use_legacy_behavior_code,omitempty"`
	UseLegacyBehavior         string `json:"use_legacy_behavior,omitempty"`
}

type VariableCalculation struct {
	MethodCode         string   `json:"method_code,omitempty"`
	Method             string   `json:"method,omitempty"`
	HasFormula         bool     `json:"has_formula"`
	FormulaText        string   `json:"formula_text,omitempty"`
	HasCompiledFormula bool     `json:"has_compiled_formula"`
	ComputeTimeCode    string   `json:"compute_time_code,omitempty"`
	ComputeTime        string   `json:"compute_time,omitempty"`
	PostSortCode       string   `json:"post_sort_code,omitempty"`
	PostSort           string   `json:"post_sort,omitempty"`
	ComputeName        string   `json:"compute_name,omitempty"`
	NoBreakCode        string   `json:"no_break_code,omitempty"`
	NoBreak            string   `json:"no_break,omitempty"`
	ComposeLateCode    string   `json:"late_compose_code,omitempty"`
	ComposeLate        string   `json:"late_compose,omitempty"`
	TraceLevelCode     string   `json:"trace_level_code,omitempty"`
	TraceLevel         string   `json:"trace_level,omitempty"`
	WatchLevelCode     string   `json:"watch_level_code,omitempty"`
	WatchLevel         string   `json:"watch_level,omitempty"`
	FunctionCalls      []string `json:"function_calls,omitempty"`
}

type VariableValidation struct {
	TypeCode     string `json:"type_code,omitempty"`
	Type         string `json:"type,omitempty"`
	ActionCode   string `json:"action_code,omitempty"`
	Action       string `json:"action,omitempty"`
	Validate1    string `json:"validate_1,omitempty"`
	Validate2    string `json:"validate_2,omitempty"`
	FunctionOI   string `json:"function_oi,omitempty"`
	FunctionName string `json:"function_name,omitempty"`
}

type VariableLookup struct {
	AutoLookupCode   string              `json:"auto_lookup_code,omitempty"`
	AutoLookup       string              `json:"auto_lookup,omitempty"`
	TypeCode         string              `json:"type_code,omitempty"`
	Type             string              `json:"type,omitempty"`
	ActionCode       string              `json:"action_code,omitempty"`
	Action           string              `json:"action,omitempty"`
	KeyVariableOI    string              `json:"key_variable_oi,omitempty"`
	OutputVariableOI string              `json:"output_variable_oi,omitempty"`
	Rows             []VariableLookupRow `json:"rows,omitempty"`
}

type VariableLookupRow struct {
	Seq        int64  `json:"seq"`
	LanguageOI string `json:"language_oi,omitempty"`
	Abbrev     string `json:"abbrev,omitempty"`
	Value      string `json:"value,omitempty"`
}

type VariableDefault struct {
	Seq          int64  `json:"seq"`
	RefOI        string `json:"ref_oi,omitempty"`
	LanguageOI   string `json:"language_oi,omitempty"`
	LanguageName string `json:"language_name,omitempty"`
	Value        string `json:"value,omitempty"`
	NewValue     string `json:"new_value,omitempty"`
}

type VariablePlaceholder struct {
	IsPlaceholderCandidate     bool   `json:"is_placeholder_candidate"`
	ImportTypeCode             string `json:"import_type_code,omitempty"`
	ImportType                 string `json:"import_type,omitempty"`
	ImportUniqueCode           string `json:"import_unique_code,omitempty"`
	ImportUnique               string `json:"import_unique,omitempty"`
	ImportHasVarsCode          string `json:"import_has_vars_code,omitempty"`
	ImportHasVars              string `json:"import_has_vars,omitempty"`
	ImportKeepCode             string `json:"import_keep_code,omitempty"`
	ImportKeep                 string `json:"import_keep,omitempty"`
	ImportEncodingOI           string `json:"import_encoding_oi,omitempty"`
	PlaceholderFileOI          string `json:"placeholder_file_oi,omitempty"`
	PlaceholderProdOI          string `json:"placeholder_prod_oi,omitempty"`
	PlaceholderLayoutFileOI    string `json:"placeholder_layout_file_oi,omitempty"`
	PlaceholderIOTimeCode      string `json:"placeholder_io_time_code,omitempty"`
	PDFPagesCode               string `json:"pdf_pages_code,omitempty"`
	PDFPageNumberVariableOI    string `json:"pdf_page_number_variable_oi,omitempty"`
	WebViewPlaceholderTypeCode string `json:"web_view_placeholder_type_code,omitempty"`
	WebViewScopeCode           string `json:"web_view_scope_code,omitempty"`
	DontConvertHTMLCode        string `json:"dont_convert_html_code,omitempty"`
	DontConvertHTML            string `json:"dont_convert_html,omitempty"`
}

type VariablePrivacy struct {
	MaskCode     string `json:"mask_code,omitempty"`
	MaskCharCode string `json:"mask_char_code,omitempty"`
	MaskChar     string `json:"mask_char,omitempty"`
	MaskAllCode  string `json:"mask_all_code,omitempty"`
	MaskAll      string `json:"mask_all,omitempty"`
}

type VariableInteractive struct {
	InterviewCode        string `json:"interview_code,omitempty"`
	Interview            string `json:"interview,omitempty"`
	LiveSelectionCode    string `json:"live_selection_code,omitempty"`
	LiveSelection        string `json:"live_selection,omitempty"`
	MinSelectionsAllowed string `json:"min_selections_allowed,omitempty"`
	MaxSelectionsAllowed string `json:"max_selections_allowed,omitempty"`
	LiveCaption          string `json:"live_caption,omitempty"`
	DefaultEntryMask     string `json:"default_entry_mask,omitempty"`
	ExcludeDataSheetCode string `json:"exclude_data_sheet_code,omitempty"`
	ExcludeDataSheet     string `json:"exclude_data_sheet,omitempty"`
}

type VariableDependencies struct {
	Variables       []ObjectRef `json:"variables,omitempty"`
	Functions       []ObjectRef `json:"functions,omitempty"`
	LookupVariables []ObjectRef `json:"lookup_variables,omitempty"`
}

type VariableWhereUsed struct {
	Applications []ObjectRef            `json:"applications,omitempty"`
	Components   []VariableComponentUse `json:"components,omitempty"`
	// ComponentsTruncated says that the COMPONENT_X_VAR run read behind
	// Components reached its row bound, so this variable is used in more
	// components than the list shows. The row bound is not a repository fact: it
	// bounds one describe answer.
	ComponentsTruncated bool                        `json:"components_truncated,omitempty"`
	DataFiles           []ObjectRef                 `json:"data_files,omitempty"`
	DataFileLayouts     []VariableDataFileLayoutUse `json:"data_file_layouts,omitempty"`
	// DataFileLayoutsTruncated says that one of the DATAAREA and XMLAREA mapping
	// reads behind DataFileLayouts reached its row bound, so this variable is
	// mapped by more layout rows than the list shows. The bound is a describe
	// presentation bound, not a repository fact.
	DataFileLayoutsTruncated bool                  `json:"data_file_layouts_truncated,omitempty"`
	Metadata                 []VariableMetadataUse `json:"metadata,omitempty"`
	// MetadataTruncated says that one of the metadata reads behind Metadata - the
	// definitions that default to this variable, or the applied values that name
	// it - reached its row bound, so more objects use this variable through
	// metadata than the list shows.
	MetadataTruncated bool        `json:"metadata_truncated,omitempty"`
	Objects           []ObjectRef `json:"objects,omitempty"`
	// ObjectsTruncated says that the used-by read behind Objects reached the
	// published ceiling `object where-used` uses, so this variable is used by more
	// objects than the list shows. The ceiling sizes the list; the read behind it
	// names every object whose published version stores the reference.
	ObjectsTruncated bool `json:"objects_truncated,omitempty"`
}

// VariableComponentUse is one component that holds a run of the variable.
// ComponentOI is the COMPONENT_X_VAR list the run is recorded in - COMPONENT has no
// object identity of its own, and MANYVAR_OI is how a component names that list -
// and Seq is the position of the holding component in its owner's composition. The
// owner fields name the owner that holds the list, at the stored version of that
// owner that holds it.
type VariableComponentUse struct {
	ComponentOI  int64  `json:"component_oi,omitempty"`
	Seq          int64  `json:"seq,omitempty"`
	OwnerOI      int64  `json:"owner_oi,omitempty"`
	OwnerVersion int64  `json:"owner_version,omitempty"`
	OwnerName    string `json:"owner_name,omitempty"`
	Length       string `json:"length,omitempty"`
	Offset       string `json:"offset,omitempty"`
	// OwnerTableNumber is COMPONENT.OWNER_TN and OwnerKind the object kind that number
	// selects: 21 is a MESSAGE row (a paragraph or a page), 87 a library component
	// and 175 a page template. The published list above already names the owner by
	// number, version and name, so neither is published and the schema is unchanged;
	// the where-used walk needs the number because MESSAGE, LIBRARYCOMPONENT and
	// PAGETEMPLATE issue object numbers independently, and the text table prints the
	// kind word like every other component-use row.
	OwnerTN   string `json:"-"`
	OwnerKind string `json:"-"`
}

type VariableDataFileLayoutUse struct {
	Table           string `json:"table,omitempty"`
	DataFileOI      int64  `json:"data_file_oi,omitempty"`
	DataFileVersion int64  `json:"data_file_version,omitempty"`
	DisplayVersion  string `json:"display_version,omitempty"`
	DataFileName    string `json:"data_file_name,omitempty"`
	Status          int64  `json:"status,omitempty"`
	StatusLabel     string `json:"status_label,omitempty"`
	RecordNum       int64  `json:"record_num,omitempty"`
	Seq             int64  `json:"seq,omitempty"`
	UsageCode       string `json:"usage_code,omitempty"`
	Usage           string `json:"usage,omitempty"`
	FormatTypeCode  string `json:"format_type_code,omitempty"`
	FormatType      string `json:"format_type,omitempty"`
	Offset          string `json:"offset,omitempty"`
	Length          string `json:"length,omitempty"`
	LogicalPath     string `json:"logical_path,omitempty"`
	// ownerPresent reports that the data-file header exists at the stored owner
	// version. A mapping whose header is missing still belongs to the variable,
	// so the describe list publishes it; the walk that names data files as users
	// does not, because there is no owner there to name.
	ownerPresent bool
}

type VariableMetadataUse struct {
	Role                 string `json:"role,omitempty"`
	MetadataDXFElement   string `json:"metadata_dxf_element,omitempty"`
	MetadataDXFReference string `json:"metadata_dxf_reference,omitempty"`
	MetadataOI           int64  `json:"metadata_oi,omitempty"`
	MetadataName         string `json:"metadata_name,omitempty"`
	MetadataDescription  string `json:"metadata_description,omitempty"`
	DefaultValueText     string `json:"default_value_text,omitempty"`
	ValueText            string `json:"value_text,omitempty"`
	OwnerTN              string `json:"owner_tn,omitempty"`
	OwnerKind            string `json:"owner_kind,omitempty"`
	OwnerDXFElement      string `json:"owner_dxf_element,omitempty"`
	OwnerDXFReference    string `json:"owner_dxf_reference,omitempty"`
	OwnerOI              int64  `json:"owner_oi,omitempty"`
	OwnerVersion         int64  `json:"owner_version,omitempty"`
	OwnerDisplayVersion  string `json:"owner_display_version,omitempty"`
	OwnerName            string `json:"owner_name,omitempty"`
	Seq                  int64  `json:"seq,omitempty"`
}
