package statehtml

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/reviewhtml"
)

// Wording, rendered to be read.
//
// The runs of a text box are the sentences a document recipient reads, and this page
// exists to show them, so they render as flowing text: literal runs as their
// characters, variable runs as the reference itself, linked to the variable's
// pane, because the reference is the fact and the designer's sample value is
// not part of this contract at all.
//
// The rendering is styled to be readable, not to prove composition. A run's
// own weight, slant, and decoration are applied, because bold in a sentence is
// meaning; its family, size, and colour are stated in the row's tooltip rather
// than drawn, because half-simulating a layout produces a page that looks like
// the letter and is not the letter. The paragraph formatting the contract
// carries in blocks is a table beside the flow, folded - blocks and runs are
// parallel lists within a box, so the contract itself does not say which block
// formats which sentence, and this page does not guess.

// writeWording renders one text stream - text or composed_text - as one block
// per text box.
func (p *page) writeWording(field string, boxes []designstate.TextBox) {
	if len(boxes) == 0 {
		return
	}
	runs := 0
	for _, box := range boxes {
		runs += len(box.Runs)
	}
	p.Raw("<div class=\"change wording\"><div class=\"change-head\"><code class=\"field\">" + p.Esc(field) + "</code> " +
		"<span class=\"change-summary\">" + p.Esc(reviewhtml.Pluralize(len(boxes), "text box", "text boxes")) +
		", " + p.Esc(reviewhtml.Pluralize(runs, "run", "runs")) + "</span></div>\n")
	for _, box := range boxes {
		p.Raw("<div class=\"textbox\">\n")
		if len(boxes) > 1 {
			p.Raw("<p class=\"boxlabel\">box " + strconv.FormatInt(box.Order, 10) + "</p>\n")
		}
		if len(box.Runs) > 0 {
			p.Raw("<p class=\"flow\">")
			for _, run := range box.Runs {
				p.writeRun(run)
			}
			p.Raw("</p>\n")
		}
		p.writeBlocks(box.Blocks)
		p.Raw("</div>\n")
	}
	p.Raw("</div>\n")
}

// writeRun renders one run: a literal as its text, a variable as its name in a
// reference chip, linked when the variable has a pane on this page.
func (p *page) writeRun(run designstate.TextRun) { p.Raw(p.runHTML(run)) }

// runHTML is one run as markup, shared by the wording block and the reading
// view, so a sentence reads the same in both.
func (p *page) runHTML(run designstate.TextRun) string {
	classes := runClasses(run)
	title := runTitle(run)
	if run.Kind == designstate.RunVariable {
		name := ""
		if run.Variable != nil {
			name = displayName(designstate.Identity{ObjectType: run.Variable.ObjectType, Name: run.Variable.Name, OI: run.Variable.OI})
			if id, ok := p.paneFor(designstate.Identity{ObjectType: run.Variable.ObjectType, Name: run.Variable.Name, OI: run.Variable.OI}); ok {
				return "<a class=\"run var" + classes + "\" href=\"#" + id + "\" title=\"" + p.Esc(title) + "\">" + p.Esc(name) + "</a>"
			}
		}
		return "<span class=\"run var" + classes + "\" title=\"" + p.Esc(title) + "\">" + p.Esc(name) + "</span>"
	}
	return "<span class=\"run" + classes + "\" title=\"" + p.Esc(title) + "\">" + p.Esc(run.Text) + "</span>"
}

// runClasses maps the emphasis a run carries onto the page's own: weight,
// slant, and the two decorations. Family, size, and colour deliberately stay
// in the tooltip.
func runClasses(run designstate.TextRun) string {
	if run.Font == nil {
		return ""
	}
	classes := ""
	if run.Font.Weight >= 600 {
		classes += " b"
	}
	if strings.Contains(strings.ToLower(run.Font.Style), "italic") || strings.Contains(strings.ToLower(run.Font.Style), "oblique") {
		classes += " i"
	}
	decoration := strings.ToLower(run.Font.Decoration)
	if strings.Contains(decoration, "underline") {
		classes += " u"
	}
	if strings.Contains(decoration, "strike") || strings.Contains(decoration, "line-through") {
		classes += " s"
	}
	return classes
}

