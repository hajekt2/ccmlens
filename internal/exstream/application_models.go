package exstream

type ApplicationVersion struct {
	OI             int64      `json:"oi"`
	Version        int64      `json:"version"`
	DisplayVersion string     `json:"display_version"`
	Name           string     `json:"name"`
	Status         int64      `json:"status"`
	StatusLabel    string     `json:"status_label"`
	FolderOI       string     `json:"folder_oi,omitempty"`
	FolderPath     string     `json:"folder_path,omitempty"`
	Folder         *ObjectRef `json:"folder,omitempty"`
	CheckoutStatus string     `json:"checkout_status,omitempty"`
	CheckoutUser   string     `json:"checkout_user,omitempty"`
	Created        string     `json:"created,omitempty"`
	LastEdited     string     `json:"last_edited,omitempty"`
}

type ApplicationDescription struct {
	Application       ApplicationProperties      `json:"application"`
	Mode              string                     `json:"mode"`
	Documents         []GraphObject              `json:"documents,omitempty"`
	VariableRefs      []ObjectRef                `json:"variable_refs,omitempty"`
	MetadataRefs      []ObjectRef                `json:"metadata_refs,omitempty"`
	MetadataVariables []ObjectRef                `json:"metadata_variables,omitempty"`
	ApplicationVars   []ApplicationVariable      `json:"application_variables,omitempty"`
	OutputQueues      []GraphObject              `json:"output_queues,omitempty"`
	DataFiles         []GraphObject              `json:"data_files,omitempty"`
	StyleSheets       []GraphObject              `json:"style_sheets,omitempty"`
	PaperTypes        []GraphObject              `json:"paper_types,omitempty"`
	Campaigns         []GraphObject              `json:"campaigns,omitempty"`
	InteractiveViews  []ApplicationViewRef       `json:"interactive_views,omitempty"`
	AuthorViews       []ApplicationViewRef       `json:"author_views,omitempty"`
	IncludedApps      []GraphObject              `json:"included_applications,omitempty"`
	IncludedByApps    []ApplicationRef           `json:"included_by_applications,omitempty"`
	SearchKeys        []ApplicationSearchKey     `json:"search_keys,omitempty"`
	BarcodePrefixes   []ApplicationBarcodePrefix `json:"barcode_prefixes,omitempty"`
	LifecycleFindings []string                   `json:"lifecycle_findings,omitempty"`
	Warnings          []string                   `json:"warnings,omitempty"`
}

type ApplicationSearchKey struct {
	Seq              int64      `json:"seq"`
	DXFElement       string     `json:"dxf_element,omitempty"`
	Name             string     `json:"name,omitempty"`
	KeyTypeCode      string     `json:"key_type_code,omitempty"`
	KeyType          string     `json:"key_type,omitempty"`
	PlacementCode    string     `json:"placement_code,omitempty"`
	Placement        string     `json:"placement,omitempty"`
	PDLCode          string     `json:"pdl_code,omitempty"`
	PDL              string     `json:"pdl,omitempty"`
	MethodCode       string     `json:"method_code,omitempty"`
	Method           string     `json:"method,omitempty"`
	TimingCode       string     `json:"timing_code,omitempty"`
	Timing           string     `json:"timing,omitempty"`
	WhichPagesCode   string     `json:"which_pages_code,omitempty"`
	WhichPages       string     `json:"which_pages,omitempty"`
	StaticValue      string     `json:"static_value,omitempty"`
	NotCreateEmpty   bool       `json:"not_create_empty"`
	IncludeBanners   bool       `json:"include_banners"`
	WhereIncludeCode string     `json:"where_include_code,omitempty"`
	WhereInclude     string     `json:"where_include,omitempty"`
	Variable         *ObjectRef `json:"variable,omitempty"`
	Page             *ObjectRef `json:"page,omitempty"`
	LibrarySearchKey *ObjectRef `json:"library_search_key,omitempty"`
	OutputQueue      *ObjectRef `json:"output_queue,omitempty"`
}

