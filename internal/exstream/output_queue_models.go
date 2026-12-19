package exstream

type OutputQueueDetails struct {
	Summary         OutputQueueSummary         `json:"summary"`
	Lifecycle       VariableLifecycle          `json:"lifecycle,omitempty"`
	Basic           OutputQueueBasic           `json:"basic,omitempty"`
	Inserters       []ObjectRef                `json:"inserters,omitempty"`
	Banners         []ObjectRef                `json:"banners,omitempty"`
	Breaks          OutputQueueBreaks          `json:"breaks,omitempty"`
	Reports         OutputQueueReports         `json:"reports,omitempty"`
	SortingBundling OutputQueueSortingBundling `json:"sorting_bundling,omitempty"`
	Delivery        OutputQueueDelivery        `json:"delivery,omitempty"`
	MultipleUp      OutputQueueMultipleUp      `json:"multiple_up,omitempty"`
	Messages        []ObjectRef                `json:"messages,omitempty"`
	References      OutputQueueReferences      `json:"references,omitempty"`
	WhereUsed       OutputQueueWhereUsed       `json:"where_used,omitempty"`
	Warnings        []string                   `json:"warnings,omitempty"`
}

type OutputQueueSummary struct {
	OI             int64      `json:"oi"`
	Version        int64      `json:"version"`
	DisplayVersion string     `json:"display_version,omitempty"`
	Name           string     `json:"name"`
	Description    string     `json:"description,omitempty"`
	FolderOI       string     `json:"folder_oi,omitempty"`
	FolderPath     string     `json:"folder_path,omitempty"`
	Folder         *ObjectRef `json:"folder,omitempty"`
}

type OutputQueueBasic struct {
	UseCode                string `json:"use_code,omitempty"`
	Use                    string `json:"use,omitempty"`
	OutputOI               string `json:"output_oi,omitempty"`
	RuleOI                 string `json:"rule_oi,omitempty"`
	RuleText               string `json:"rule_text,omitempty"`
	HasRuleText            bool   `json:"has_rule_text"`
	TestFile               string `json:"test_file,omitempty"`
	ProductionFile         string `json:"production_file,omitempty"`
	FilenameVariableOI     string `json:"filename_variable_oi,omitempty"`
	DoNotCreatePrintCode   string `json:"do_not_create_print_code,omitempty"`
	DoNotCreatePrint       string `json:"do_not_create_print,omitempty"`
	RecordPrefixVariableOI string `json:"record_prefix_variable_oi,omitempty"`
	JoggingCode            string `json:"jogging_code,omitempty"`
	Jogging                string `json:"jogging,omitempty"`
	DynamicSizeKB          string `json:"dynamic_size_kb,omitempty"`
}

type OutputQueueBreaks struct {
	Pages                  string `json:"pages,omitempty"`
	Documents              string `json:"documents,omitempty"`
	Customers              string `json:"customers,omitempty"`
	SplitAfterEventCode    string `json:"split_after_event_code,omitempty"`
	SplitAfterEvent        string `json:"split_after_event,omitempty"`
	CanSplitCustomersCode  string `json:"can_split_customers_code,omitempty"`
	CanSplitCustomers      string `json:"can_split_customers,omitempty"`
	VariableChangeOI       string `json:"variable_change_oi,omitempty"`
	BreakRuleOI            string `json:"break_rule_oi,omitempty"`
	BreakRuleText          string `json:"break_rule_text,omitempty"`
	HasBreakRuleText       bool   `json:"has_break_rule_text"`
	CustomerFileMethodCode string `json:"customer_file_method_code,omitempty"`
	CustomerFileMethod     string `json:"customer_file_method,omitempty"`
}

type OutputQueueReports struct {
	ReportFileOI                 string `json:"report_file_oi,omitempty"`
	Layout                       string `json:"layout,omitempty"`
	TestFile                     string `json:"test_file,omitempty"`
	ProductionFile               string `json:"production_file,omitempty"`
	FilenameVariableOI           string `json:"filename_variable_oi,omitempty"`
	BreakMethodCode              string `json:"break_method_code,omitempty"`
	BreakMethod                  string `json:"break_method,omitempty"`
	HeaderEveryPageCode          string `json:"header_every_page_code,omitempty"`
	HeaderEveryPage              string `json:"header_every_page,omitempty"`
	DynamicSizeKB                string `json:"dynamic_size_kb,omitempty"`
	TestDataSourceTypeCode       string `json:"test_data_source_type_code,omitempty"`
	TestDataSourceType           string `json:"test_data_source_type,omitempty"`
	ProductionDataSourceTypeCode string `json:"production_data_source_type_code,omitempty"`
	ProductionDataSourceType     string `json:"production_data_source_type,omitempty"`
}

