package exstream

type DocumentDescription struct {
	Document          DocumentVersion   `json:"document"`
	Mode              string            `json:"mode"`
	UsedBy            []ApplicationRef  `json:"used_by,omitempty"`
	Pages             []DocumentPage    `json:"pages,omitempty"`
	Sections          []DocumentSection `json:"sections,omitempty"`
	UnresolvedRefs    []UnresolvedRef   `json:"unresolved_refs,omitempty"`
	LifecycleFindings []string          `json:"lifecycle_findings,omitempty"`
	// References is the objects this document uses, with the role and the
	// document path that reach each one. It is read only when the caller asks
	// for it, so a plain describe keeps its shape and its work.
	References []DocumentReference `json:"references,omitempty"`
}

type ObjectDescription struct {
	Kind              string              `json:"kind"`
	Table             string              `json:"table"`
	Mode              string              `json:"mode"`
	Object            ObjectRef           `json:"object"`
	Details           *LibraryObject      `json:"details,omitempty"`
	Folder            *FolderDetails      `json:"folder,omitempty"`
	Page              *PageDetails        `json:"page,omitempty"`
	Variable          *VariableDetails    `json:"variable,omitempty"`
	DataFile          *DataFileDetails    `json:"data_file,omitempty"`
	OutputQueue       *OutputQueueDetails `json:"output_queue,omitempty"`
	Columns           map[string]string   `json:"columns,omitempty"`
	UsedByDocuments   []DocumentObjectUse `json:"used_by_documents,omitempty"`
	UsedBySections    []SectionObjectUse  `json:"used_by_sections,omitempty"`
	Sections          []DocumentSection   `json:"sections,omitempty"`
	Paragraphs        []SectionParagraph  `json:"paragraphs,omitempty"`
	ComponentRefs     []ComponentRef      `json:"component_refs,omitempty"`
	ComponentFindings []ComponentFinding  `json:"component_findings,omitempty"`
}

type FolderDetails struct {
	Summary  FolderSummary `json:"summary"`
	Children []FolderChild `json:"children,omitempty"`
	// ObjectCounts and ContainedRows count every stored row, including older versions.
	ObjectCounts          []FolderObjectCount `json:"object_counts,omitempty"`
	Lifecycle             VariableLifecycle   `json:"lifecycle,omitempty"`
	Access                FolderAccess        `json:"access,omitempty"`
	Project               FolderProject       `json:"project,omitempty"`
	ContainedRows         int                 `json:"contained_rows"`
	ContainedObjectsCount int                 `json:"contained_objects_count,omitempty"`

	// ContainedObjects names each object whose selected version is held by the
	// folder, in candidate-table order and then object-number order. Versionless
	// kinds have no version field. The list is bounded at the ceiling every describe
	// list that has to stop uses; ContainedObjectsCount counts all selected objects,
	// while ObjectCounts and ContainedRows retain counts of every stored row. A bounded
	// list interleaves kinds, so its entries are not a prefix of the full list.
	// ContainedObjectsTruncated says selected objects were omitted.

	ContainedObjects          []FolderObject `json:"contained_objects,omitempty"`
	ContainedObjectsTruncated bool           `json:"contained_objects_truncated,omitempty"`
}

type FolderSummary struct {
	OI          int64  `json:"oi"`
	DXFElement  string `json:"dxf_element,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ParentOI    string `json:"parent_oi,omitempty"`
	Path        string `json:"path,omitempty"`
}

type FolderChild struct {
	OI   int64  `json:"oi"`
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

type FolderObjectCount struct {
	Kind  string `json:"kind"`
	Table string `json:"table"`
	Count int64  `json:"count"`
}

// FolderObject is one object held by the folder at the selected version. Version
// is absent for a kind whose table stores no version - a message type and a named
// flow. Name is absent when the row stores no name, such as an unnamed inline
// rule; the object still counts.
type FolderObject struct {
	Kind           string `json:"kind"`
	Table          string `json:"table"`
	OI             int64  `json:"oi"`
	Name           string `json:"name,omitempty"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	HasVersion     bool   `json:"-"`
}

type FolderAccess struct {
	InheritAccessCode   string `json:"inherit_access_code,omitempty"`
	WorldAccessCode     string `json:"world_access_code,omitempty"`
	RestrictObjectsCode string `json:"restrict_objects_code,omitempty"`
	ObjectsAllowed      string `json:"objects_allowed,omitempty"`
	InheritRestrictCode string `json:"inherit_restrict_code,omitempty"`
}

