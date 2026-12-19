package payload

// CodeBlob is the compiled rule carried by a usage rule. Its magic, independent
// version, table counts and unframed ending are declared once in
// class_codeblob_schema.go; this package does not execute its instructions.

// CodeBlobMagic is the word a compiled rule opens with.
const CodeBlobMagic int32 = 0x03669f21

const (
	codeBlobExtraFrom      int32 = 0x160
	codeBlobRefIDAfter     int32 = 0x15e
	codeBlobSlotsAfter     int32 = 0x15f
	codeBlobWidePairFrom   int32 = 0x163
	codeBlobTraceByteAfter int32 = 0x160
	codeBlobCountWords           = 8
	codeBlobHalfWords            = 8
	codeBlobRefMinBytes          = 24
	codeBlobOpBytes              = 12
	codeBlobSlotBytes            = 8
)

// CodeBlobRef is one entry of the variable, function or label reference tables.
type CodeBlobRef struct {
	Words    [4]int32
	Name     string
	Word     int32
	RefID    int32
	HasRefID bool
}

// CodeBlobOp is one instruction table entry.
type CodeBlobOp struct {
	Word  int32
	A, B  uint8
	Half  uint16
	Extra int32
}

// CodeBlobSlot is one entry of the table added at version 352.
type CodeBlobSlot struct {
	Word     int32
	Half, Hi uint16
}

// CodeBlobDate is one date-time constant pool entry.
type CodeBlobDate struct {
	Ticks uint64
	Zone  int32
}

// CodeBlob is the projection of a compiled rule condition. Each field is read
// in stored order.
type CodeBlob struct {
	Version int32
	// Counts and Halves keep the stored header order. The last four halfwords
	// are signed pool lengths; the meaning of the other words is not
	// established.
	Counts                       [codeBlobCountWords]int32
	Halves                       [codeBlobHalfWords]uint16
	Word1, Word2                 int32
	Half1                        uint16
	Byte                         uint8
	HasExtra                     bool
	Variables, Functions, Labels []CodeBlobRef
	Ops                          []CodeBlobOp
	Slots                        []CodeBlobSlot
	Numbers                      []string
	Dates                        []CodeBlobDate
	Pairs                        [][2]int32
	Operands                     []CodeBlobOperand
	Source                       string
	Traces                       []CodeBlobTrace
	Stopped                      string
}

// CodeBlobOperand is one operand entry; Kind selects text or two counted runs.
type CodeBlobOperand struct {
	Flag, Length int32
	Kind         int32
	HasKind      bool
	Text         string
	Words        []int32
	Pairs        []CodeBlobOperandPair
}

// CodeBlobOperandPair widens its middle fields from halfwords at version 355.
type CodeBlobOperandPair struct{ A, B, C, D int32 }

// CodeBlobTrace is one trace entry stored after the condition. The projection
// does not report bytes the reader steps over.
type CodeBlobTrace struct {
	Words  [5]int32
	Halves [2]uint16
	Byte   uint8
}
