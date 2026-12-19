package exstream

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

func decodeComponentLibraryReferencePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48-library-ref"
	result.Reason = referenceSequentialStopReason
	result.Rect = ReportedUnknown[DecodedContentRect](referenceSequentialStopReason)
	return result
}

// decodeComponentGroupPayload preserves the independently validated embedded
// object wrappers. The sequential group adapter owns framing, identities,
// rectangles, text, links, and the family verdict.
func decodeComponentGroupPayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffffff-group"
	result.Reason = groupSequentialStopReason
	return result
}

// embeddedObjectsFromSlots decodes the wrapper prefix owned by the
// accessibility slot reader. Each wrapper is one bounded slot record: twelve
// leading words, a version-101 nested color object, and the slot's
// already-consumed trailing fields. The child-type names below are the
// COMPTYPE-to-DXF mappings the component readers publish. No payload search or
// candidate selection is involved.
func embeddedObjectsFromSlots(slots []payload.TextSlot) ([]DecodedContentEmbeddedObject, string, string) {
	var records []DecodedContentEmbeddedObject
	for _, slot := range slots {
		if slot.Words[11] != -1 {
			continue
		}
		record, reason := embeddedObjectFromSlot(slot)
		if reason != "" {
			return nil, "unknown", reason
		}
		records = append(records, record)
	}
	if len(records) == 0 {
		return nil, "", ""
	}
	return records, "decoded", ""
}

func embeddedObjectFromSlot(slot payload.TextSlot) (DecodedContentEmbeddedObject, string) {
	componentType := int64(slot.Words[0])
	var dxfElement string
	switch componentType {
	case 2:
		dxfElement = "shape"
	case 5:
		dxfElement = "table"
	case 6:
		dxfElement = "image"
	case 8:
		dxfElement = "text-frame"
	case 13:
		dxfElement = "barcode-use"
	case 14:
		dxfElement = "text"
	case 19:
		dxfElement = "library-component-ref"
	case 38, 39, 40:
		dxfElement = "button"
	default:
		return DecodedContentEmbeddedObject{}, "embedded-object child type is not recognized"
	}
	if slot.Version != 101 || slot.Words[1] <= 0 || slot.Words[4] <= 0 || slot.Words[5] <= 0 {
		return DecodedContentEmbeddedObject{}, "embedded-object slot envelope is not recognized"
	}
	if slot.Words[10] != 1 {
		return DecodedContentEmbeddedObject{}, "embedded-object line weight is not recognized"
	}
	docxAnchor, reason := embeddedObjectBool(slot.Trailing[0], "docx anchor")
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	docxLineAnchor, reason := embeddedObjectBool(slot.Trailing[1], "docx line anchor")
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	fromDXFImport, reason := embeddedObjectBool(slot.Trailing[2], "DXF import")
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	clearFloatingObjects, reason := embeddedObjectClearType(slot.Trailing[3])
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	lineColor, reason := embeddedObjectColor(slot.Fields[0], slot.Fields[1])
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	embedMethod, reason := embeddedObjectMethod(slot.Words[6])
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	embedAnchor, reason := embeddedObjectAnchor(slot.Words[9])
	if reason != "" {
		return DecodedContentEmbeddedObject{}, reason
	}
	return DecodedContentEmbeddedObject{
		ComponentType:             componentType,
		DXFElement:                dxfElement,
		RefID:                     int64(slot.Words[1]),
		LowerLeftX:                int64(slot.Words[2]),
		LowerLeftY:                int64(slot.Words[3]),
		Height:                    int64(slot.Words[4]),
		Width:                     int64(slot.Words[5]),
		OffsetX:                   int64(slot.Words[7]),
		OffsetY:                   int64(slot.Words[8]),
		Unit:                      "lu",
		DocxAnchor:                docxAnchor,
		DocxLineAnchor:            docxLineAnchor,
		FromDXFImport:             fromDXFImport,
		EmbedAnchor:               embedAnchor,
		EmbedClearFloatingObjects: clearFloatingObjects,
		EmbedMarginLeft:           int64(slot.Trailing[4]),
		EmbedMarginRight:          int64(slot.Trailing[5]),
		EmbedMarginTop:            int64(slot.Trailing[6]),
		EmbedMarginBottom:         int64(slot.Trailing[7]),
		EmbedMethod:               embedMethod,
		LineColor:                 lineColor,
		LineWeight:                int64(slot.Words[10]),
	}, ""
}

func embeddedObjectMethod(code int32) (string, string) {
	switch code {
	case 0:
		return "inline", ""
	case 1:
		return "link", ""
	case 2:
		return "link-X", ""
	case 3:
		return "link-Y", ""
	case 4:
		return "link-XY", ""
	case 5:
		return "float", ""
	default:
		return "", fmt.Sprintf("embedded-object method code %d is not recognized", code)
	}
}

func embeddedObjectAnchor(code int32) (string, string) {
	switch code {
	case 0:
		return "upper-left", ""
	case 1:
		return "upper-center", ""
	case 2:
		return "upper-right", ""
	case 3:
		return "center-right", ""
	case 4:
		return "bottom-right", ""
	case 5:
		return "bottom-center", ""
	case 6:
		return "bottom-left", ""
	case 7:
		return "center-left", ""
	case 8:
		return "center", ""
	default:
		return "", fmt.Sprintf("embedded-object anchor code %d is not recognized", code)
	}
}

func embeddedObjectBool(value int32, name string) (bool, string) {
	switch value {
	case 0:
		return false, ""
	case 1:
		return true, ""
	default:
		return false, fmt.Sprintf("embedded-object %s flag %d is not recognized", name, value)
	}
}

func embeddedObjectClearType(value int32) (string, string) {
	switch value {
	case 0:
		return "none", ""
	default:
		return "", fmt.Sprintf("embedded-object clear-floating mode %d is not recognized", value)
	}
}

func embeddedObjectColor(selector, value int32) (DecodedContentColor, string) {
	if selector == 0 {
		if value < 0 || value > 0x00ffffff {
			return DecodedContentColor{}, "embedded-object direct RGB value is out of range"
		}
		return DecodedContentColor{Kind: "rgb", RGB: &DecodedContentRGB{
			Red: int64(value & 0xff), Green: int64((value >> 8) & 0xff), Blue: int64((value >> 16) & 0xff),
		}}, ""
	}
	if selector == 50 {
		if value <= 0 {
			return DecodedContentColor{}, "embedded-object named-color OI is unavailable"
		}
		return DecodedContentColor{Kind: "named-color", NamedColorOI: int64(value)}, ""
	}
	return DecodedContentColor{}, fmt.Sprintf("embedded-object color selector %d is not recognized", selector)
}