// ApplicationBarcodePrefix is one row of APPL_X_BCAPRE, the barcode prefix an
// application declares. The format registers REF_OI at CONTAINER_LABEL and
// OUTPUT_OI at OUTDEV, so the row names a container design and an output device.
type ApplicationBarcodePrefix struct {
	Seq            int64      `json:"seq"`
	RefOI          int64      `json:"ref_oi"`
	IsDefault      bool       `json:"is_default"`
	ContainerLabel *ObjectRef `json:"container_label,omitempty"`
	OutputDevice   *ObjectRef `json:"output_device,omitempty"`
}

type ApplicationProperties struct {
	ApplicationVersion
	DXFElement           string            `json:"dxf_element,omitempty"`
	Description          string            `json:"description,omitempty"`
	VersionDescription   string            `json:"version_description,omitempty"`
	EditCreatedBy        string            `json:"edit_created_by,omitempty"`
	EditCount            string            `json:"edit_count,omitempty"`
	EditEditedBy         string            `json:"edit_edited_by,omitempty"`
	SubmittedBy          string            `json:"submitted_by,omitempty"`
	Submitted            string            `json:"submitted,omitempty"`
	ApprovedBy           string            `json:"approved_by,omitempty"`
	Approved             string            `json:"approved,omitempty"`
	LocaleOI             string            `json:"locale_oi,omitempty"`
	LocaleName           string            `json:"locale_name,omitempty"`
	DocumentSource       string            `json:"document_source,omitempty"`
	DocumentSourceLabel  string            `json:"document_source_label,omitempty"`
	LastPublished        string            `json:"last_published,omitempty"`
	LastPublishProfileOI string            `json:"last_publish_profile_oi,omitempty"`
	PublishedBy          string            `json:"published_by,omitempty"`
	PublishedByOI        string            `json:"published_by_oi,omitempty"`
	DefaultPublishFile   string            `json:"default_publish_file,omitempty"`
	MaxPages             string            `json:"max_pages,omitempty"`
	MaxAddedPages        string            `json:"max_added_pages,omitempty"`
	MaxWeightAmount      string            `json:"max_weight_amount,omitempty"`
	MaxWeightUnit        string            `json:"max_weight_unit,omitempty"`
	BreakType            string            `json:"break_type,omitempty"`
	BreakTypeLabel       string            `json:"break_type_label,omitempty"`
	WeightUnits          string            `json:"weight_units,omitempty"`
	WeightUnitsLabel     string            `json:"weight_units_label,omitempty"`
	WeightBreaks         []string          `json:"weight_breaks,omitempty"`
	CampaignSorts        []string          `json:"campaign_sorts,omitempty"`
	CampaignAscending    []string          `json:"campaign_ascending,omitempty"`
	PageCountMethod      string            `json:"page_count_method,omitempty"`
	PageCountMethodLabel string            `json:"page_count_method_label,omitempty"`
	AllowMustGo          string            `json:"allow_must_go,omitempty"`
	AllowMustGoLabel     string            `json:"allow_must_go_label,omitempty"`
	DocumentFootnotes    string            `json:"document_footnotes,omitempty"`
	DocumentFootnotesOn  string            `json:"document_footnotes_label,omitempty"`
	FootnoteFontName     string            `json:"footnote_font_name,omitempty"`
	TargetFlow           string            `json:"target_flow,omitempty"`
	TargetFlowLabel      string            `json:"target_flow_label,omitempty"`
	DuplicateFootnotes   string            `json:"duplicate_footnotes,omitempty"`
	DuplicateFootnotesOn string            `json:"duplicate_footnotes_label,omitempty"`
	UseFirstQueue        string            `json:"use_first_queue,omitempty"`
	UseFirstQueueLabel   string            `json:"use_first_queue_label,omitempty"`
	QuickfixStatus       string            `json:"quickfix_status,omitempty"`
	QuickfixStatusLabel  string            `json:"quickfix_status_label,omitempty"`
	QuickfixVersion      string            `json:"quickfix_version,omitempty"`
	ResourcePackOI       string            `json:"resource_pack_oi,omitempty"`
	CASTemplateID        string            `json:"cas_template_id,omitempty"`
	BodySize             string            `json:"body_size,omitempty"`
	IDSize               string            `json:"id_size,omitempty"`
	RefSize              string            `json:"ref_size,omitempty"`
	BodyBold             string            `json:"body_bold,omitempty"`
	IDBold               string            `json:"id_bold,omitempty"`
	RefBold              string            `json:"ref_bold,omitempty"`
	BodyItalic           string            `json:"body_italic,omitempty"`
	IDItalic             string            `json:"id_italic,omitempty"`
	RefItalic            string            `json:"ref_italic,omitempty"`
	TaggedTextOI         string            `json:"tagged_text_oi,omitempty"`
	LiveIVDocumentOI     string            `json:"live_iv_document_oi,omitempty"`
	DefaultFormFieldOI   string            `json:"default_form_field_oi,omitempty"`
	TCPreviewPointerOI   string            `json:"tc_preview_pointer_oi,omitempty"`
	TCPreviewPointerName string            `json:"tc_preview_pointer_name,omitempty"`
	TCPreviewPointer     *ObjectRef        `json:"tc_preview_pointer,omitempty"`
	BannerCounting       string            `json:"banner_counting,omitempty"`
	BannerCountingLabel  string            `json:"banner_counting_label,omitempty"`
	LDPackaging          string            `json:"ld_packaging,omitempty"`
	LDPackagingLabel     string            `json:"ld_packaging_label,omitempty"`
	EInsertVars          string            `json:"einsert_vars,omitempty"`
	EInsertVarsLabel     string            `json:"einsert_vars_label,omitempty"`
	BSignOnMenu          string            `json:"bsig_on_menu,omitempty"`
	BSignOnMenuLabel     string            `json:"bsig_on_menu_label,omitempty"`
	BSignHistory         string            `json:"bsig_history,omitempty"`
	BSignHistoryLabel    string            `json:"bsig_history_label,omitempty"`
	PackageAllChars      string            `json:"package_all_chars,omitempty"`
	PackageAllCharsLabel string            `json:"package_all_chars_label,omitempty"`
	EndTagsRevert        string            `json:"end_tags_revert,omitempty"`
	EndTagsRevertLabel   string            `json:"end_tags_revert_label,omitempty"`
	VariableOIs          map[string]string `json:"variable_ois,omitempty"`
}

