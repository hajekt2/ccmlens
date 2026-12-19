package designstate

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The one projection from a decoded paragraph value to the contract's paragraph
// block.
//
// Both sources reach this function with the same input type and leave it with
// the same output type, so the interpretation is written once. See enums.go for
// the rule and internal/payload/paragraph.go for the tables.
// Each side owns the members its own report shape carries beyond the contract:
// the design CLI reports the stored ordinals, the style and flow members, the
// numbering colour and font indices and the keep booleans; the package CLI
// reports the contract's members and nothing else. Neither side owns what a
// stored code is called or what a stored measurement converts to.

// ProjectParagraph turns one decoded paragraph value into the contract's
// paragraph block.
// The scaler carries the refusal: a payload with no declared scale pair cannot
// produce one, so a caller holding a scaler has already passed it. What remains
// refusable here is an enumeration
// value the stored tables do not name, which returns a stated reason
// rather than a partial or guessed block. Both callers fail the whole block set
// closed on that reason, because a block set in which one block is a guess is
// not a block set anyone can compare.
func ProjectParagraph(para payload.ParagraphFormat, scale payload.LayoutScaler) (ParagraphBlock, error) {
	align, ok := Label(payload.ParagraphAligns, int64(para.Align))
	if !ok {
		return ParagraphBlock{}, fmt.Errorf("a block alignment of %d is not named", para.Align)
	}
	spacing, ok := Label(payload.ParagraphLineSpacings, int64(para.LineSpacing))
	if !ok {
		return ParagraphBlock{}, fmt.Errorf("a block line spacing of %d is not named", para.LineSpacing)
	}
	listType, ok := Label(payload.ParagraphListTypes, int64(para.ListType))
	if !ok {
		return ParagraphBlock{}, fmt.Errorf("a block list type of %d is not named", para.ListType)
	}
	numbering, err := projectNumbering(para)
	if err != nil {
		return ParagraphBlock{}, err
	}
	return ParagraphBlock{
		Align:        align,
		StartIndent:  scale.Rounded(para.StartIndent),
		EndIndent:    scale.Rounded(para.EndIndent),
		TextIndent:   scale.Rounded(para.TextIndent),
		SpaceBefore:  scale.Rounded(para.SpaceBefore),
		SpaceAfter:   scale.Rounded(para.SpaceAfter),
		SpaceBetween: scale.Rounded(para.SpaceBetween),
		LineHeight:   projectLineHeight(para, scale),
		LineSpacing:  spacing,
		ListType:     listType,
		Numbering:    numbering,
		Unit:         LayoutUnit,
	}, nil
}

// projectLineHeight publishes a paragraph's stored line height in the unit the
// stored word is actually in, which the line-spacing mode decides.
//
// In multiple spacing the word is a count of tenths of a line space, so it is
// not a length and the design resolution it was stored at does not change it.
// In the at-least, exact and exact-word modes the word is a length. Only fixed
// line spacing converts the word with the layout scaler: a length is
// re-expressed at the new resolution, a multiple is not.
//
// The published value is the stored word, so both sources state the same number
// for the same paragraph; see the paragraph-block note in
// docs/design-state-contract.md for the published meaning.
func projectLineHeight(para payload.ParagraphFormat, scale payload.LayoutScaler) int64 {
	if para.LineSpacing == paragraphLineSpacingMultiple {
		return int64(para.LineHeight)
	}
	return scale.Truncated(para.LineHeight)
}

// projectNumbering builds the list-item state of a bullet or number paragraph.
// An unnumbered paragraph has none.
//
// The value, counter and level are carried for any list. The number type and
// count mode are read only for a number list, which is the stored paragraph
// rule: a bullet has no counter style and no restart rule,
// so reading the members it left at their defaults would publish two settings
// the paragraph does not have.
func projectNumbering(para payload.ParagraphFormat) (*ParagraphNumbering, error) {
	if para.ListType == paragraphListNone {
		return nil, nil
	}
	numbering := &ParagraphNumbering{
		Value:   int64(para.NumberValue),
		Counter: int64(para.NumberCounter),
		Level:   int64(para.NumberLevel),
	}
	if para.ListType != paragraphListNumber {
		return numbering, nil
	}
	numberType, ok := Label(payload.ParagraphNumberTypes, int64(para.NumberType))
	if !ok {
		return nil, fmt.Errorf("a number list type of %d is not named", para.NumberType)
	}
	countMode, ok := Label(payload.ParagraphNumberCountModes, int64(para.NumberCountMode))
	if !ok {
		return nil, fmt.Errorf("a number count mode of %d is not named", para.NumberCountMode)
	}
	numbering.Type = numberType
	numbering.CountMode = countMode
	return numbering, nil
}

// The two stored list-type codes the projection tests for, named rather than
// written as bare 0 and 2 at the point of use. Their labels are
// payload.ParagraphListTypes at the same positions.
const (
	paragraphListNone   int32 = 0
	paragraphListNumber int32 = 2

	// paragraphLineSpacingMultiple is the stored mode whose line height is a
	// count of tenths of a line space rather than a design length. Its label is
	// payload.ParagraphLineSpacings at the same position.
	paragraphLineSpacingMultiple int32 = 5
)
