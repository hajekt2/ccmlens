package exstream

import (
	"context"
	"fmt"
	"slices"
	"strconv"
)

func (s Store) componentContentDecode(ctx context.Context, oi, version, ownerTN int64, componentTypes []int64, contentContext componentContentContext) (*ContentPayloadOwnerDecode, error) {
	if len(componentTypes) == 0 {
		return nil, nil
	}
	rows, _, err := s.readModel.ComponentRows(ctx, "COMPONENT", []contentOwnerVersion{{OI: oi, Version: version, TN: ownerTN}}, componentTypes, false, true)
	if err != nil {
		return nil, err
	}

	decoder := NewContentPayloadDecoder()
	result := &ContentPayloadOwnerDecode{}
	statusCounts := map[string]int{}
	for _, row := range rows {
		item := OwnedContentPayloadDecode{OwnerOI: row.Owner.OI, OwnerVersion: row.Owner.Version, OwnerTN: row.Owner.TN, LanguageOI: row.LanguageOI, Seq: row.Seq}
		payload := row.Content

		item.OwnerTable = "COMPONENT"
		item.ComponentType = row.ComponentType
		item.PayloadBytes = int64(len(payload))
		item.ContentPayloadDecodeResult = decoder.DecodeComponent(parseInt(row.ComponentType), payload)
		if item.Status == "decoded" {
			item.ComponentTypeLabel, item.DXFElement, item.DXFReference, _ = componentIdentityForContext(contentContext, item.ComponentType)
		}
		statusCounts[item.Status]++
		result.Payloads = append(result.Payloads, item)
	}
	if err := s.enrichDecodedContentFonts(ctx, result.Payloads); err != nil {
		return nil, err
	}
	if err := s.enrichDecodedContentRules(ctx, oi, version, ownerTN, result.Payloads); err != nil {
		return nil, err
	}
	if len(result.Payloads) == 0 {
		return nil, nil
	}
	switch {
	case statusCounts["decoded"] == len(result.Payloads):
		result.Status = "decoded"
	case statusCounts["decoded"] > 0:
		result.Status = "partial"
	case statusCounts["unknown"] > 0:
		result.Status = "unknown"
	default:
		result.Status = "unavailable"
	}
	return result, nil
}

func (s Store) enrichDecodedContentFonts(ctx context.Context, payloads []OwnedContentPayloadDecode) error {
	fontOIs := map[int64]struct{}{}
	for payloadIndex := range payloads {
		for _, run := range decodedContentFontRuns(&payloads[payloadIndex].ContentPayloadDecodeResult) {
			if run.FontOI > 0 {
				fontOIs[run.FontOI] = struct{}{}
			}
		}
		if text := payloads[payloadIndex].TextComponent; text != nil {
			for _, fontRef := range reportedSlice(text.FontPalette) {
				if fontRef.FontOI > 0 {
					fontOIs[fontRef.FontOI] = struct{}{}
				}
			}
		}
	}
	if len(fontOIs) == 0 {
		return nil
	}

	ois := make([]int64, 0, len(fontOIs))
	for oi := range fontOIs {
		ois = append(ois, oi)
	}
	fonts, err := s.ResolveContentFonts(ctx, ois)
	if err != nil {
		return err
	}
	for payloadIndex := range payloads {
		for _, run := range decodedContentFontRuns(&payloads[payloadIndex].ContentPayloadDecodeResult) {
			run.Font = fonts[run.FontOI]
		}
		if text := payloads[payloadIndex].TextComponent; text != nil {
			for fontIndex := range reportedSlice(text.FontPalette) {
				reportedSlice(text.FontPalette)[fontIndex].Font = fonts[reportedSlice(text.FontPalette)[fontIndex].FontOI]
			}
		}
	}
	return nil
}

// ResolveContentFonts projects shared FONT run facts from bounded model reads
// into the family, size, style, weight and
// decoration a text run publishes.
//
// It is exported and separate from its first caller because a run's font is
// resolved on two paths: the per-owner content decode and the application
// snapshot behind `app state`. A path that did not resolve it would declare
// every font member of every run unread while the rows sit in the database.
// One reader for both keeps the two paths alike.
//
// An OI whose row is absent, or whose row is missing any of the members a font
// is made of, is left out of the result rather than filled with a default. The
// caller declares that run's font unresolved, which is true, where a guessed
// Arial 10pt would not be.
func (s Store) ResolveContentFonts(ctx context.Context, ois []int64) (map[int64]*DecodedContentFont, error) {
	fonts := map[int64]*DecodedContentFont{}
	if len(ois) == 0 {
		return fonts, nil
	}
	if s.readModel == nil {
		return fonts, fmt.Errorf("content fonts require the shared read model")
	}
	facts, _, err := s.readModel.FontRunSettings(ctx, ois)
	if err != nil {
		return fonts, err
	}
	for _, font := range facts {
		if !font.Complete {
			continue
		}
		decoration := "none"
		switch {
		case font.Underline && font.StrikeThru:
			decoration = "underline line-through"
		case font.Underline:
			decoration = "underline"
		case font.StrikeThru:
			decoration = "line-through"
		}
		fontStyle := "normal"
		if font.Italic {
			fontStyle = "italic"
		}
		fontWeight := int64(400)
		if font.Bold {
			fontWeight = 700
		}
		fonts[font.OI] = &DecodedContentFont{
			OI:             font.OI,
			Family:         font.Family,
			PointSizePT:    fmt.Sprintf("%d.%02dpt", font.PointSizeTenths/10, (font.PointSizeTenths%10)*10),
			FontStyle:      fontStyle,
			FontWeight:     fontWeight,
			TextDecoration: decoration,
		}
	}
	return fonts, nil
}