type ApplicationVariable struct {
	Seq             int64      `json:"seq"`
	RefOI           int64      `json:"ref_oi"`
	DXFElement      string     `json:"dxf_element,omitempty"`
	DXFReference    string     `json:"dxf_reference,omitempty"`
	OI              int64      `json:"oi,omitempty"`
	Version         int64      `json:"version,omitempty"`
	DisplayVersion  string     `json:"display_version,omitempty"`
	Name            string     `json:"name,omitempty"`
	Status          int64      `json:"status,omitempty"`
	StatusLabel     string     `json:"status_label,omitempty"`
	FolderOI        string     `json:"folder_oi,omitempty"`
	FolderPath      string     `json:"folder_path,omitempty"`
	Folder          *ObjectRef `json:"folder,omitempty"`
	ComputeTimeCode string     `json:"compute_time_code,omitempty"`
	ComputeTime     string     `json:"compute_time,omitempty"`
	PostSortCode    string     `json:"post_sort_code,omitempty"`
	PostSort        string     `json:"post_sort,omitempty"`
	CalculationCode string     `json:"calculation_code,omitempty"`
	Calculation     string     `json:"calculation,omitempty"`
}

type ApplicationViewRef struct {
	Role           string `json:"role,omitempty"`
	DXFElement     string `json:"dxf_element,omitempty"`
	DXFReference   string `json:"dxf_reference,omitempty"`
	Seq            int64  `json:"seq"`
	RefOI          int64  `json:"ref_oi"`
	OI             int64  `json:"oi,omitempty"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	Name           string `json:"name,omitempty"`
	Status         int64  `json:"status,omitempty"`
	StatusLabel    string `json:"status_label,omitempty"`
	IsDefault      bool   `json:"is_default"`
	OutputOI       string `json:"output_oi,omitempty"`
	OutputName     string `json:"output_name,omitempty"`
	TypeCode       string `json:"type_code,omitempty"`
	TargetKind     string `json:"target_kind,omitempty"`
	TargetTable    string `json:"target_table,omitempty"`
}

type ObjectRef struct {
	Role           string `json:"role"`
	DXFElement     string `json:"dxf_element,omitempty"`
	DXFReference   string `json:"dxf_reference,omitempty"`
	OI             int64  `json:"oi"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	Name           string `json:"name,omitempty"`
	Status         int64  `json:"status,omitempty"`
	StatusLabel    string `json:"status_label,omitempty"`
	// ApprovedVersionMissing marks a reference an approved read could not
	// resolve because the object has no approved version, only a WIP, deleted,
	// or archived one. Name, Status, and StatusLabel then describe the newest
	// version that does exist, and Version is absent because there is no
	// approved version to name.
	//
	// It is a fact about the application, not about this reader: a reference
	// marked here points at an object with no approved version, so the approved
	// design of the application is inconsistent.
	ApprovedVersionMissing bool `json:"approved_version_missing,omitempty"`
}

