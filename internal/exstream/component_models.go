package exstream

type ComponentRef struct {
	ParagraphSeq       int64               `json:"paragraph_seq"`
	ParagraphOI        int64               `json:"paragraph_oi"`
	Version            int64               `json:"version"`
	OwnerOI            int64               `json:"owner_oi,omitempty"`
	OwnerVersion       int64               `json:"owner_version,omitempty"`
	OwnerTN            string              `json:"owner_tn,omitempty"`
	OwnerKind          string              `json:"owner_kind,omitempty"`
	LanguageOI         string              `json:"language_oi,omitempty"`
	LanguageName       string              `json:"language_name,omitempty"`
	Seq                int64               `json:"seq"`
	ComponentType      string              `json:"component_type,omitempty"`
	ComponentTypeLabel string              `json:"component_type_label,omitempty"`
	DXFElement         string              `json:"dxf_element,omitempty"`
	DXFReference       string              `json:"dxf_reference,omitempty"`
	ComponentKind      string              `json:"component_kind,omitempty"`
	StartOnly          bool                `json:"start_only"`
	RuleOI             string              `json:"rule_oi,omitempty"`
	RuleName           string              `json:"rule_name,omitempty"`
	ManyVarOI          string              `json:"many_var_oi,omitempty"`
	ManyVarName        string              `json:"many_var_name,omitempty"`
	ManyVarTargetOI    int64               `json:"many_var_target_oi,omitempty"`
	ManyRuleOI         string              `json:"many_rule_oi,omitempty"`
	ManyRuleKind       string              `json:"many_rule_kind,omitempty"`
	ManyRuleName       string              `json:"many_rule_name,omitempty"`
	ManyRuleResolved   bool                `json:"many_rule_resolved,omitempty"`
	LibraryCompOI      string              `json:"library_component_oi,omitempty"`
	LibraryCompName    string              `json:"library_component_name,omitempty"`
	ManyMessageOI      string              `json:"many_message_oi,omitempty"`
	ManyMessageName    string              `json:"many_message_name,omitempty"`
	DesignLayerOI      string              `json:"design_layer_oi,omitempty"`
	DesignLayerName    string              `json:"design_layer_name,omitempty"`
	NamedFlowOI        string              `json:"named_flow_oi,omitempty"`
	NamedFlowName      string              `json:"named_flow_name,omitempty"`
	NamedFlowResolved  bool                `json:"named_flow_resolved,omitempty"`
	ManyFuncOI         string              `json:"many_func_oi,omitempty"`
	ManyFuncKind       string              `json:"many_func_kind,omitempty"`
	ManyFuncName       string              `json:"many_func_name,omitempty"`
	ManyFuncResolved   bool                `json:"many_func_resolved,omitempty"`
	ManyFieldOI        string              `json:"many_field_oi,omitempty"`
	ManyFieldKind      string              `json:"many_field_kind,omitempty"`
	ManyFieldName      string              `json:"many_field_name,omitempty"`
	ManyFieldResolved  bool                `json:"many_field_resolved,omitempty"`
	ManyHyperOI        string              `json:"many_hyper_oi,omitempty"`
	ManyIRoleOI        string              `json:"many_irole_oi,omitempty"`
	HasContent         bool                `json:"has_content"`
	ContentBytes       int64               `json:"content_bytes,omitempty"`
	Structure          *ComponentStructure `json:"structure,omitempty"`
}

type componentContentContext string

const (
	componentContentContextPage             componentContentContext = "page"
	componentContentContextParagraph        componentContentContext = "paragraph"
	componentContentContextLibraryComponent componentContentContext = "library_component"
)

type ContentComponent struct {
	ComponentRef
	Depth    int                `json:"depth"`
	Refs     []ComponentFinding `json:"refs,omitempty"`
	Children []ContentComponent `json:"children,omitempty"`
}

type ComponentStructure struct {
	Kind               string `json:"kind"`
	OwnerTN            string `json:"owner_tn,omitempty"`
	OwnerKind          string `json:"owner_kind,omitempty"`
	OwnerOI            int64  `json:"owner_oi,omitempty"`
	OwnerVersion       int64  `json:"owner_version,omitempty"`
	ParagraphOI        int64  `json:"paragraph_oi,omitempty"`
	Seq                int64  `json:"seq"`
	LanguageOI         string `json:"language_oi,omitempty"`
	LanguageName       string `json:"language_name,omitempty"`
	HasContent         bool   `json:"has_content"`
	ContentBytes       int64  `json:"content_bytes,omitempty"`
	ComponentType      string `json:"component_type,omitempty"`
	ComponentTypeLabel string `json:"component_type_label,omitempty"`
	DXFElement         string `json:"dxf_element,omitempty"`
	DXFReference       string `json:"dxf_reference,omitempty"`
}

type ComponentFinding struct {
	Kind               string `json:"kind"`
	DXFElement         string `json:"dxf_element,omitempty"`
	DXFReference       string `json:"dxf_reference,omitempty"`
	Role               string `json:"role,omitempty"`
	RefColumn          string `json:"ref_column,omitempty"`
	RelationOI         int64  `json:"relation_oi,omitempty"`
	RelationSeq        int64  `json:"relation_seq,omitempty"`
	RelationOwnerOI    int64  `json:"relation_owner_oi,omitempty"`
	RelationLength     int64  `json:"relation_length,omitempty"`
	RelationOffset     int64  `json:"relation_offset,omitempty"`
	OI                 int64  `json:"oi"`
	Version            int64  `json:"version,omitempty"`
	Name               string `json:"name,omitempty"`
	Status             int64  `json:"status,omitempty"`
	StatusLabel        string `json:"status_label,omitempty"`
	RuleText           string `json:"rule_text,omitempty"`
	HasRuleText        bool   `json:"has_rule_text,omitempty"`
	AdvancedCode       string `json:"advanced_code,omitempty"`
	Advanced           string `json:"advanced,omitempty"`
	DefaultIncludeCode string `json:"default_include_code,omitempty"`
	DefaultInclude     string `json:"default_include,omitempty"`
	InLibraryCode      string `json:"in_library_code,omitempty"`
	InLibrary          string `json:"in_library,omitempty"`
	MaxCopies          string `json:"max_copies,omitempty"`
	TraceLevelCode     string `json:"trace_level_code,omitempty"`
	TraceLevel         string `json:"trace_level,omitempty"`
	WatchLevelCode     string `json:"watch_level_code,omitempty"`
	WatchLevel         string `json:"watch_level,omitempty"`
}
