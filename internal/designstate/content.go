package designstate

// The content leaves.
//
// Each of these states one fact once for both sources. Where the sources agree
// the contract keeps what they agree on. Where they disagree the contract picks
// one reading and says why here, because a silent pick lets the two sources
// drift apart.

// TextBox is one text box's formatting and wording.
//
// Boxes are in report order within an object, blocks in body order within a
// box, and runs in body order within a box. None of the three carries an
// ordinal beyond the box's own, because position in the emitted list is the
// position, and a second representation of the same order is a second thing
// that can be wrong.
type TextBox struct {
	Order  int64            `json:"order"`
	Blocks []ParagraphBlock `json:"blocks,omitempty"`
	Runs   []TextRun        `json:"runs,omitempty"`
}

// LayoutUnit is the unit every scaled measurement in a ParagraphBlock is
// reported in. Both sources convert from stored design units by the canonical
// 1000 scale over the owning text box's design resolution, so source-specific
// LayoutScale values cannot make the two documents use different quantities.
const LayoutUnit = "lu"

// ParagraphBlock is one paragraph's formatting.
//
// This is the layout-unit-normalized presentation, and both CLIs apply the same
// canonical conversion to the same decoded paragraph value.
type ParagraphBlock struct {
	Align        string              `json:"align"`
	StartIndent  int64               `json:"start_indent"`
	EndIndent    int64               `json:"end_indent"`
	TextIndent   int64               `json:"text_indent"`
	SpaceBefore  int64               `json:"space_before"`
	SpaceAfter   int64               `json:"space_after"`
	SpaceBetween int64               `json:"space_between"`
	LineHeight   int64               `json:"line_height"`
	LineSpacing  string              `json:"line_spacing"`
	ListType     string              `json:"list_type"`
	Numbering    *ParagraphNumbering `json:"numbering,omitempty"`
	Unit         string              `json:"unit"`
}

// ParagraphNumbering is the list-item state of a bullet or number paragraph,
// absent on an unnumbered one. Type and CountMode are the number list's
// enumerations and are absent on a bullet, which has neither.
type ParagraphNumbering struct {
	Type      string `json:"type,omitempty"`
	CountMode string `json:"count_mode,omitempty"`
	Value     int64  `json:"value"`
	Counter   int64  `json:"counter"`
	Level     int64  `json:"level"`
}

// Text run kinds. Both sources use these two words.
const (
	RunLiteral  = "literal"
	RunVariable = "variable"
)

// TextRun is one styled piece of a text box's wording.
//
// Two things here are decided rather than inherited.
//
// Text is the literal characters only, and a variable run has none. A stored
// variable run holds the designer's sample value beside the variable
// reference. Reporting it as wording would make the two sources disagree by
// construction on every variable run - a diff would report wording changes
// that are not wording at all. The reference is the fact; the sample is not.
//
// Font is a structure rather than a bare name because the two sources prove
// different amounts of it. The database resolves the FONT row and can fill
// every member it carries; a package resolves the Font catalog row and fills
// family, point size, style, and weight while declaring decoration unavailable
// because the row has no underline or strikethrough member.
type TextRun struct {
	Kind     string `json:"kind"`
	Text     string `json:"text,omitempty"`
	Variable *Ref   `json:"variable,omitempty"`
	Font     *Font  `json:"font,omitempty"`
	Color    *Color `json:"color,omitempty"`
}

// Font is the font a run is drawn in. Ref always resolves to a named font
// object; the rest are the resolved FONT row's members.
type Font struct {
	Ref         Ref    `json:"ref"`
	Family      string `json:"family,omitempty"`
	PointSizePT string `json:"point_size_pt,omitempty"`
	Style       string `json:"style,omitempty"`
	Weight      int64  `json:"weight,omitempty"`
	Decoration  string `json:"decoration,omitempty"`
}

// Colour models. Both sources use these three words.
const (
	ColorRGB   = "rgb"
	ColorCMYK  = "cmyk"
	ColorNamed = "named-color"
)

