package pub

import "fmt"

// ValidatedDesignManagerVersion is the one version whose packages read in full:
// every decoder is supported and each report row is emitted in the package's
// own section and row order. Every other generation below carries a weaker
// claim.
const ValidatedDesignManagerVersion = "1606070"

// The support level this build states for a format generation.
const (
	// SupportValidated means every decoder is supported and rows keep the
	// package's own order.
	SupportValidated = "validated"
	// SupportDecoded means the container and every decoder that applies read
	// the generation, but row order is not stated for it.
	SupportDecoded = "decoded"
	// SupportPartial means the container reads but at least one decoder is not
	// stated as supported.
	SupportPartial = "partial"
	// SupportUnrecognized means the version is outside the generation table.
	// The container may still read; this build states nothing about it.
	SupportUnrecognized = "unrecognized"
)

// What one decoder does on a generation.
const (
	// DecoderSupported: reads this generation.
	DecoderSupported = "supported"
	// DecoderPartial: reads some object classes of this generation and not
	// others.
	DecoderPartial = "partial"
	// DecoderUnproven: neither support nor failure is stated for this
	// generation.
	DecoderUnproven = "unproven"
	// DecoderUnsupported: yields nothing on this generation.
	DecoderUnsupported = "unsupported"
)

// FormatDecoders states, per decoder, what a generation yields. It exists so a
// caller can tell an empty field apart from an undecodable one without knowing
// the format history, which is the difference between "this package has no
// rules" and "this build cannot read rules here".
type FormatDecoders struct {
	// Inventory covers the catalog projection: object type, name, version, last
	// edit, owner, and the package overview around them.
	Inventory string `json:"inventory"`
	// VariableSettings covers data_type, calc_method, compute_time, post_sort
	// and the grouped variable_settings block.
	VariableSettings string `json:"variable_settings"`
	// Code covers rule and function bodies, stored source, and arguments.
	Code string `json:"code"`
	// TextContent covers the plain wording of a paragraph.
	TextContent string `json:"text_content"`
	// TextBlocks covers the formatted projection: text_blocks and text_runs.
	TextBlocks string `json:"text_blocks"`
	// FileInfo covers data file descriptions and their mapping lists.
	FileInfo string `json:"file_info"`
}

// FormatGeneration is the container generation a package belongs to, and what
// this build can read from it.
//
// A package is not simply supported or unsupported: the container, the
// catalog rows, and each payload decoder read different ranges of versions, so a caller that
// only learns "unvalidated" cannot tell which of its fields to trust.
type FormatGeneration struct {
	// Label is the Exstream major.minor line, for example "16.06".
	Label string `json:"label"`
	// DesignManagerVersion is the value the package's own catalog carries.
	DesignManagerVersion string `json:"design_manager_version"`
	// Support is how far this generation has been taken; see the constants.
	Support string `json:"support"`
	// Decoders states what each decoder yields on this generation.
	Decoders FormatDecoders `json:"decoders"`
	// Note explains the support level in one sentence.
	Note string `json:"note"`
}

// generationEvidence is one Design Manager version with its stated support.
type generationEvidence struct {
	version  uint32
	support  string
	decoders FormatDecoders
	note     string
}

