package exstream

import (
	"github.com/hajekt2/ccmlens/internal/payload"
)

func init() {
	registerSequentialAdapter(8, adaptTextFrame)
}

// The text-frame family's adapter, COMPTYPE 8.
//
// A text frame's derived record is 24 bytes: the version, the template
// identifier, the message type, the maximum message count, the space-use code,
// and the terminator. That is the whole of the frame's settings record,
// reached by counting rather than by matching its first and last words.
//
// The layout block is the more interesting half. Thirteen of its fourteen fields
// come from the base record. The template message type is not stored in
// CONTENT: the derived CONTENT record begins at a later member. It therefore
// remains absent.

// adaptTextFrame maps a text frame's sequential read onto the decode result.
func adaptTextFrame(got payload.Component, a *sequentialDecode) {
	if got.TextFrame == nil {
		return
	}
	h := got.Header
	frame := &DecodedContentTextFrame{}
	adaptDecodedComponent(got, a)

	a.ownString(&frame.Name, h.ReferenceName, h.HasReferenceName)
	a.ownInt64(&frame.RefID, int64(h.RefID), h.BaseComplete)
	a.ownAppearance(textFrameAppearanceFields(frame), appearanceFromHeader(h))
	adaptComponentRect(h, a)
	adaptTextFrameSettings(*got.TextFrame, a, frame)
	adaptTextFrameLayout(h, a, frame)
	a.result.TextFrame = ReportedDecoded(*frame)
}

// frameSpaceUseSameMessageType is the one space-use code the reader carries.
// The label is the repository enum's and the DXF DTD's for that code.
const frameSpaceUseSameMessageType int32 = 1

// adaptTextFrameSettings owns the message-space settings.
func adaptTextFrameSettings(f payload.TextFrameRecord, a *sequentialDecode, frame *DecodedContentTextFrame) {
	frame.SettingsStatus = "decoded"
	frame.SettingsReason = ""
	a.ownOptionalInt64(&frame.TemplateOI, int64(f.Field1), true)
	a.ownInt64(&frame.MessageTypeOI, int64(f.Field2), true)
	a.ownInt64(&frame.MaximumMessages, int64(f.Field3), true)
	if f.HasSpaceUse && f.SpaceUse == frameSpaceUseSameMessageType {
		a.ownString(&frame.FrameSpaceUse, "samemsgtype", true)
	}
}

// adaptTextFrameLayout owns the twelve layout fields the base record names.
//
// Each is the member's own word rather than an inference from an all-zero
// envelope, so a frame that carries an unusual value reports it instead of being
// refused. The five enums are labelled only for codes with an established label;
// any other code leaves that field out rather than inventing a name for it.
func adaptTextFrameLayout(h payload.DrawingObjectHeader, a *sequentialDecode, frame *DecodedContentTextFrame) {
	frame.LayoutStatus = "partial"
	frame.LayoutReason = "thirteen of the fourteen layout fields are read from their own stored members; " +
		"oi-template-message-type is not stored in CONTENT"

	a.ownBool(&frame.FlipHorizontal, h.FlipH == 1, h.FlipH == 0 || h.FlipH == 1)
	a.ownBool(&frame.FlipVertical, h.FlipV == 1, h.FlipV == 0 || h.FlipV == 1)
	a.ownBool(&frame.HorizontalAutoSize,
		h.HAutoSize == 1, h.HAutoSize == 0 || h.HAutoSize == 1)

	a.ownBool(&frame.VerticalAutoSize,
		h.VAutoSize == 1, h.VAutoSize == 0 || h.VAutoSize == 1)

	if h.HasSplitAllowed {
		value := h.SplitAllowed != -123 && h.SplitAllowed != 0
		frame.SplitAllowed = &value
	}
	a.ownBool(&frame.AvailableObjectsListed,
		h.AvailableObjectsListed == 1, h.AvailableObjectsListed == 0 || h.AvailableObjectsListed == 1)

	a.ownOptionalInt64(&frame.DesignVariableIndex, int64(h.DesignVariableIndex), true)
	a.ownOptionalInt64(&frame.EmbedInfo, int64(h.EmbedInfo), h.HasEmbedInfo)

	a.ownString(&frame.Shadow, componentEnumLabel(h.Shadow, "none"), true)
	a.ownString(&frame.FlowAround, componentEnumLabel(h.FlowAround, "no"), true)
	a.ownString(&frame.FlowBreak, flowBreakLabel(h.FlowBreak), true)
	a.ownString(&frame.DelayComposition,
		delayCompLabel(h.DelayComp), h.HasDelayComp)

	a.ownString(&frame.RelativePositionIgnored,
		ignoreRelativeLabel(h.RelativePositionIgnored), h.HasRelativePositionIgnored)

}

// componentEnumLabel labels code zero, the one code of these three members with
// an established label.
//
// That is a mapping for one code and no more, so any other code gets no
// label rather than this one: the field goes missing, which is what "this
// decoder does not know" looks like in a contract where every one of them is
// omitempty.
//
// The mapping is deliberately not "zero means default". The ignore-relative
// member below is the counter-example - its default is stored as one - so a
// member's zero cannot be assumed to be its default.
func componentEnumLabel(code int32, zero string) string {
	if code == 0 {
		return zero
	}
	return ""
}

// flowBreakLabel maps the serialized flow-break enum. The three serialized
// values are auto, always, and notfirst. Any other code remains unknown.
func flowBreakLabel(code int32) string {
	switch code {
	case 0:
		return "auto"
	case 1:
		return "always"
	case 2:
		return "notfirst"
	default:
		return ""
	}
}

// delayCompLabel maps the serialized delay-completion enum. Values 0 through 4
// are established; any other code remains unknown rather than being treated as
// a default.
func delayCompLabel(code int32) string {
	switch code {
	case 0:
		return "none"
	case 1:
		return "end-of-customer"
	case 2:
		return "end-of-section-doc"
	case 3:
		return "post-sort"
	case 4:
		return "late-erase"
	default:
		return ""
	}
}

// ignoreRelativeLabel labels the ignore-relative flag. Shapes with
// ignore-relative off carry zero here and the rest carry one. No bit in the
// fixed header classifies them, because the member is stored after the
// reference name and the name moves.
func ignoreRelativeLabel(code int32) string {
	switch code {
	case 0:
		return "no"
	case 1:
		return "ignore"
	default:
		return ""
	}
}

func textFrameAppearanceFields(frame *DecodedContentTextFrame) appearanceFields {
	return appearanceFields{
		prefix:          "text_frame.",
		lockProportions: &frame.LockProportions,
		dynamic:         &frame.Dynamic,
		angle:           &frame.CurrentAngle,
		angleUnit:       &frame.CurrentAngleUnit,
		position:        &frame.PositionRelativeToAbove,
		pen:             &frame.Pen,
		penStyle:        &frame.PenStyle,
		penColor:        &frame.PenColor,
		penWidth:        &frame.PenWidth,
		penWidthUnit:    &frame.PenWidthUnit,
	}
}