// Color is a colour in whichever model the payload stores.
//
// The channels are nested rather than flat, because flat channels would let an
// rgb kind carry a cyan with nothing in the type saying that is wrong. Kind
// selects exactly one member here.
//
// NamedColor is a reference because a named colour is an object. The database
// resolves it to an OI; a package carries selector 50 and a value into one
// type-80 colour list beside one palette row rather than one object per colour.
// The catalog carries no per-entry colour name or OI link, so a package
// document reports the kind with no reference and declares named_color
// not-decoded. Emitting the stored palette value instead would put an internal
// identifier into public output and invite a lookup that is not there.
type Color struct {
	Kind       string `json:"kind"`
	NamedColor *Ref   `json:"named_color,omitempty"`
	RGB        *RGB   `json:"rgb,omitempty"`
	CMYK       *CMYK  `json:"cmyk,omitempty"`
}

type RGB struct {
	Red   int64 `json:"red"`
	Green int64 `json:"green"`
	Blue  int64 `json:"blue"`
}

type CMYK struct {
	Cyan    int64 `json:"cyan"`
	Magenta int64 `json:"magenta"`
	Yellow  int64 `json:"yellow"`
	Black   int64 `json:"black"`
}

// Code origins, so one value means one thing across both contracts.
const (
	// CodeStoredSource is the Design source the artifact was authored as.
	CodeStoredSource = "stored_source"
	// CodeReconstructed is a body rebuilt from the compiled form, which is the
	// normal case for rules built in the condition editor rather than typed.
	CodeReconstructed = "reconstructed"
)

// Code is one object's logic body.
//
// Origin is required, not optional: a reconstructed body and an authored one
// can differ in whitespace and in the shape of an expression without differing
// in meaning, so a consumer comparing two bodies has to know whether it is
// comparing two authored texts or a text with a reconstruction.
type Code struct {
	Origin string `json:"origin"`
	Text   string `json:"text"`
	// Arguments are a function's declared parameters, in declaration order.
	Arguments []string `json:"arguments,omitempty"`
}

// DataFile is a data file's mapping, in the members both sources prove.
//
// A repository carries more about a data file - record layouts, validation
// rules. A package does not carry those at all, so they
// belong in Properties on the object rather than here, where their absence on
// every package document would have to be declared field by field forever.
type DataFile struct {
	FileType    string            `json:"file_type,omitempty"`
	Format      string            `json:"format,omitempty"`
	Datasource  string            `json:"datasource,omitempty"`
	SourcePath  string            `json:"source_path,omitempty"`
	DatamapPath string            `json:"datamap_path,omitempty"`
	RootPath    string            `json:"root_path,omitempty"`
	Encoding    string            `json:"encoding,omitempty"`
	Delimiter   string            `json:"delimiter,omitempty"`
	Mappings    []DataFileMapping `json:"mappings,omitempty"`
}

// DataFileMapping is one field of a data file bound to a variable. Mappings are
// in stored order, which both sources preserve, so there is no ordinal.
//
// Begin, Length, and Layout are pointers because zero is a legitimate offset
// and a legitimate layout, and the contract has to be able to say that a
// fixed-position mapping starts at column zero without that being read as
// "no position stated".
//
// Attribute is the XML attribute of the element at Path that the variable
// reads. It is absent for a mapping that reads the text of the element.
type DataFileMapping struct {
	Path      string `json:"path"`
	Attribute string `json:"attribute,omitempty"`
	Variable  *Ref   `json:"variable,omitempty"`
	Layout    *int64 `json:"layout,omitempty"`
	Begin     *int64 `json:"begin,omitempty"`
	Length    *int64 `json:"length,omitempty"`
}