// runTitle is the hover: the resolved font and colour, stated rather than
// drawn.
func runTitle(run designstate.TextRun) string {
	var parts []string
	if run.Kind == designstate.RunVariable {
		parts = append(parts, "variable reference")
	}
	if font := run.Font; font != nil {
		fontText := font.Family
		if font.PointSizePT != "" {
			fontText = strings.TrimSpace(fontText + " " + font.PointSizePT)
		}
		if font.Style != "" && font.Style != "normal" {
			fontText += " " + font.Style
		}
		if font.Weight != 0 && font.Weight != 400 {
			fontText += " weight " + strconv.FormatInt(font.Weight, 10)
		}
		if font.Decoration != "" && font.Decoration != "none" {
			fontText += " " + font.Decoration
		}
		if fontText == "" {
			fontText = displayName(designstate.Identity{ObjectType: font.Ref.ObjectType, Name: font.Ref.Name, OI: font.Ref.OI})
		}
		parts = append(parts, fontText)
	}
	if color := colorText(run.Color); color != "" {
		parts = append(parts, color)
	}
	return strings.Join(parts, " · ")
}

func colorText(color *designstate.Color) string {
	if color == nil {
		return ""
	}
	switch color.Kind {
	case designstate.ColorRGB:
		if color.RGB == nil {
			return "rgb"
		}
		return "rgb(" + strconv.FormatInt(color.RGB.Red, 10) + "," + strconv.FormatInt(color.RGB.Green, 10) + "," +
			strconv.FormatInt(color.RGB.Blue, 10) + ")"
	case designstate.ColorCMYK:
		if color.CMYK == nil {
			return "cmyk"
		}
		return "cmyk(" + strconv.FormatInt(color.CMYK.Cyan, 10) + "," + strconv.FormatInt(color.CMYK.Magenta, 10) + "," +
			strconv.FormatInt(color.CMYK.Yellow, 10) + "," + strconv.FormatInt(color.CMYK.Black, 10) + ")"
	case designstate.ColorNamed:
		if color.NamedColor != nil && color.NamedColor.Name != "" {
			return "named colour " + color.NamedColor.Name
		}
		return "named colour"
	default:
		return string(color.Kind)
	}
}

// writeBlocks is the paragraph formatting the box carries, folded beside the
// flow: alignment, indents, spacing, and list state, in the layout units the
// contract normalized both sources to.
func (p *page) writeBlocks(blocks []designstate.ParagraphBlock) {
	if len(blocks) == 0 {
		return
	}
	p.Raw("<details class=\"blocks\"><summary>paragraph formatting (" +
		p.Esc(reviewhtml.Pluralize(len(blocks), "block", "blocks")) + ", " + designstate.LayoutUnit + ")</summary>\n")
	p.Raw("<table>\n<thead><tr><th>#</th><th>Align</th><th>Indents</th><th>Space</th><th>Line</th><th>List</th></tr></thead>\n<tbody>\n")
	for index, block := range blocks {
		indents := formatInts(block.StartIndent, block.EndIndent, block.TextIndent)
		space := formatInts(block.SpaceBefore, block.SpaceAfter, block.SpaceBetween)
		line := block.LineSpacing
		if block.LineHeight != 0 {
			line += " " + strconv.FormatInt(block.LineHeight, 10)
		}
		list := block.ListType
		if block.Numbering != nil {
			list += " level " + strconv.FormatInt(block.Numbering.Level, 10)
			if block.Numbering.Type != "" {
				list += " " + block.Numbering.Type
			}
		}
		p.WriteRow([]string{strconv.Itoa(index + 1), block.Align, indents, space, line, list})
	}
	p.Raw("</tbody>\n</table>\n</details>\n")
}

func formatInts(values ...int64) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.FormatInt(value, 10))
	}
	return strings.Join(parts, "/")
}