type ApplicationGraph struct {
	Application       ApplicationProperties      `json:"application"`
	Mode              string                     `json:"mode"`
	Summary           ApplicationGraphSummary    `json:"summary"`
	Documents         []GraphObject              `json:"documents"`
	OutputQueues      []GraphObject              `json:"output_queues"`
	DataFiles         []GraphObject              `json:"data_files"`
	Variables         []GraphObject              `json:"variables"`
	VariableRefs      []ObjectRef                `json:"variable_refs,omitempty"`
	MetadataRefs      []ObjectRef                `json:"metadata_refs,omitempty"`
	MetadataVariables []ObjectRef                `json:"metadata_variables,omitempty"`
	StyleSheets       []GraphObject              `json:"style_sheets,omitempty"`
	PaperTypes        []GraphObject              `json:"paper_types,omitempty"`
	Campaigns         []GraphObject              `json:"campaigns,omitempty"`
	InteractiveViews  []ApplicationViewRef       `json:"interactive_views,omitempty"`
	AuthorViews       []ApplicationViewRef       `json:"author_views,omitempty"`
	IncludedApps      []GraphObject              `json:"included_applications,omitempty"`
	IncludedByApps    []ApplicationRef           `json:"included_by_applications,omitempty"`
	SearchKeys        []ApplicationSearchKey     `json:"search_keys,omitempty"`
	BarcodePrefixes   []ApplicationBarcodePrefix `json:"barcode_prefixes,omitempty"`
	UnresolvedRefs    []UnresolvedRef            `json:"unresolved_refs,omitempty"`
	LifecycleFindings []string                   `json:"lifecycle_findings,omitempty"`
}

type ApplicationGraphSummary struct {
	Documents          int `json:"documents"`
	OutputQueues       int `json:"output_queues"`
	DataFiles          int `json:"data_files"`
	Variables          int `json:"variables"`
	VariableRefs       int `json:"variable_refs"`
	Metadata           int `json:"metadata"`
	MetadataVariables  int `json:"metadata_variables"`
	StyleSheets        int `json:"style_sheets"`
	PaperTypes         int `json:"paper_types"`
	Campaigns          int `json:"campaigns"`
	InteractiveViews   int `json:"interactive_views"`
	AuthorViews        int `json:"author_views"`
	IncludedApps       int `json:"included_applications"`
	IncludedByApps     int `json:"included_by_applications"`
	SearchKeys         int `json:"search_keys"`
	BarcodePrefixes    int `json:"barcode_prefixes"`
	DirectDependencies int `json:"direct_dependencies"`
	UnresolvedRefs     int `json:"unresolved_refs,omitempty"`
	LifecycleFindings  int `json:"lifecycle_findings,omitempty"`
}

