package exstream

import (
	"context"
	"fmt"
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
	appendRuns := func(values []DecodedContentTextRun) {
		for index := range values {
			if values[index].FontOI > 0 {
				runs = append(runs, &values[index])
			}
		}
	}
	appendRuns(reportedSlice(result.TextRuns))
	if result.TextComponent != nil {
		appendRuns(result.TextComponent.BodyRuns)
	}
	for memberIndex := range result.Members {
		if result.Members[memberIndex].TextComponent != nil {
			appendRuns(result.Members[memberIndex].TextComponent.BodyRuns)
		}
	}
	if result.Table.Value != nil {
		for cellIndex := range reportedSlice(result.Table.Value.Cells) {
			appendRuns(reportedSlice(result.Table.Value.Cells)[cellIndex].BodyRuns)
		}
	}
	return runs
}

// libraryComponentContentDecode selects only component families whose payload
// formats this package reads. Other nested component types
// remain represented by LibraryObject.Components' content byte counts.
func (s Store) libraryComponentContentDecode(ctx context.Context, oi, version int64) (*ContentPayloadOwnerDecode, error) {
	return s.componentContentDecode(ctx, oi, version, 87, []int64{5, 6, 13, 14, 19, 37, 38, 39, 40}, componentContentContextLibraryComponent)
}
