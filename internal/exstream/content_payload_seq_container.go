package exstream

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

func init() {
	registerSequentialAdapter(43, adaptContainer)
}

const containerSequentialStopReason = "the implemented container classes did not consume the payload exactly"

// decodeComponentContainerPayload is the format-and-reason-only entry point.
// The sequential adapter performs every payload read from the one
// ReadComponent result decodeSequentialComponent already holds.
func decodeComponentContainerPayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48"
	result.Reason = containerSequentialStopReason
	return result
}

// adaptContainer maps the container stream's derived records - container,
// grid container, layout structure, logical cell, contained ref, contained
// object properties and object ref - onto the existing container result.
func adaptContainer(got payload.Component, a *sequentialDecode) {
	if got.Container == nil {
		return
	}

	adaptComponentRect(got.Header, a)
	if a.result.Rect.Status != "decoded" || a.result.Rect.Value == nil {
		reason := a.result.Rect.Reason
		if reason == "" {
			reason = "container rectangle is not structurally valid"
		}
		a.ownContainer(nil, reason)
		return
	}

	container, reason := decodedSequentialContainer(*got.Container)
	if reason != "" {
		a.ownContainer(nil, reason)
		return
	}
	a.ownContainer(container, "")
	a.result.Appearance = a.ownComponentAppearance(got.Header)
	if a.result.Encoding == "" {
		a.result.Encoding = "utf-16le"
	}
}

// ownContainer takes the complete family contract in one operation.
//
// The value, its status and reason, and the top-level family verdict describe
// one decode outcome. Keeping them together prevents a semantic failure from
// leaving a stale container or a decoded top-level status behind.
func (a *sequentialDecode) ownContainer(value *DecodedContentContainer, stop string) {
	status, reason := decodedStatus(stop)
	if value == nil {
		a.result.Container = ReportedUnknown[DecodedContentContainer](reason)
	} else {
		a.result.Container = ReportedDecoded(*value)
	}
	a.result.Status = status
	a.result.Reason = reason
	if status == "decoded" {
		a.result.RejectionReason = ""
	} else {
		a.result.RejectionReason = classifyContentDecodeRejection(reason)
	}
}