type ApplicationContentTree struct {
	Application                  ApplicationProperties      `json:"application"`
	Mode                         string                     `json:"mode"`
	MaxDepth                     int                        `json:"max_depth"`
	Summary                      ContentTreeSummary         `json:"summary"`
	Documents                    []ContentTreeDocument      `json:"documents"`
	OutputQueues                 []GraphObject              `json:"output_queues,omitempty"`
	DataFiles                    []GraphObject              `json:"data_files,omitempty"`
	StyleSheets                  []GraphObject              `json:"style_sheets,omitempty"`
	PaperTypes                   []GraphObject              `json:"paper_types,omitempty"`
	Campaigns                    []GraphObject              `json:"campaigns,omitempty"`
	IncludedApps                 []GraphObject              `json:"included_applications,omitempty"`
	IncludedByApps               []ApplicationRef           `json:"included_by_applications,omitempty"`
	SearchKeys                   []ApplicationSearchKey     `json:"search_keys,omitempty"`
	BarcodePrefixes              []ApplicationBarcodePrefix `json:"barcode_prefixes,omitempty"`
	Variables                    []ApplicationVariable      `json:"application_variables,omitempty"`
	ReferencedDocuments          []ObjectRef                `json:"referenced_documents,omitempty"`
	ReferencedPages              []ObjectRef                `json:"referenced_pages,omitempty"`
	ReferencedVariables          []ObjectRef                `json:"referenced_variables,omitempty"`
	ReferencedEditableProperties []ObjectRef                `json:"referenced_editable_properties,omitempty"`
	ReferencedRules              []ObjectRef                `json:"referenced_rules,omitempty"`
	ReferencedFunctions          []ObjectRef                `json:"referenced_functions,omitempty"`
	ReferencedLibraries          []ObjectRef                `json:"referenced_library_components,omitempty"`
	ReferencedMessages           []ObjectRef                `json:"referenced_messages,omitempty"`
	ReferencedMetadata           []ObjectRef                `json:"referenced_metadata,omitempty"`
	MetadataVariables            []ObjectRef                `json:"metadata_variables,omitempty"`
	ReferencedDataFiles          []ObjectRef                `json:"referenced_data_files,omitempty"`
	ReferencedOutputDevices      []ObjectRef                `json:"referenced_output_devices,omitempty"`
	ReferencedBinContents        []ObjectRef                `json:"referenced_bin_contents,omitempty"`
	ReferencedFields             []ObjectRef                `json:"referenced_fields,omitempty"`
	ReferencedHyperlinkAnchors   []ObjectRef                `json:"referenced_hyperlink_anchors,omitempty"`
	ReferencedInternalRoles      []ObjectRef                `json:"referenced_internal_roles,omitempty"`
	ReferencedDesignLayers       []ObjectRef                `json:"referenced_design_layers,omitempty"`
	ReferencedBannerPages        []ObjectRef                `json:"referenced_banner_pages,omitempty"`
	ReferencedInserters          []ObjectRef                `json:"referenced_inserters,omitempty"`
	ReferencedLanguages          []ObjectRef                `json:"referenced_languages,omitempty"`
	ReferencedPaperTypes         []ObjectRef                `json:"referenced_paper_types,omitempty"`
	ReferencedStyleSheets        []ObjectRef                `json:"referenced_style_sheets,omitempty"`
	ReferencedStyles             []ObjectRef                `json:"referenced_styles,omitempty"`
	ReferencedCascadingStyles    []ObjectRef                `json:"referenced_cascading_style_sheets,omitempty"`
	ReferencedPageTemplates      []ObjectRef                `json:"referenced_page_templates,omitempty"`
	ReferencedTemplates          []ObjectRef                `json:"referenced_message_templates,omitempty"`
	ReferencedMessageTypes       []ObjectRef                `json:"referenced_message_types,omitempty"`
	ReferencedNamedFlows         []ObjectRef                `json:"referenced_named_flows,omitempty"`
	ReferencedBarcodes           []ObjectRef                `json:"referenced_barcodes,omitempty"`
	ReferencedSearchKeys         []ObjectRef                `json:"referenced_search_keys,omitempty"`
	ReferencedNamedColors        []ObjectRef                `json:"referenced_named_colors,omitempty"`
	ReferencedColorFamilies      []ObjectRef                `json:"referenced_color_families,omitempty"`
	ReferencedFonts              []ObjectRef                `json:"referenced_fonts,omitempty"`
	ReferencedFontFaces          []ObjectRef                `json:"referenced_font_faces,omitempty"`
	ReferencedContainerLabels    []ObjectRef                `json:"referenced_container_labels,omitempty"`
	Views                        []ContentTreeView          `json:"views,omitempty"`
	// LifecycleFindings names the approval inconsistencies this read met: a
	// reference the approved design makes to an object with no approved
	// version. Exstream fails a package build on exactly that, so the list is
	// what an operator checks before asking for one.
	LifecycleFindings []string `json:"lifecycle_findings,omitempty"`

	pageMessageTypes      map[int64]ObjectRef              `json:"-"`
	paragraphMessageTypes map[int64]ObjectRef              `json:"-"`
	pageResourceRefs      map[string]map[int64][]ObjectRef `json:"-"`
	paragraphResourceRefs map[string]map[int64][]ObjectRef `json:"-"`
}

