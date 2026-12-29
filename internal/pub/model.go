package pub

import "github.com/hajekt2/ccmlens/internal/designstate"

type ReportRow struct {
	Category      string
	Name          string
	Version       string
	LastEdit      string
	Owner         string
	CatalogOffset int
}

type CodeArtifact struct {
	Kind         string
	Symbol       string
	Offset       int
	Text         string
	ResolvedText string
	// SourceText is the original Exstream Design source the package stores
	// alongside the compiled block. It is empty when the package holds no
	// source for the artifact, which is normal for rules built from the
	// condition editor rather than typed as logic.
	SourceText string
}

// TextSegment is one part of a paragraph content stream: either literal text or
// an inline variable reference. Segments are the decoder's intermediate form and
// are not part of public JSON.
type TextSegment struct {
	Kind  string
	Value string
}

const (
	textSegmentLiteral  = "text"
	textSegmentVariable = "variable"
	textSegmentBreak    = "break"
)

// FileMapping is one field of a File's datamap and the variable it fills.
//
// The mapping names its variable by local id and nothing else; the name is the
// catalog's answer for that id. VariableOI reports the id itself, which is the
// edge as the record declares it: a name is what a reader recognizes, and an OI
// is what pairs this variable with the same variable read from the design
// repository.
//
// Attribute is the XML attribute of the element at Path that the variable reads,
// and absent for a mapping that reads the text of the element.
type FileMapping struct {
	Path       string  `json:"path"`
	Attribute  string  `json:"attribute,omitempty"`
	Variable   *string `json:"variable,omitempty"`
	VariableOI *uint32 `json:"variable_oi,omitempty"`
	Layout     *uint32 `json:"layout,omitempty"`
	Begin      *uint32 `json:"begin,omitempty"`
	Length     *uint32 `json:"length,omitempty"`
}

type FileInfo struct {
	FileType    *string       `json:"file_type"`
	Format      *string       `json:"format"`
	Datasource  *string       `json:"datasource"`
	SourcePath  *string       `json:"source_path"`
	DatamapPath *string       `json:"datamap_path"`
	RootPath    *string       `json:"root_path"`
	Encoding    *string       `json:"encoding"`
	Delimiter   *string       `json:"delimiter"`
	Mappings    []FileMapping `json:"mappings"`
}

// FontProperties are the four font-row members the package catalog carries
// beyond the object's rendered name. Decoration is deliberately absent: the
// package row has no underline or strikethrough member, so the design-state
// projection declares that contract field unavailable rather than inventing a
// value from the label.
type FontProperties struct {
	Family      string `json:"family"`
	PointSizePT string `json:"point_size_pt"`
	Style       string `json:"style"`
	Weight      int64  `json:"weight"`
}

// VariableSettings is the grouped projection of the settings the variable
// record stores around its two nested value lists. The names and grouping match
// ccmlens-design's variable description so the same fact has one public
// vocabulary across the two inputs.
type VariableSettings struct {
	Type        *VariableTypeSettings        `json:"type,omitempty"`
	Format      *VariableFormatSettings      `json:"format,omitempty"`
	Calculation *VariableCalculationSettings `json:"calculation,omitempty"`
	Validation  *VariableValidationSettings  `json:"validation,omitempty"`
	Lookup      *VariableLookupSettings      `json:"lookup,omitempty"`
	Defaults    []VariableDefaultValue       `json:"defaults,omitempty"`
	// DefaultsDeclared is the count the package record declares before any
	// entry is decoded. DefaultsUnavailable is the suffix that could not be
	// structurally walked; its absence means zero unavailable entries.
	DefaultsDeclared    *uint32                      `json:"defaults_declared,omitempty"`
	DefaultsUnavailable *uint32                      `json:"defaults_unavailable,omitempty"`
	Placeholder         *VariablePlaceholderSettings `json:"placeholder,omitempty"`
	Interactive         *VariableInteractiveSettings `json:"interactive,omitempty"`
	Privacy             *VariablePrivacySettings     `json:"privacy,omitempty"`
}

// VariableDefaultValue is one default-value entry in a variable record.
//
// The stored package record carries the entry's sequence, language OI, and
// stored string value. The other scalar in the default-value record is retained
// only as an internal structural field because its semantic identity is not yet
// established.
type VariableDefaultValue struct {
	Sequence   uint32 `json:"sequence"`
	LanguageOI uint32 `json:"language_oi"`
	Value      string `json:"value"`
}

type VariableTypeSettings designstate.VariableTypeSettingsFields[uint32]

type VariableFormatSettings designstate.VariableFormatSettingsFields[uint32]

type VariableCalculationSettings designstate.VariableCalculationSettingsFields

type VariableValidationSettings struct {
	Type      *string                    `json:"type,omitempty"`
	Action    *string                    `json:"action,omitempty"`
	Validate1 *string                    `json:"validate_1,omitempty"`
	Validate2 *string                    `json:"validate_2,omitempty"`
	Function  *VariableFunctionReference `json:"function,omitempty"`
}

type VariableLookupSettings designstate.VariableLookupSettings

// VariableFunctionReference is a validation function edge as the package
// record declares it. The local id is the stable OI of the catalog Function;
// Name is present only when that catalog row resolves. A non-zero id whose row
// does not resolve is retained with an absent name and gets an object-local
// availability declaration instead of being silently discarded.
type VariableFunctionReference struct {
	Name *string `json:"name,omitempty"`
	OI   *uint32 `json:"oi,omitempty"`
}

