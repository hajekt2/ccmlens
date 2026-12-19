package exstream

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

func init() {
	registerSequentialAdapter(37, adaptGroup)
}

const groupSequentialStopReason = "the implemented group classes did not consume the payload exactly"

// The family adapter for a component group, COMPTYPE 37.
//
// A type 37 payload is not a drawing object. It leads with -1 rather than
// with the drawing-object marker, and what follows is a list of length-prefixed
// members, each one a whole component of the same shape a COMPTYPE 14 payload
// has, closed by a zero length. The sequential reader frames every member
// exactly by its declared length.
//
// # What this adapter owns
//
// The member's byte count, and the member count itself.
//
// The byte count is the member's declared length word. The sequential reader
// reads the member's base record, its text object and its text-box tail, and
// requires the position it lands on to be exactly the declared end - so a
// length that is merely well-formed and a length that is correct are two
// different outcomes, and only the second reaches this adapter. The member
// count is the number of members the read framed.
//
// # Each member's identity, and the group's lack of one
//
// A member's reference name, ref-id and rectangle are in the member's own base
// header. payload.GroupMember carries that header, so this adapter owns all
// three per member on the same terms every other family owns them: the value
// comes from the sequential read wherever the read reached it.
//
// The member's header belongs to the member, not the group: a group has no name
// of its own - it is not a drawing object and has no base record - so
// Component.Header stays empty.
func adaptGroup(got payload.Component, a *sequentialDecode) {
	if len(got.Groups) == 0 {
		return
	}
	a.result.Members = make([]DecodedContentMember, len(got.Groups))
	names := make([]string, len(got.Groups))
	groupBodyReason := ""
	for i := range got.Groups {
		member, into := got.Groups[i], &a.result.Members[i]
		into.Header = groupMemberHeader(member.Header)
		into.EmbeddedObjects, into.EmbeddedObjectStatus, into.EmbeddedObjectReason =
			embeddedObjectsFromSlots(member.Text.Accessibility.Slots)
		a.ownInt64(&into.PayloadBytes, int64(member.Length), true)
		a.ownString(&into.ReferenceName,
			member.Header.ReferenceName, member.Header.HasReferenceName)

		a.ownInt64(&into.RefID,
			int64(member.Header.RefID), member.Header.BaseComplete)

		adaptGroupMemberHeader(member.Header, into)
		if projected, ok, reason := textRectProjection(member.Header); ok && member.Header.BaseComplete {
			a.ownReportedRect(&into.Rect, projected, true)

		} else if member.Header.BaseComplete {
			into.Rect = ReportedUnknown[DecodedContentRect](reason)
		}

		text := newSequentialText(&member.Text)
		requiredReason := text.requiredBodyReason()
		ownGroupMemberText(a, into, text, requiredReason)
		if requiredReason != "" && groupBodyReason == "" {
			groupBodyReason = fmt.Sprintf("group member %d: %s", i+1, requiredReason)
		}
		names[i] = into.ReferenceName
	}
	a.result.ReferenceNames = names
	a.result.Encoding = "utf-16le"
	a.ownTextVerdict(groupBodyReason, ContentDecodeRejectionGroupBodyUnrecognized)
}

func groupMemberHeader(header payload.DrawingObjectHeader) string {
	var raw [8]byte
	binary.LittleEndian.PutUint32(raw[0:4], uint32(header.Version))
	binary.LittleEndian.PutUint32(raw[4:8], uint32(header.RefID))
	return hex.EncodeToString(raw[:])
}

// adaptGroupMemberHeader publishes the shared base-header records that belong
// to this member. A component group has no base header of its own, so the group
// result cannot carry these fields without losing ownership. The member base
// was read by the same exact sequential walk that framed its text body; these
// values are therefore not copied from the parent group or inferred from DXF.
func adaptGroupMemberHeader(header payload.DrawingObjectHeader, into *DecodedContentMember) {
	component, status, reason := decodedBaseComponent(header)
	into.Component = reportedPointerState(component, status, reason)
	into.Accessibility = decodedAccessibility(header.MetadataRecord)
	memberResult := ContentPayloadDecodeResult{}
	memberArbiter := sequentialDecode{result: &memberResult}
	into.Appearance = memberArbiter.ownComponentAppearance(header)
	into.AppearanceStatus = memberResult.AppearanceStatus
}

// ownGroupMemberText applies the body and link surfaces the sequential group
// reader owns without replacing independently decoded embedded-object fields.
// Each status/reason/value tuple goes through the same helpers as a standalone
// text flow, so a malformed member clears prior values and a valid sibling
// remains independent.
func ownGroupMemberText(a *sequentialDecode, into *DecodedContentMember,
	text *sequentialText, requiredReason string,
) {
	a.ownStatus(&into.TextStatus, &into.TextReason, requiredReason)
	ownTextComponentAt(&into.TextComponent, text.component())
	if text.settingsReason != "" {
		into.TextSettings = ReportedUnknown[DecodedContentTextSettings](text.settingsReason)
	} else if text.settings != nil {
		into.TextSettings = ReportedDecoded(*text.settings)
	}
	ownReportedSlice(a,
		&into.BasicLinks, text.links, requiredReason)

	ownReportedSlice(a,
		&into.VariableLinks, text.variableLinks, requiredReason)

	ownOptionalReportedSlice(a,
		&into.InternalLinks, text.internalLinks, requiredReason, len(text.internalLinks) != 0)

}
