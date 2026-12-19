package payload

// ComponentRule is the class stored inline inside a drawing object when a rule is
// attached to it. It is the reason the component reference name moves: the
// rule's comparison value and its compiled script are stored before the name,
// and the script's length varies.
//
// Its class base is 104, so its first block ordinal is 106. Blocks 106 and 107
// declare size zero and then carry a string after them. The declared size is
// only reliable for a skipped block; a known block's fields must be read
// explicitly rather than trusting the declared size, which is what Object.Block
// plus an explicit field read does.

// ComponentRuleBase is the class base. The first block ordinal is base + 2.
const ComponentRuleBase int32 = 104

// A ComponentRule is one inline rule record.
type ComponentRule struct {
	Version Version
	// OI is the rule's object identifier, the value DXF reports when a
	// component references a usage rule.
	OI int32
	// OwnerTableNumber and DefaultInclude are the first named scalar members after the rule
	// OI in the normal form.
	OwnerTableNumber  int32
	HasOwnerTN        bool
	DefaultInclude    int32
	HasDefaultInclude bool
	// SimpleCondition selects the optional condition-variable and comparison
	// group. ConditionVarOI is present only when that selector is nonzero.
	SimpleCondition    int32
	HasSimpleCondition bool
	ConditionVarOI     int32
	HasConditionVarOI  bool
	// CompareValue is the rule's comparison text, present only when the rule
	// carries one.
	CompareValue    string
	HasCompareValue bool
	// Name is the rule's name.
	Name    string
	HasName bool
	// InLibrary, WatchLevel, TraceLevel and SubstitutionTime are named scalar
	// members. The values remain raw enum or flag codes because this reader does
	// not invent labels.
	InLibrary           int32
	HasInLibrary        bool
	WatchLevel          int32
	HasWatchLevel       bool
	TraceLevel          int32
	HasTraceLevel       bool
	SubstitutionTime    int32
	HasSubstitutionTime bool
	// Script is the trailing string in the normal stored form. It is present for
	// source, compiled, and zero-zero selector pairs, and can coexist with
	// CodeBlob.
	Script    string
	HasScript bool
	// Words lists the scalar words of the record in stored order. It can overlap
	// a separately named selector, and it assigns no meaning to unnamed words.
	Words []int32
	// HasCodeBlob reports that the selector pair includes compiled code, and
	// CodeBlob is that nested record. It does not make Script absent.
	HasCodeBlob bool
	CodeBlob    *CodeBlob
	// Stopped names the record the reader could not cross, empty when the
	// rule was read whole.
	Stopped string
}

// Version thresholds for the fields that follow.
const (
	componentRuleCompareFrom           int32 = 104 // version >= 104 carries the compare block
	componentRuleNameAfter             int32 = 101 // version > 101 carries the name and its trailer
	componentRuleSubstitutionTimeAfter int32 = 102 // version > 102 carries one more word
	componentRuleProbeAfter            int32 = 105 // version > 105 carries one more word
)

// TextRuleBase is the class base of the rule's second stored form.
// It is -101 while the stored version is 104, so the base and the version
// disagree in sign; End still crosses it because the terminator follows the
// fields directly.
const TextRuleBase int32 = -101