type FolderProject struct {
	IsProjectCode  string `json:"is_project_code,omitempty"`
	ScheduledStart string `json:"scheduled_start,omitempty"`
	ScheduledEnd   string `json:"scheduled_end,omitempty"`
	ActualStart    string `json:"actual_start,omitempty"`
	ActualEnd      string `json:"actual_end,omitempty"`
	ProjectManager string `json:"project_manager,omitempty"`
}

type SupportObjectOptions struct {
	Kind              string
	Table             string
	TypeColumns       []string
	PropertyColumns   []string
	ContentColumn     string
	ComponentOwnerTN  string
	RefColumns        map[string]SupportObjectRef
	UsedBy            []SupportObjectUse
	ComponentUsedBy   []string
	LayoutFrameUsedBy []LayoutFrameUseOption
}

type SupportObjectRef struct {
	Kind  string
	Table string
	Role  string
}

type SupportObjectUse struct {
	Kind           string
	Table          string
	Column         string
	Role           string
	RelationTable  string
	RelationColumn string
	// TypeColumn and TypeValues are the stored class column of a polymorphic
	// relation and the class numbers that name the walked object there. A row
	// whose class number is absent names another object that shares the number,
	// so it is not a use of the object the answer is about.
	TypeColumn string
	TypeValues []int64
	// ExcludeSelf drops the owner number equal to the described object, for a
	// relation that can name its own owner, such as a variable formula that
	// references itself. The where-used walk excludes the queried object from its
	// users before it counts them, so describe applies the same exclusion here.
	ExcludeSelf bool
}

type LayoutFrameUseOption struct {
	Column string
	Role   string
}

type DocumentObjectUse struct {
	DXFElement      string `json:"dxf_element,omitempty"`
	DXFReference    string `json:"dxf_reference,omitempty"`
	DocumentOI      int64  `json:"document_oi,omitempty"`
	DocumentVersion int64  `json:"document_version,omitempty"`
	DisplayVersion  string `json:"display_version,omitempty"`
	DocumentName    string `json:"document_name,omitempty"`
	Status          int64  `json:"status,omitempty"`
	StatusLabel     string `json:"status_label,omitempty"`
	Seq             int64  `json:"seq,omitempty"`
}