func decodedContentFontRuns(result *ContentPayloadDecodeResult) []*DecodedContentTextRun {
	var runs []*DecodedContentTextRun
	eachDecodedContentText(result, func(values []DecodedContentTextRun, _ int64) {
		for index := range values {
			if values[index].FontOI > 0 {
				runs = append(runs, &values[index])
			}
		}
	})
	return runs
}

// contentGroupMember stands for the texts of a component group, which no rule
// list has been seen to number.
const contentGroupMember = -1

// eachDecodedContentText visits the runs of every text a payload holds. cell is
// the stream ordinal of the table cell the text belongs to, zero for the text of
// the component itself, or contentGroupMember.
func eachDecodedContentText(result *ContentPayloadDecodeResult, visit func(runs []DecodedContentTextRun, cell int64)) {
	visit(reportedSlice(result.TextRuns), 0)
	if result.TextComponent != nil {
		visit(result.TextComponent.BodyRuns, 0)
	}
	for memberIndex := range result.Members {
		if result.Members[memberIndex].TextComponent != nil {
			visit(result.Members[memberIndex].TextComponent.BodyRuns, contentGroupMember)
		}
	}
	if result.Table.Value != nil {
		for _, cell := range reportedSlice(result.Table.Value.Cells) {
			visit(cell.BodyRuns, cell.StreamOrdinal)
		}
	}
}

// The rule list of a component numbers the rules of its text from 1. A table has
// one text for each cell: the rules of a cell start at a base of their own, and
// the positions below the first base belong to the rows and columns.
const (
	contentCellRuleBase = 100000
	contentCellRuleStep = 1000
)

// contentRuleSeq is the SEQ_NUM the rule list of a component gives the rule at a
// zero-based index of one of its texts. It is zero for a group member, whose
// numbering is not established, and when a cell's index would reach the numbers
// of the next cell.
func contentRuleSeq(cell int64, index int) int64 {
	seq := int64(index) + 1
	if cell == 0 {
		return seq
	}
	if cell < 0 || seq > contentCellRuleStep {
		return 0
	}
	return contentCellRuleBase + contentCellRuleStep*(cell-1) + seq
}

// enrichDecodedContentRules names the current rule of every run that has one.
//
// CONTENT keeps the OI a rule had when the text was saved. The component's own
// rule list holds one row for each of those places, and its RULE_OI is the rule
// the text uses today. The list is the one MANYRULE_OI names, and a describe
// command has already read both for its components, so this reads the cache.
func (s Store) enrichDecodedContentRules(ctx context.Context, oi, version, ownerTN int64, payloads []OwnedContentPayloadDecode) error {
	ruled := false
	for index := range payloads {
		eachDecodedContentText(&payloads[index].ContentPayloadDecodeResult, func(runs []DecodedContentTextRun, _ int64) {
			ruled = ruled || slices.ContainsFunc(runs, func(run DecodedContentTextRun) bool { return run.RuleIndex != nil })
		})
	}
	if !ruled {
		return nil
	}
	refs, err := s.componentRefsForOwnerVersion(ctx, oi, version, strconv.FormatInt(ownerTN, 10))
	if err != nil {
		return err
	}
	if _, err := s.componentContentRuleFindings(ctx, refs); err != nil {
		return err
	}
	type place struct{ language, seq int64 }
	lists := make(map[place]int64, len(refs))
	for _, ref := range refs {
		lists[place{parseInt(ref.LanguageOI), ref.Seq}] = parseInt(ref.ManyRuleOI)
	}
	for index := range payloads {
		payload := &payloads[index]
		current := map[int64]int64{}
		for _, row := range s.cache.componentContentRules[oi][lists[place{payload.LanguageOI, payload.Seq}]] {
			current[row.RelationSeq] = row.OI
		}
		eachDecodedContentText(&payload.ContentPayloadDecodeResult, func(runs []DecodedContentTextRun, cell int64) {
			for run := range runs {
				if rule := runs[run].RuleIndex; rule != nil {
					runs[run].CurrentRuleOI = current[contentRuleSeq(cell, *rule)]
				}
			}
		})
	}
	return nil
}

// libraryComponentContentDecode selects only component families whose payload
// formats this package reads. Other nested component types
// remain represented by LibraryObject.Components' content byte counts.
func (s Store) libraryComponentContentDecode(ctx context.Context, oi, version int64) (*ContentPayloadOwnerDecode, error) {
	return s.componentContentDecode(ctx, oi, version, 87, []int64{5, 6, 13, 14, 19, 37, 38, 39, 40}, componentContentContextLibraryComponent)
}