func decodedSequentialContainer(read payload.ContainerRecord) (*DecodedContentContainer, string) {
	if err := read.Validate(); err != nil {
		return nil, err.Error()
	}
	for _, field := range []struct {
		name    string
		value   int32
		present bool
	}{
		{"top-container", read.TopContainer, read.HasTopContainer},
		{"has-max-width", read.MaxWidthEnabled, read.HasMaxWidthEnabled},
		{"has-min-width", read.MinWidthEnabled, read.HasMinWidthEnabled},
		{"has-percent-width", read.PercentWidthEnabled, read.HasPercentWidth},
		{"stretch-to-children", read.StretchToChildren, read.HasStretchToChildren},
		{"auto-resize-columns", read.AutoResizeColumns, read.HasAutoResizeColumns},
		{"auto-resize-rows", read.AutoResizeRows, read.HasAutoResizeRows},
	} {
		if field.present && field.value != 0 && field.value != 1 {
			return nil, field.name + " is not a Boolean"
		}
	}
	if read.HasContainerClip && read.ContainerClip != 0 && read.ContainerClip != 1 {
		return nil, "container-clip is not a recognized enum"
	}
	if read.HasGridPresent && read.GridPresent != 0 && read.GridPresent != 1 {
		return nil, "container grid presence is not a Boolean"
	}
	var grid *DecodedContentGrid
	var refs []DecodedContentContainedItem
	if read.ContainerType != 0 {
		var reason string
		grid, reason = mappedSequentialGrid(*read.Grid)
		if reason != "" {
			return nil, reason
		}
		refs, reason = decodedSequentialContainedItems(read.Children)
		if reason != "" {
			return nil, reason
		}
	}
	numTiles := int64(read.NumTiles)
	decoded := &DecodedContentContainer{
		ContainerType:     map[int32]string{0: "vertical-span", 4: "grid-layout"}[read.ContainerType],
		NumTiles:          &numTiles,
		Grid:              grid,
		ContainedItems:    refs,
		ContainerClip:     containerClipLabel(read.ContainerClip),
		ContainerLabelOI:  optionalContainerOI(read.LabelOI, read.HasLabelOI),
		TopContainer:      optionalContainerBool(read.TopContainer, read.HasTopContainer),
		HasMaxWidth:       optionalContainerBool(read.MaxWidthEnabled, read.HasMaxWidthEnabled),
		HasMinWidth:       optionalContainerBool(read.MinWidthEnabled, read.HasMinWidthEnabled),
		HasPercentWidth:   optionalContainerBool(read.PercentWidthEnabled, read.HasPercentWidth),
		MaxWidth:          optionalContainerInt64(read.MaxWidth, read.HasMaxWidth),
		MinWidth:          optionalContainerInt64(read.MinWidth, read.HasMinWidth),
		PercentWidth:      optionalContainerInt64(read.PercentWidth, read.HasPercentWidthValue),
		Width:             optionalContainerInt64(read.Width, read.HasWidth),
		Height:            optionalContainerInt64(read.Height, read.HasHeight),
		StretchToChildren: optionalContainerBool(read.StretchToChildren, read.HasStretchToChildren),
		IsResponsive:      optionalResponsive(read.IsResponsive, read.HasIsResponsive),
		AutoResizeColumns: optionalContainerBool(read.AutoResizeColumns, read.HasAutoResizeColumns),
		AutoResizeRows:    optionalContainerBool(read.AutoResizeRows, read.HasAutoResizeRows),
		PaddingTile:       optionalContainerInt64(read.PaddingTile, read.HasPaddingTile),
		PaddingLeft:       optionalContainerInt64(read.PaddingLeft, read.HasPaddingLeft),
		PaddingRight:      optionalContainerInt64(read.PaddingRight, read.HasPaddingRight),
		PaddingTop:        optionalContainerInt64(read.PaddingTop, read.HasPaddingTop),
		PaddingBottom:     optionalContainerInt64(read.PaddingBottom, read.HasPaddingBottom),
		PaddingElement:    optionalContainerInt64(read.PaddingElement, read.HasPaddingElement),
	}
	return decoded, ""
}

func containerClipLabel(value int32) string {
	switch value {
	case 0:
		return "ignore-clipping"
	case 1:
		return "clip-to-width"
	default:
		return ""
	}
}

func mappedSequentialGrid(read payload.Grid) (*DecodedContentGrid, string) {
	cells := make([]DecodedContentLogicalCell, len(read.Cells))
	for i, entry := range read.Cells {
		cell := entry.Cell
		alignment, ok := containerCellAlignment(cell.Alignment)
		if !ok {
			return nil, "logical-cell alignment is not recognized"
		}
		var brushColor *DecodedContentColor
		if cell.HasBrushProperties {
			color, ok := decodedPayloadColor(cell.BrushFillColor)
			if !ok {
				return nil, "logical-cell brush color selector is not recognized"
			}
			if cell.Brush == 1 {
				brushColor = &color
			}
		}

		cells[i] = DecodedContentLogicalCell{
			ID:             int64(entry.ID),
			ChildIndex:     int64(cell.ChildIndex),
			HSpan:          int64(cell.HorizontalSpan),
			VSpan:          int64(cell.VerticalSpan),
			StartColumn:    int64(cell.StartColumn),
			StartRow:       int64(cell.StartRow),
			PaddingTop:     int64(cell.PaddingTop),
			PaddingRight:   int64(cell.PaddingRight),
			PaddingBottom:  int64(cell.PaddingBottom),
			PaddingLeft:    int64(cell.PaddingLeft),
			Alignment:      alignment,
			Brush:          cell.Brush == 1,
			BrushFillColor: brushColor,
			CellHide:       optionalContainerBoolValue(cell.HideOnSmallScreens > 0, cell.HasVisibility),
			Width:          int64(cell.Width),
			Height:         int64(cell.Height),
			Unit:           "lu",
			Raw:            mappedLogicalCellRaw(cell.RawWords),
		}
	}
	return &DecodedContentGrid{
		Columns: int64(read.Columns),
		Rows:    int64(read.Rows),
		Cells:   cells,
	}, ""
}