// generationEvidenceTable is the generation table, highest version first.
//
// Each row records the support level and per-decoder state for one Design
// Manager version.
var generationEvidenceTable = []generationEvidence{
	{
		version: 1606070,
		support: SupportValidated,
		decoders: FormatDecoders{DecoderSupported, DecoderSupported, DecoderSupported,
			DecoderSupported, DecoderSupported, DecoderSupported},
		note: "every decoder supported; report rows keep the package's own section and row order",
	},
	{
		version: 1606001,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderSupported, DecoderSupported,
			DecoderSupported, DecoderSupported, DecoderUnsupported},
		note: "inventory, variable settings, code, paragraph wording, and formatted text read; File objects decode file information without report rows",
	},
	{
		// 16.03 packages walk exactly like 16.06 - same catalog rows, exact
		// declared size, end marker - and variable settings read in full. Code,
		// formatted text and file information are not stated for this
		// generation.
		version: 1603000,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderSupported, DecoderUnproven,
			DecoderSupported, DecoderUnproven, DecoderUnproven},
		note: "inventory, variable settings, and paragraph wording read; code, formatted text, and file information remain unproven",
	},
	{
		// 9.00 reads rule bodies and paragraph wording in full, but the
		// variable settings block is not where this build looks for it.
		version: 900112,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderUnsupported, DecoderSupported,
			DecoderSupported, DecoderSupported, DecoderUnproven},
		note: "inventory, code, paragraph wording, and formatted text read; variable settings do not read and file information remains unproven",
	},
	{
		version: 900105,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderUnsupported, DecoderSupported,
			DecoderSupported, DecoderSupported, DecoderUnproven},
		note: "inventory, code, paragraph wording, and formatted text read; variable settings do not read and file information remains unproven",
	},
	{
		// 8.06 is where the font catalog row gains its face and extras block.
		// Some rule bodies on this generation do not decode.
		version: 806102,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderUnsupported, DecoderUnsupported,
			DecoderSupported, DecoderSupported, DecoderUnproven},
		note: "inventory, paragraph wording, and formatted text read; variable settings and code do not read, and file information remains unproven",
	},
	{
		version: 800305,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderSupported, DecoderUnsupported, DecoderUnproven,
			DecoderUnproven, DecoderUnproven, DecoderUnproven},
		note: "inventory reads; variable settings do not, and code, text, and file information remain unproven",
	},
	{
		// The oldest generation in the table. This build does not locate the
		// object record of every class: documents, pages, and variables resolve
		// their names, rules do not, and the application record is not found.
		version: 505401,
		support: SupportPartial,
		decoders: FormatDecoders{DecoderPartial, DecoderUnsupported, DecoderUnproven,
			DecoderUnproven, DecoderUnproven, DecoderUnproven},
		note: "inventory reads for most object classes but not all; variable settings do not, and code, text, and file information remain unproven",
	},
}

// unrecognizedDecoders is what a version outside the table reports. Nothing is
// claimed either way: a newer package may read perfectly, and this build states
// no support it does not record.
var unrecognizedDecoders = FormatDecoders{DecoderUnproven, DecoderUnproven, DecoderUnproven,
	DecoderUnproven, DecoderUnproven, DecoderUnproven}

// generationLabel renders the Exstream major.minor line a version encodes. The
// value is MMmmbbb: build in the last three digits, minor in the two before it,
// major in what remains. 1606070 is 16.06 build 070, 900105 is 9.00 build 105.
func generationLabel(version uint32) string {
	if version == 0 {
		return "unknown"
	}
	return fmt.Sprintf("%d.%02d", version/100000, (version/1000)%100)
}

// describeGeneration reports a support level only for an exact recorded version.
func describeGeneration(version uint32) FormatGeneration {
	generation := FormatGeneration{
		Label:                generationLabel(version),
		DesignManagerVersion: fmt.Sprint(version),
		Support:              SupportUnrecognized,
		Decoders:             unrecognizedDecoders,
		Note:                 "this version is not in this build's format table; the container may read, and no decoder support is stated",
	}
	if version == 0 {
		generation.DesignManagerVersion = ""
		generation.Note = "the package does not state a Design Manager version"
		return generation
	}
	for _, evidence := range generationEvidenceTable {
		if version == evidence.version {
			generation.Support = evidence.support
			generation.Decoders = evidence.decoders
			generation.Note = evidence.note
			break
		}
	}
	return generation
}

// generationWarnings is what the CLI prints to standard error. A validated
// package says nothing; everything else names its generation and what is not
// available, so a reader is told which fields to distrust rather than being left
// to guess from a bare version mismatch.
func (generation FormatGeneration) generationWarnings() []string {
	if generation.Support == SupportValidated {
		return nil
	}
	version := generation.DesignManagerVersion
	if version == "" {
		version = "unknown"
	}
	return []string{fmt.Sprintf("package is Exstream %s (Design Manager %s), support level %q: %s",
		generation.Label, version, generation.Support, generation.Note)}
}