// PackageFieldAvailability carries an object-relative availability declaration
// through a stored package report. The design-state projection converts it to
// designstate.FieldAvailability, preserving the same fail-closed distinction
// after a report is read back from disk.
type PackageFieldAvailability struct {
	Path   string `json:"path"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type VariablePlaceholderSettings designstate.VariablePlaceholderSettingsFields[uint32]

type VariableInteractiveSettings designstate.VariableInteractiveSettingsFields[uint32]

type VariablePrivacySettings designstate.VariablePrivacySettings

type PackageObject struct {
	ObjectType string
	Name       string
	// ReportLabel is the full type label the format's report uses. The report
	// truncates it to twelve characters at render time.
	ReportLabel string
	ReportName  string
	Version     *float64
	LastEditISO string
	Owner       string
	// Font is present only on Font objects. It keeps the catalog row's proven
	// properties in the stored report so NewDesignState has the same evidence
	// when it projects a report read back from disk as it has for a fresh parse.
	Font *FontProperties
	// NamedColors is present only on the Named Colors object. It keeps the
	// decoded palette so runs can name the colour an entry selects and so a
	// stored report projects the same design state as a fresh parse.
	NamedColors   []NamedColor
	CatalogOffset int
	TypeCode      *uint32
	LocalID       *uint32
	Pointer       *uint32
	// DataType, CalcMethod, ComputeTime, and PostSort are a Variable's stored
	// settings: what it holds, how it gets its value, when its value is computed,
	// and when it is computed during a post-sort run. Empty on every other
	// object type, and on a Variable whose stored code the format's
	// enumeration does not cover.
	//
	// PostSort is additionally empty when the object's block run does not
	// resolve, because that run is the anchor it is read from.
	DataType         string
	CalcMethod       string
	ComputeTime      string
	PostSort         string
	VariableSettings *VariableSettings
	Availability     []PackageFieldAvailability
	Code             *CodeArtifact
	Arguments        []string
	ArgumentDetails  []FunctionArgumentDetails
	// TextContent is one entry per stored content stream, each rendered with
	// inline variable references wrapped in braces and run boundaries as line
	// breaks.
	TextContent []string
	// TextBlocks is the paragraph formatting of the text boxes this owner itself
	// authored. Message owners come from direct text payloads; Page and
	// Page Template owners are populated only where the graphic wrapper's
	// attribution holds. A wrapper that crosses a logical-content root mixes the
	// page's own wording with the wording of the library components placed on it
	// and names neither author, so such an owner reports none of its own and
	// declares text not-in-source.
	TextBlocks []ParagraphBlock
	// TextRuns is the same wording as TextBlocks broken into styled runs, each
	// carrying the font it is drawn in and its colour. It is empty when no text
	// box could be projected completely, and on the mixed-authorship owners
	// above.
	TextRuns []TextRun
	// ComposedTextBlocks and ComposedTextRuns are the composed stream of a Page
	// or Page Template owner, in the order the design is flattened into it: the
	// owner's own drawing children and the children of everything placed on it, in
	// one sequence. A Message owner carries neither, because it is stored as one
	// drawing object.
	ComposedTextBlocks []ParagraphBlock
	ComposedTextRuns   []TextRun
	FileInfo           *FileInfo
}

// FunctionArgumentDetails is the metadata the package stores for one declared
// function argument.
//
// The pass-method and data-type codes are kept even when this build does not
// know their label.  The two boolean members are validated against the
// format's 0/1 representation before they reach this model, and the default
// is the verbatim length-prefixed string stored in the argument record.
type FunctionArgumentDetails struct {
	Name           string `json:"name"`
	PassMethodCode uint32 `json:"pass_method_code"`
	PassMethod     string `json:"pass_method,omitempty"`
	DataTypeCode   uint32 `json:"data_type_code"`
	DataType       string `json:"data_type,omitempty"`
	IsArray        bool   `json:"is_array"`
	IsOptional     bool   `json:"is_optional"`
	DefaultValue   string `json:"default_value"`
}

type PackageReport struct {
	File string
	// SHA256 is the digest of the exact bytes parsed, so a report can be tied
	// back to the package it came from after both have been stored.
	SHA256 string
	// Mode is the depth the report was built at. The detail fields are populated
	// only in detailed mode, so a consumer cannot tell an absent body from an
	// undecoded one without it.
	Mode JSONMode
	// ObjectTypes is the --type selection applied, nil when the report covers the
	// whole package.
	ObjectTypes         []string
	Overview            map[string]any
	Objects             []PackageObject
	Summary             map[string]any
	UnknownCatalogTypes []UnknownCatalogType
	// Format is the container generation the package belongs to and what this
	// build reads from it. A caller needs it to tell an absent field apart from
	// an undecodable one.
	Format   FormatGeneration
	Warnings []string
}

// UnknownCatalogType records a named catalog entry the parser has no mapping
// for. The JSON tags serve the package projection, whose shared diff reports omitted types as a
// limit on the comparison; the package report surfaces the same facts as
// warnings on standard error.
type UnknownCatalogType struct {
	TypeCode uint32   `json:"type_code"`
	Count    int      `json:"count"`
	Examples []string `json:"examples,omitempty"`
}

// Object type codes, report labels, section order, and the unversioned set live in
// types.go.