type SectionObjectUse struct {
	DXFElement     string `json:"dxf_element,omitempty"`
	DXFReference   string `json:"dxf_reference,omitempty"`
	SectionOI      int64  `json:"section_oi,omitempty"`
	SectionVersion int64  `json:"section_version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	SectionName    string `json:"section_name,omitempty"`
	Status         int64  `json:"status,omitempty"`
	StatusLabel    string `json:"status_label,omitempty"`
	Seq            int64  `json:"seq,omitempty"`
}

type LibraryObject struct {
	Summary        ObjectRef               `json:"summary"`
	Description    string                  `json:"description,omitempty"`
	FolderOI       string                  `json:"folder_oi,omitempty"`
	FolderPath     string                  `json:"folder_path,omitempty"`
	Folder         *ObjectRef              `json:"folder,omitempty"`
	Lifecycle      VariableLifecycle       `json:"lifecycle,omitempty"`
	TypeCode       string                  `json:"type_code,omitempty"`
	DXFElement     string                  `json:"dxf_element,omitempty"`
	ContentBytes   int64                   `json:"content_bytes,omitempty"`
	HasContent     bool                    `json:"has_content"`
	DecodedPayload *PayloadDecodeResult    `json:"decoded_payload,omitempty"`
	DecodedContent *ParagraphContentDecode `json:"decoded_content,omitempty"`
	// EncodingCoverage is what the object's character encoding can emit. It is
	// on an encoding itself and on the output devices that resolve to one.
	EncodingCoverage *EncodingCoverage  `json:"encoding_coverage,omitempty"`
	ContentText      string             `json:"content_text,omitempty"`
	RuleText         string             `json:"rule_text,omitempty"`
	DXFRuleContent   string             `json:"dxf_rule_content,omitempty"`
	CodeText         string             `json:"code_text,omitempty"`
	ConditionText    string             `json:"condition_text,omitempty"`
	Properties       []ObjectProperty   `json:"properties,omitempty"`
	References       []ObjectRef        `json:"references,omitempty"`
	Arguments        []FunctionArgument `json:"arguments,omitempty"`
	BarcodeParts     []BarcodeBuildPart `json:"barcode_parts,omitempty"`
	StyleUses        []StyleUse         `json:"style_uses,omitempty"`
	FontFaceSizes    []FontFaceSize     `json:"font_face_sizes,omitempty"`
	Components       []ContentComponent `json:"components,omitempty"`
	UsedBy           []ComponentUse     `json:"used_by_components,omitempty"`
	// UsedByTruncated says that one of the component-use reads behind UsedBy
	// reached its row bound, so this object has users the list does not show.
	// object where-used has no such bound on its reads and answers completely.
	UsedByTruncated bool        `json:"used_by_components_truncated,omitempty"`
	UsedByVars      []ObjectRef `json:"used_by_variables,omitempty"`
	UsedByObjects   []ObjectRef `json:"used_by_objects,omitempty"`
	// UsedByObjectsTruncated says that the used-by read behind UsedByObjects reached
	// the published ceiling `object where-used` uses, so more objects use this object
	// than the list shows. The read itself answers completely: it names every object
	// whose published version stores the reference, and the ceiling sizes the list.
	UsedByObjectsTruncated  bool               `json:"used_by_objects_truncated,omitempty"`
	UsedByFrames            []LayoutFrameUse   `json:"used_by_page_frames,omitempty"`
	UsedByFramesTruncated   bool               `json:"used_by_page_frames_truncated,omitempty"`
	MetadataValues          []MetadataValueUse `json:"metadata_values,omitempty"`
	MetadataValuesTruncated bool               `json:"metadata_values_truncated,omitempty"`
	// Owned is the stored child arrays an exact-identity model-read
	// description reports. It is a read projection, not a stored image.
	Owned []OwnedRowSet `json:"owned_rows,omitempty"`
	// UnsupportedOwned names owned child arrays this build does not load, with the
	// reason. It travels beside Owned because an omitted array cannot be told from an
	// empty one.
	UnsupportedOwned []UnsupportedOwnedRowSet `json:"unsupported_owned,omitempty"`
}

type StyleUse struct {
	Seq               int64      `json:"seq"`
	Style             *ObjectRef `json:"style,omitempty"`
	Font              *ObjectRef `json:"font,omitempty"`
	BulletFont        *ObjectRef `json:"bullet_font,omitempty"`
	Color             string     `json:"color,omitempty"`
	ColorType         string     `json:"color_type,omitempty"`
	InternalStyle     string     `json:"internal_style,omitempty"`
	InternalTracking  string     `json:"internal_tracking,omitempty"`
	BulletColor       string     `json:"bullet_color,omitempty"`
	BulletColorType   string     `json:"bullet_color_type,omitempty"`
	UnderlineWeight   string     `json:"underline_weight,omitempty"`
	UnderlinePosition string     `json:"underline_position,omitempty"`
	Superscript       bool       `json:"superscript"`
	Subscript         bool       `json:"subscript"`
	StyleBlobBytes    int64      `json:"style_blob_bytes,omitempty"`
}

type FontFaceSize struct {
	Seq          int64  `json:"seq"`
	RestrictType string `json:"restrict_type,omitempty"`
	SizeStart    string `json:"size_start,omitempty"`
	SizeEnd      string `json:"size_end,omitempty"`
	IncrementBy  string `json:"increment_by,omitempty"`
}

type BarcodeBuildPart struct {
	Seq          int64      `json:"seq"`
	DXFElement   string     `json:"dxf_element,omitempty"`
	RefOI        int64      `json:"ref_oi,omitempty"`
	Digits       string     `json:"digits,omitempty"`
	PartTypeCode string     `json:"part_type_code,omitempty"`
	PartType     string     `json:"part_type,omitempty"`
	UseMap       bool       `json:"use_map"`
	AllowZero    bool       `json:"allow_zero"`
	TextValue    string     `json:"text_value,omitempty"`
	Variable     *ObjectRef `json:"variable,omitempty"`
}

type MetadataValueUse struct {
	Role                string     `json:"role"`
	OwnerTN             string     `json:"owner_tn,omitempty"`
	OwnerKind           string     `json:"owner_kind,omitempty"`
	OwnerDXFElement     string     `json:"owner_dxf_element,omitempty"`
	OwnerDXFReference   string     `json:"owner_dxf_reference,omitempty"`
	OwnerOI             int64      `json:"owner_oi,omitempty"`
	OwnerVersion        int64      `json:"owner_version,omitempty"`
	OwnerDisplayVersion string     `json:"owner_display_version,omitempty"`
	OwnerName           string     `json:"owner_name,omitempty"`
	Seq                 int64      `json:"seq,omitempty"`
	ValueText           string     `json:"value_text,omitempty"`
	ValueVariable       *ObjectRef `json:"value_variable,omitempty"`
	MetadataOI          int64      `json:"metadata_oi,omitempty"`
	MetadataName        string     `json:"metadata_name,omitempty"`
}

type FunctionArgument struct {
	Seq            int64  `json:"seq,omitempty"`
	RefOI          string `json:"ref_oi,omitempty"`
	Name           string `json:"name,omitempty"`
	PassMethodCode string `json:"pass_method_code,omitempty"`
	PassMethod     string `json:"pass_method,omitempty"`
	DataTypeCode   string `json:"data_type_code,omitempty"`
	DataType       string `json:"data_type,omitempty"`
	IsArray        bool   `json:"is_array,omitempty"`
	IsOptional     bool   `json:"is_optional,omitempty"`
	DefaultValue   string `json:"default_value,omitempty"`
}

type ObjectProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Code  string `json:"code,omitempty"`
	Label string `json:"label,omitempty"`
}

type ComponentUse struct {
	OwnerKind          string `json:"owner_kind,omitempty"`
	OwnerOI            int64  `json:"owner_oi,omitempty"`
	OwnerVersion       int64  `json:"owner_version,omitempty"`
	OwnerName          string `json:"owner_name,omitempty"`
	OwnerTN            string `json:"owner_tn,omitempty"`
	Seq                int64  `json:"seq,omitempty"`
	ComponentType      string `json:"component_type,omitempty"`
	ComponentTypeLabel string `json:"component_type_label,omitempty"`
	DXFElement         string `json:"dxf_element,omitempty"`
	DXFReference       string `json:"dxf_reference,omitempty"`
	ComponentKind      string `json:"component_kind,omitempty"`
	RefColumn          string `json:"ref_column,omitempty"`
	RelationOI         int64  `json:"relation_oi,omitempty"`
	RelationSeq        int64  `json:"relation_seq,omitempty"`
	LanguageOI         string `json:"language_oi,omitempty"`
	LanguageName       string `json:"language_name,omitempty"`
	HasContent         bool   `json:"has_content"`
	ContentBytes       int64  `json:"content_bytes,omitempty"`
	// referenceOI is the object this use names, kept when one read names many
	// objects, so a caller can split the selected uses back per object. It is set
	// where the row is read, not from the position in the resolved list, because
	// owner resolution can drop a use. It is not published: the object an entry is
	// about is the answer's own object.
	referenceOI int64
}

type LayoutFrameUse struct {
	OwnerKind       string `json:"owner_kind,omitempty"`
	OwnerOI         int64  `json:"owner_oi,omitempty"`
	OwnerVersion    int64  `json:"owner_version,omitempty"`
	OwnerName       string `json:"owner_name,omitempty"`
	OwnerTN         string `json:"owner_tn,omitempty"`
	Seq             int64  `json:"seq,omitempty"`
	DXFElement      string `json:"dxf_element,omitempty"`
	DXFReference    string `json:"dxf_reference,omitempty"`
	RefColumn       string `json:"ref_column,omitempty"`
	Role            string `json:"role,omitempty"`
	RefName         string `json:"ref_name,omitempty"`
	LanguageOI      string `json:"language_oi,omitempty"`
	LanguageName    string `json:"language_name,omitempty"`
	NamedFlowOI     string `json:"named_flow_oi,omitempty"`
	NamedFlowName   string `json:"named_flow_name,omitempty"`
	TemplateOI      string `json:"template_oi,omitempty"`
	TemplateName    string `json:"template_name,omitempty"`
	MessageTypeOI   string `json:"message_type_oi,omitempty"`
	MessageTypeName string `json:"message_type_name,omitempty"`
	PaperTypeOI     string `json:"paper_type_oi,omitempty"`
	PaperTypeName   string `json:"paper_type_name,omitempty"`
	CanBeText       bool   `json:"can_be_text,omitempty"`
	CanBeGraphic    bool   `json:"can_be_graphic,omitempty"`
	CanBeTableFlow  bool   `json:"can_be_table_flow,omitempty"`
	CanBeTOC        bool   `json:"can_be_toc,omitempty"`
}