type ContentTreeSummary struct {
	Documents                int `json:"documents"`
	Pages                    int `json:"pages"`
	DocMessageUses           int `json:"doc_message_uses,omitempty"`
	ViewPages                int `json:"view_pages,omitempty"`
	MessagePages             int `json:"message_pages,omitempty"`
	OutputQueues             int `json:"output_queues,omitempty"`
	DataFiles                int `json:"data_files,omitempty"`
	StyleSheets              int `json:"style_sheets,omitempty"`
	PaperTypes               int `json:"paper_types,omitempty"`
	Campaigns                int `json:"campaigns,omitempty"`
	IncludedApps             int `json:"included_applications,omitempty"`
	IncludedByApps           int `json:"included_by_applications,omitempty"`
	SearchKeys               int `json:"search_keys,omitempty"`
	BarcodePrefixes          int `json:"barcode_prefixes,omitempty"`
	ApplicationVars          int `json:"application_variables,omitempty"`
	LayoutFrames             int `json:"page_frames"`
	PageComponents           int `json:"page_components"`
	Sections                 int `json:"sections"`
	Paragraphs               int `json:"paragraphs"`
	Components               int `json:"components"`
	NestedComponents         int `json:"nested_components"`
	Variables                int `json:"variables"`
	VariableUses             int `json:"variable_uses,omitempty"`
	ContentVariableUses      int `json:"content_variable_uses,omitempty"`
	Rules                    int `json:"rules"`
	TextRules                int `json:"text_rules,omitempty"`
	ComponentRules           int `json:"usage_rules,omitempty"`
	Functions                int `json:"functions"`
	LibraryComponents        int `json:"library_components"`
	LibraryComponentRefs     int `json:"library_component_refs,omitempty"`
	DirectLibraryRefs        int `json:"direct_library_component_refs,omitempty"`
	NestedLibraryRefs        int `json:"nested_library_component_refs,omitempty"`
	Messages                 int `json:"messages"`
	Fields                   int `json:"fields"`
	DesignLayers             int `json:"design_layers"`
	NamedFlows               int `json:"named_flows"`
	UniqueVariables          int `json:"unique_variables,omitempty"`
	UniqueEditableProperties int `json:"unique_editable_properties,omitempty"`
	UniqueDocuments          int `json:"unique_documents,omitempty"`
	UniquePages              int `json:"unique_pages,omitempty"`
	UniqueRules              int `json:"unique_rules,omitempty"`
	UniqueFunctions          int `json:"unique_functions,omitempty"`
	UniqueLibraries          int `json:"unique_library_components,omitempty"`
	UniqueMessages           int `json:"unique_messages,omitempty"`
	UniqueDataFiles          int `json:"unique_data_files,omitempty"`
	UniqueOutputDevices      int `json:"unique_output_devices,omitempty"`
	UniqueFields             int `json:"unique_fields,omitempty"`
	UniqueHyperlinkAnchors   int `json:"unique_hyperlink_anchors,omitempty"`
	UniqueInternalRoles      int `json:"unique_internal_roles,omitempty"`
	UniqueDesignLayers       int `json:"unique_design_layers,omitempty"`
	UniqueBannerPages        int `json:"unique_banner_pages,omitempty"`
	UniqueInserters          int `json:"unique_inserters,omitempty"`
	UniqueLanguages          int `json:"unique_languages,omitempty"`
	UniquePaperTypes         int `json:"unique_paper_types,omitempty"`
	UniqueStyleSheets        int `json:"unique_style_sheets,omitempty"`
	UniqueStyles             int `json:"unique_styles,omitempty"`
	UniqueCascadingStyles    int `json:"unique_cascading_style_sheets,omitempty"`
	UniquePageTemplates      int `json:"unique_page_templates,omitempty"`
	UniqueMessageTemplates   int `json:"unique_message_templates,omitempty"`
	UniqueMessageTypes       int `json:"unique_message_types,omitempty"`
	UniqueNamedFlows         int `json:"unique_named_flows,omitempty"`
	UniqueBarcodes           int `json:"unique_barcodes,omitempty"`
	UniqueSearchKeys         int `json:"unique_search_keys,omitempty"`
	UniqueNamedColors        int `json:"unique_named_colors,omitempty"`
	UniqueColorFamilies      int `json:"unique_color_families,omitempty"`
	UniqueFonts              int `json:"unique_fonts,omitempty"`
	UniqueFontFaces          int `json:"unique_font_faces,omitempty"`
	UniqueContainerLabels    int `json:"unique_container_labels,omitempty"`
	UniqueMetadata           int `json:"unique_metadata,omitempty"`
	MetadataVariables        int `json:"metadata_variables,omitempty"`
	// ApprovalGaps counts the references this approved read resolved to a
	// version that is not approved, because the object has none. It is zero in
	// a latest read, which asks no such question.
	ApprovalGaps   int            `json:"approval_gaps,omitempty"`
	ComponentTypes map[string]int `json:"component_types,omitempty"`
}

type ContentTreeDocument struct {
	Document DocumentVersion      `json:"document"`
	Pages    []DocumentPage       `json:"pages,omitempty"`
	Sections []ContentTreeSection `json:"sections,omitempty"`
}

// ContentTreeView is one design view an application declares. The view names a
// container design and the output device its preview is sent to; it carries no
// frames or components, because a container design owns neither.
type ContentTreeView struct {
	View ApplicationViewRef `json:"view"`
}

type ContentTreeSection struct {
	Section    DocumentSection        `json:"section"`
	Paragraphs []ContentTreeParagraph `json:"paragraphs,omitempty"`
	Sections   []ContentTreeSection   `json:"sections,omitempty"`
}

type ContentTreeParagraph struct {
	Paragraph  SectionParagraph   `json:"paragraph"`
	Components []ContentComponent `json:"components,omitempty"`
}