type OutputQueueSortingBundling struct {
	PageSortingCode          string `json:"page_sorting_code,omitempty"`
	PageSorting              string `json:"page_sorting,omitempty"`
	SortOutputCode           string `json:"sort_output_code,omitempty"`
	SortOutput               string `json:"sort_output,omitempty"`
	SortFileOI               string `json:"sort_file_oi,omitempty"`
	SortDataFile             string `json:"sort_data_file,omitempty"`
	SortIndexFile            string `json:"sort_index_file,omitempty"`
	UseConvenienceBreaksCode string `json:"use_convenience_breaks_code,omitempty"`
	UseConvenienceBreaks     string `json:"use_convenience_breaks,omitempty"`
}

type OutputQueueDelivery struct {
	ToStatic             string `json:"to_static,omitempty"`
	ToVariableOI         string `json:"to_variable_oi,omitempty"`
	FromStatic           string `json:"from_static,omitempty"`
	FromVariableOI       string `json:"from_variable_oi,omitempty"`
	SubjectStatic        string `json:"subject_static,omitempty"`
	SubjectVariableOI    string `json:"subject_variable_oi,omitempty"`
	CCStatic             string `json:"cc_static,omitempty"`
	CCVariableOI         string `json:"cc_variable_oi,omitempty"`
	BCCStatic            string `json:"bcc_static,omitempty"`
	BCCVariableOI        string `json:"bcc_variable_oi,omitempty"`
	AttachmentStatic     string `json:"attachment_static,omitempty"`
	AttachmentVariableOI string `json:"attachment_variable_oi,omitempty"`
}

type OutputQueueMultipleUp struct {
	MethodCode                  string `json:"method_code,omitempty"`
	Method                      string `json:"method,omitempty"`
	PageCreep                   string `json:"page_creep,omitempty"`
	SequentiallyReorderCode     string `json:"sequentially_reorder_code,omitempty"`
	SequentiallyReorder         string `json:"sequentially_reorder,omitempty"`
	UseCustomerBreakAsGroupCode string `json:"use_customer_break_as_group_code,omitempty"`
	UseCustomerBreakAsGroup     string `json:"use_customer_break_as_group,omitempty"`
}

type OutputQueueReferences struct {
	Output                     *ObjectRef `json:"output,omitempty"`
	Rule                       *ObjectRef `json:"rule,omitempty"`
	BreakRule                  *ObjectRef `json:"break_rule,omitempty"`
	FilenameVariable           *ObjectRef `json:"filename_variable,omitempty"`
	RecordPrefixVariable       *ObjectRef `json:"record_prefix_variable,omitempty"`
	VariableChange             *ObjectRef `json:"variable_change,omitempty"`
	ReportFile                 *ObjectRef `json:"report_file,omitempty"`
	ReportFilenameVariable     *ObjectRef `json:"report_filename_variable,omitempty"`
	SortFile                   *ObjectRef `json:"sort_file,omitempty"`
	DeliveryToVariable         *ObjectRef `json:"delivery_to_variable,omitempty"`
	DeliveryFromVariable       *ObjectRef `json:"delivery_from_variable,omitempty"`
	DeliverySubjectVariable    *ObjectRef `json:"delivery_subject_variable,omitempty"`
	DeliveryCCVariable         *ObjectRef `json:"delivery_cc_variable,omitempty"`
	DeliveryBCCVariable        *ObjectRef `json:"delivery_bcc_variable,omitempty"`
	DeliveryAttachmentVariable *ObjectRef `json:"delivery_attachment_variable,omitempty"`
}

// OutputQueueWhereUsed names the applications that place this queue. Only the
// columns the schema registers at OUTPUT_QUEUE belong here:
// APPL_X_QUEUE.REF_OI and APPL_SEARCHKEY.OUTPUTQUEUE_OI. An application's TC
// preview pointer and barcode-prefix output are registered at OUTDEV, so their
// numbers name an output device, and the device's own describe lists those
// applications.
type OutputQueueWhereUsed struct {
	Applications          []ObjectRef `json:"applications,omitempty"`
	SearchKeyApplications []ObjectRef `json:"search_key_applications,omitempty"`
	// LibrarySearchKeys are the library search keys whose
	// E_LIBSEARCHKEY.OUTPUTQUEUE_OI names this queue, which is the same column
	// `search key describe` prints as its output queue. A search key has no
	// reverse walk, so object where-used reports it and stops there.
	LibrarySearchKeys []ObjectRef `json:"library_search_keys,omitempty"`
}