// VariableSettings is a variable's stored settings, grouped.
//
// The grouping gives one fact one public vocabulary. Two rules apply.
//
// The stored ordinals are not published. Only the label of an enumerated
// setting is, because the code is not a shared fact: the two inputs write the
// same enumeration at different ordinals where a value set has been compacted
// - internal/payload records that the Empower import type is 32 in a
// repository and 21 in a package stream - so publishing codes beside labels
// would invite a consumer to compare the one member that is guaranteed to
// disagree.
//
// The calculation method and compute time sit inside the type and calculation
// groups, not flat on the object, so a fact has one place.
//
// The labels themselves are internal/payload's, referenced and not copied. That
// single ownership keeps the two CLIs reporting the same word for the same
// stored code.
type VariableSettings struct {
	Type        *VariableTypeSettings        `json:"type,omitempty"`
	Format      *VariableFormatSettings      `json:"format,omitempty"`
	Calculation *VariableCalculationSettings `json:"calculation,omitempty"`
	Validation  *VariableValidationSettings  `json:"validation,omitempty"`
	Lookup      *VariableLookupSettings      `json:"lookup,omitempty"`
	Placeholder *VariablePlaceholderSettings `json:"placeholder,omitempty"`
	Interactive *VariableInteractiveSettings `json:"interactive,omitempty"`
	Privacy     *VariablePrivacySettings     `json:"privacy,omitempty"`
	// Defaults is the variable's stored default values, in stored order. It is
	// the one member that is a collection rather than a group of scalar
	// members, because the source stores an ordered list of them and comparing
	// the list is the whole question.
	Defaults []VariableDefaultValue `json:"defaults,omitempty"`
}

// Every settings member is a pointer so that a stated value and an unstated one
// are different documents. An unstated member that is not covered by an
// availability declaration means the variable does not carry that setting.
// Defaults is the one member that is a collection: an absent one is a variable
// that stores no default entry, and a declaration covers the case where the
// source could not be read.

// VariableDefaultValue is one stored default value of a variable.
//
// Both sources key a default by the sequence it holds in and the language it
// applies to, and both write language OI zero for the entry that applies to no
// specific language: a repository stores it in E_DEFAULT_VALUE.REF_OI, where
// zero is the placeholder language, and a package stores the same zero in the
// entry's language field. The language is carried as the stored OI rather than
// as a resolved reference because neither source proves the language row behind
// it: a repository's REF_OI 4 names E_LANGUAGE, and a package carries the
// ordinal with no object link at all.
// Value is the stored text, verbatim. It is not an effective value: an empty
// default is a stored empty string, which is a different fact from a variable
// that stores no default entry.
type VariableDefaultValue struct {
	Sequence   int64  `json:"sequence"`
	LanguageOI int64  `json:"language_oi"`
	Value      string `json:"value"`
}

// VariableTypeSettings is what the variable holds. DataType is
// payload.VariableDataTypes.
type VariableTypeSettings struct {
	DataType *string `json:"data_type,omitempty"`
	VariableTypeSettingsFields[int64]
}

type VariableFormatSettings VariableFormatSettingsFields[int64]

// VariableCalculationSettings is how and when the variable gets its value.
// Method is payload.VariableCalcMethods; ComputeTime and PostSort are
// payload.VariableComputeTimes.
//
// IsFormula is the stored flag rather than a restatement of Method. Both
// sources read it separately, and keeping it lets a consumer see the one case
// that matters: a variable whose flag and method disagree.
type VariableCalculationSettings struct {
	Method      *string `json:"method,omitempty"`
	ComputeTime *string `json:"compute_time,omitempty"`
	PostSort    *string `json:"post_sort,omitempty"`
	VariableCalculationSettingsFields
}

type VariableValidationSettings struct {
	Type      *string `json:"type,omitempty"`
	Action    *string `json:"action,omitempty"`
	Validate1 *string `json:"validate_1,omitempty"`
	Validate2 *string `json:"validate_2,omitempty"`
	Function  *Ref    `json:"function,omitempty"`
}

type VariableLookupSettings struct {
	AutoLookup *string `json:"auto_lookup,omitempty"`
	Type       *string `json:"type,omitempty"`
	Action     *string `json:"action,omitempty"`
	Sorted     *string `json:"sorted,omitempty"`
}

type VariablePlaceholderSettings VariablePlaceholderSettingsFields[int64]

type VariableInteractiveSettings VariableInteractiveSettingsFields[int64]

type VariablePrivacySettings struct {
	MaskChar *string `json:"mask_char,omitempty"`
	MaskAll  *string `json:"mask_all,omitempty"`
}
