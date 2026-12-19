package designstate

import (
	"strconv"
	"strings"
)

// BlocksSignature retains each producer's established collapse encoding. The
// repository includes Unit; the package report's key has no such member.
func BlocksSignature(blocks []ParagraphBlock, repository bool) string {
	var out strings.Builder
	separator, start, end := "|", "", ";"
	if repository {
		separator, start, end = "\x01", "\x00", ""
	}
	numbers := func(values ...int64) {
		for _, value := range values {
			if repository {
				out.WriteString(separator)
			}
			out.WriteString(strconv.FormatInt(value, 10))
			if !repository {
				out.WriteByte(',')
			}
		}
	}
	for _, block := range blocks {
		out.WriteString(start)
		out.WriteString(block.Align)
		out.WriteString(separator)
		out.WriteString(block.LineSpacing)
		out.WriteString(separator)
		out.WriteString(block.ListType)
		out.WriteString(separator)
		if repository {
			out.WriteString(block.Unit)
		}
		numbers(block.StartIndent, block.EndIndent, block.TextIndent,
			block.SpaceBefore, block.SpaceAfter, block.SpaceBetween, block.LineHeight)
		if block.Numbering != nil {
			if repository {
				out.WriteString(separator)
			}
			out.WriteString(block.Numbering.Type)
			out.WriteString(separator)
			out.WriteString(block.Numbering.CountMode)
			if !repository {
				out.WriteString(separator)
			}
			numbers(block.Numbering.Value, block.Numbering.Counter, block.Numbering.Level)
		}
		out.WriteString(end)
	}
	return out.String()
}

// RunsSignature retains the repository run identity key, with presentation
// members for composition and only wording/reference members for authored boxes.
func RunsSignature(runs []TextRun, presentation bool) string {
	var key strings.Builder
	for _, run := range runs {
		key.WriteByte(0)
		key.WriteString(run.Kind)
		key.WriteByte(1)
		key.WriteString(run.Text)
		if run.Variable != nil {
			key.WriteByte(1)
			key.WriteString(run.Variable.Name)
			key.WriteByte(1)
			key.WriteString(strconv.FormatInt(run.Variable.OI, 10))
		}
		if !presentation {
			continue
		}
		if run.Font != nil {
			key.WriteByte(1)
			key.WriteString(run.Font.Family)
			key.WriteByte(1)
			key.WriteString(run.Font.PointSizePT)
			key.WriteByte(1)
			key.WriteString(run.Font.Style)
			key.WriteByte(1)
			key.WriteString(run.Font.Decoration)
			key.WriteByte(1)
			key.WriteString(strconv.FormatInt(run.Font.Weight, 10))
			key.WriteByte(1)
			key.WriteString(run.Font.Ref.Name)
			key.WriteByte(1)
			key.WriteString(strconv.FormatInt(run.Font.Ref.OI, 10))
		}
		if run.Color != nil {
			key.WriteByte(1)
			key.WriteString(run.Color.Kind)
			if run.Color.NamedColor != nil {
				key.WriteByte(1)
				key.WriteString(run.Color.NamedColor.Name)
				key.WriteByte(1)
				key.WriteString(strconv.FormatInt(run.Color.NamedColor.OI, 10))
			}
			if run.Color.RGB != nil {
				for _, channel := range [...]int64{run.Color.RGB.Red, run.Color.RGB.Green, run.Color.RGB.Blue} {
					key.WriteByte(1)
					key.WriteString(strconv.FormatInt(channel, 10))
				}
			}
			if run.Color.CMYK != nil {
				for _, channel := range [...]int64{
					run.Color.CMYK.Cyan, run.Color.CMYK.Magenta, run.Color.CMYK.Yellow, run.Color.CMYK.Black,
				} {
					key.WriteByte(1)
					key.WriteString(strconv.FormatInt(channel, 10))
				}
			}
		}
	}
	return key.String()
}
