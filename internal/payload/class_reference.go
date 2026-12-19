package payload

// ReferenceRecord is the derived class of a library-component reference: the
// placeholder a document puts where a shared component is to be composed in.
// It is COMPTYPE 19.
//
// Its class base is -101 and its stored version is -102. It shows the shape
// every derived class has: the derived record follows the base record, opens
// its own object, and stores the terminator that ends the payload. A correct
// reader therefore consumes the payload exactly.
//
// The DXF export names the page number and image OI fields.

// ReferenceRecordBase is the class base.
const ReferenceRecordBase int32 = -101

// A ReferenceRecord is the derived part of a library-component reference.
type ReferenceRecord struct {
	Version Version
	// HasVersion is false when the payload predates the version word, in which
	// case Version reports the class base and the object stores no terminator.
	HasVersion bool
	// PageNumber is the int32 storage of the page-number boolean, which the DXF
	// export carries as the page-number attribute. Only 0 and 1 are reported
	// as the page-number boolean in the DXF-shaped result.
	PageNumber int32
	// HasPageNumber is true only when the base version stores the page-number
	// word and the reader read it.
	HasPageNumber bool
	// RuleOverridden, SortVariableOI, SortVariableIndex and TabIndex are the
	// fields the DXF export names under those names.
	RuleOverridden, SortVariableOI, SortVariableIndex, TabIndex int32
	// HasSortVariable is true only when the base version stores both
	// sort-variable words and the reader read them.
	HasSortVariable bool
	// HasTabIndex is true only when the base version stores tab-index and the
	// reader read it.
	HasTabIndex bool
	// ImageOI is the image object instance referenced by the library-component
	// reference.
	ImageOI int32
	// Field1 is a stored scalar whose meaning is not established.
	Field1                int32
	Field1At              int
	HasImageOI, HasField1 bool
	// List1, List2 and List3 are three raw 32-bit vectors. The third is present
	// only when the first is not empty and reuses the first vector's count
	// rather than carrying its own.
	//
	// Each run's count is stored apart from its elements.
	List1, List2, List3 []int32
	// End is the offset after the object's terminator, which for a
	// library-component reference is the end of the payload.
	End int
}

// ReadReferenceRecord reads the derived part of a library-component reference,
// starting at the offset the base class finished on.
//
// baseVersion is the drawing-object version word, which is what every gate in
// this class is tested against.
func ReadReferenceRecord(c *Cursor, baseVersion int32) ReferenceRecord {
	result, _ := readReferenceRecord(c, baseVersion)
	return result
}
