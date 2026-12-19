package exstream

import "github.com/hajekt2/ccmlens/internal/payload"

func init() {
	registerSequentialAdapter(19, adaptReference)
}

const referenceSequentialStopReason = "the implemented reference classes did not consume the payload exactly"

// The family adapter for a library-component reference, COMPTYPE 19.
//
// A type 19 payload is the placeholder a document puts where a shared component
// is composed in. The sequential reader consumes its base record, derived record
// and terminator exactly, so every field this adapter takes comes from counting
// from byte zero.
//
// # What this adapter owns
//
// The identity fields come from the base header and are already owned across
// the whole surface by adaptBaseHeader. What this adapter adds is the rectangle.
// The reader takes the four words as the base record's rectangle and also
// consumes the scale factors in their base-record order before it lands on the
// payload's last byte.
//
// # What the class holds that the JSON contract has no field for
//
// A reference record carries six identified scalar settings and three counted
// word lists after the rectangle. The adapter exposes the scalar settings,
// including page number. The lists are populated and unnamed: their meaning is
// not established, so they are not reported under a guessed name.
func adaptReference(got payload.Component, a *sequentialDecode) {
	if got.Reference == nil {
		return
	}
	adaptDecodedComponent(got, a)
	a.ownReportedRect(&a.result.Rect, got.Header.Rect, got.Header.BaseComplete)

	ruleOverridden, ok := decodedReferenceBool(got.Reference.RuleOverridden)
	if !ok {
		a.result.ReferenceSettings = ReportedUnknown[DecodedContentReferenceSettings]("rule-overridden is not a boolean")
		return
	}
	var pageNumber *bool
	if got.Reference.HasPageNumber {
		pageNumber, ok = decodedReferenceBool(got.Reference.PageNumber)
		if !ok {
			a.result.ReferenceSettings = ReportedUnknown[DecodedContentReferenceSettings]("page-number is not a boolean")
			return
		}
	}
	var sortVariableOI, sortVariableIndex, tabIndex *int64
	if got.Reference.HasSortVariable {
		sortVariableOIValue := int64(got.Reference.SortVariableOI)
		sortVariableIndexValue := int64(got.Reference.SortVariableIndex)
		sortVariableOI = &sortVariableOIValue
		sortVariableIndex = &sortVariableIndexValue
	}
	if got.Reference.HasTabIndex {
		tabIndexValue := int64(got.Reference.TabIndex)
		tabIndex = &tabIndexValue
	}
	var imageOI *int64
	if got.Reference.HasImageOI {
		value := int64(got.Reference.ImageOI)
		imageOI = &value
	}
	a.result.ReferenceSettings = ReportedDecoded(DecodedContentReferenceSettings{
		RuleOverridden:    ruleOverridden,
		SortVariableOI:    sortVariableOI,
		SortVariableIndex: sortVariableIndex,
		TabIndex:          tabIndex,
		PageNumber:        pageNumber,
		ImageOI:           imageOI,
		Raw:               mappedReferenceRaw(got.Reference),
	})
}

// mappedReferenceRaw groups the reference record's one unnamed scalar word and
// three unnamed counted lists as a single raw projection. See
// DecodedContentRaw for the compatibility-policy exemption.
//
// Each list's label names the slot its elements are stored in, not the
// separate member holding its count. A consumer recovers each count from the
// run's length.
func mappedReferenceRaw(reference *payload.ReferenceRecord) *DecodedContentRaw {
	var words []DecodedContentRawWord
	if reference.HasField1 {
		words = append(words, DecodedContentRawWord{Label: "field 1", Value: int64(reference.Field1)})
	}
	var lists []DecodedContentRawList
	for _, entry := range []struct {
		label  string
		values []int64
	}{
		{"slot 1", rawReferenceWords(reference.List1)},
		{"slot 2", rawReferenceWords(reference.List2)},
		{"slot 3", rawReferenceWords(reference.List3)},
	} {
		if len(entry.values) == 0 {
			continue
		}
		lists = append(lists, DecodedContentRawList{Label: entry.label, Values: entry.values})
	}
	if len(words) == 0 && len(lists) == 0 {
		return nil
	}
	return &DecodedContentRaw{Words: words, Lists: lists}
}

func rawReferenceWords(values []int32) []int64 {
	if len(values) == 0 {
		return nil
	}
	result := make([]int64, len(values))
	for i, value := range values {
		result[i] = int64(value)
	}
	return result
}

func decodedReferenceBool(value int32) (*bool, bool) {
	switch value {
	case 0:
		result := false
		return &result, true
	case 1:
		result := true
		return &result, true
	default:
		return nil, false
	}
}