func mappedLogicalCellRaw(words []payload.LogicalCellRawWord) *DecodedContentRaw {
	if len(words) == 0 {
		return nil
	}
	result := make([]DecodedContentRawWord, len(words))
	for i, word := range words {
		result[i] = DecodedContentRawWord{
			Label: fmt.Sprintf("field %d", i+1),
			Value: int64(word.Value),
		}
	}
	return &DecodedContentRaw{Words: result}
}

func decodedSequentialContainedItems(read []payload.ContainedItem) ([]DecodedContentContainedItem, string) {
	if len(read) == 0 {
		return nil, ""
	}
	refs := make([]DecodedContentContainedItem, len(read))
	for i, ref := range read {
		if err := ref.Validate(); err != nil {
			return nil, err.Error()
		}
		decoded := DecodedContentContainedItem{
			X:              int64(ref.Props.X),
			Y:              int64(ref.Props.Y),
			AttachedObject: optionalContainerBool(ref.AttachedObject, true),
		}
		if ref.AttachedObject == 1 {
			decoded.OI = int64(uint32(ref.ObjectOI))
			decoded.PageOI = int64(ref.PageOI)
		}
		if ref.Props.HasSizeProperties {
			decoded.FixedWidth = optionalContainerBool(ref.Props.FixedWidth, true)
			decoded.FixedHeight = optionalContainerBool(ref.Props.FixedHeight, true)
			decoded.PercentWidth = optionalContainerInt64(ref.Props.PercentWidth, true)
			decoded.PercentHeight = optionalContainerInt64(ref.Props.PercentHeight, true)
		}
		if ref.Props.HasWidthBounds {
			decoded.HasMinWidth = optionalContainerBool(ref.Props.HasMinWidth, true)
			decoded.HasMaxWidth = optionalContainerBool(ref.Props.HasMaxWidth, true)
			decoded.MinWidth = optionalContainerInt64(ref.Props.MinWidth, true)
			decoded.MaxWidth = optionalContainerInt64(ref.Props.MaxWidth, true)
		}
		if ref.Props.HasZIndexProperties {
			decoded.HasZIndex = optionalContainerBool(ref.Props.HasZIndex, true)
			decoded.ZIndex = optionalContainerInt64(ref.Props.ZIndex, true)
		}
		refs[i] = decoded
	}
	return refs, ""
}

func optionalContainerBool(value int32, present bool) *bool {
	if !present {
		return nil
	}
	return optionalContainerBoolValue(value == 1, true)
}

func optionalContainerBoolValue(value, present bool) *bool {
	if !present {
		return nil
	}
	decoded := value
	return &decoded
}

func optionalContainerInt64(value int32, present bool) *int64 {
	if !present {
		return nil
	}
	decoded := int64(value)
	return &decoded
}

func optionalContainerOI(value int32, present bool) *int64 {
	if !present {
		return nil
	}
	decoded := int64(uint32(value))
	return &decoded
}

func optionalResponsive(value int32, present bool) *bool {
	if !present {
		return nil
	}
	decoded := value > 0
	return &decoded
}

func containerCellAlignment(value int32) (string, bool) {
	alignments := [...]string{
		"top-left",
		"top-center",
		"top-right",
		"middle-left",
		"middle-center",
		"middle-right",
		"bottom-left",
		"bottom-center",
		"bottom-right",
	}
	if value < 0 || int(value) >= len(alignments) {
		return "", false
	}
	return alignments[value], true
}
