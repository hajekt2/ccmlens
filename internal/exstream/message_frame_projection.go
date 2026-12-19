package exstream

import "github.com/hajekt2/ccmlens/internal/designmodel"

func projectMessageFrame(row designmodel.MessageOwnedRow) (LayoutFrame, string, error) {
	owner, err := row.Integer("OWNER_OI", false)
	if err != nil {
		return LayoutFrame{}, "", err
	}
	version, err := row.Integer("OWNER_VERSION", false)
	if err != nil {
		return LayoutFrame{}, "", err
	}
	seq, err := row.Integer("SEQ_NUM", true)
	if err != nil {
		return LayoutFrame{}, "", err
	}
	language, err := row.Integer("LANGUAGE_OI", false)
	if err != nil {
		return LayoutFrame{}, "", err
	}
	item := LayoutFrame{DXFElement: "page-frame", DXFReference: "page-frame", Seq: seq, LanguageOI: language, LanguageName: row.Text("language_name"), ReferenceName: row.Text("REFNAME"), MessageTypeOI: row.Text("MESSAGETYPE_OI"), MessageTypeName: row.Text("message_type_name"), NamedFlowOI: row.Text("NAMEDFLOW_OI"), NamedFlowName: row.Text("named_flow_name"), TemplateOI: row.Text("TEMPLATE_OI"), TemplateName: row.Text("template_name"),
		CanBeText: row.ReadBool("CANBETEXT"), CanBeGraphic: row.ReadBool("CANBEGRAPHIC"), CanBeTableFlow: row.ReadBool("CANBETABLEFLOW"), CanBeTOC: row.ReadBool("CANBETOC"), IsPlaceholder: row.ReadBool("ISPLACEHOLDER"), SplitAllowed: row.ReadBool("CANSPLIT"), AllowsSmaller: row.ReadBool("ALLOWSMALLER"), IsTeaser: row.ReadBool("ISATEASER"),
		FlowControlCode: row.Text("FLOWCONTROL"), MultipleMessages: row.Text("MULTIPLEMESSAGES"), OrientationCode: row.Text("ORIENTATION"), SpaceUseCode: row.Text("SPACEUSE"), ContentTypeCode: row.Text("CONTENTTYPE"), FlowAroundCode: row.Text("FLOWAROUND"), FootnoteTypeCode: row.Text("FOOTNOTETYPE"), RelativeAboveCode: row.Text("RELTOABOVE"), RelativeYPosition: row.Text("YRELPOSTN"), AutoHide: row.ReadBool("AUTOHIDE"), HideMargin: row.Text("HIDEMARGIN"), MinAfterOverlap: row.Text("MINAFTEROVERLAP"), FrameColor: row.Text("FRAMECOLOR"), FrameWeight: row.Text("FRAMEWEIGHT"), FrameLine: row.Text("FRAMELINE"), FrameOffset: row.Text("FRAMEOFFSET"), FrameStyle: row.Text("FRAMESTYLE"), PaperTypeOI: row.Text("PAPERTYPE_OI"), PaperTypeName: row.Text("paper_type_name"), NumTextCols: row.Text("NUMTEXTCOLS"), GutterWidth: row.Text("GUTTERWIDTH"), Locked: row.ReadBool("E_LOCKED"), AllowBleed: row.ReadBool("ALLOW_BLEED"), BleedTop: row.Text("BLEED_TOP"), BleedBottom: row.Text("BLEED_BOTTOM"), BleedLeft: row.Text("BLEED_LEFT"), BleedRight: row.Text("BLEED_RIGHT"), RectLeft: row.Text("RECT_LEFT"), RectTop: row.Text("RECT_TOP"), RectRight: row.Text("RECT_RIGHT"), RectBottom: row.Text("RECT_BOTTOM"), AvailableObjectsListed: row.ReadBool("IN_AVAILABLE_OBJS"), MultiMessageTypeCode: row.Text("MULTIMESSAGETYPE"), MultiMessageCount: row.Text("MULTIMESSAGECOUNT"), UUID: row.Text("UUID"), EnableContentAuthoring: row.ReadBool("ENABLE_CONT_AUTH"), RestrictEditing: row.ReadBool("RESTRICT_EDITING"),
	}
	if item.LanguageOI == 0 {
		item.LanguageName = "Default"
	}
	item.FlowControl = layoutFrameEnumLabel("FLOWCONTROL", item.FlowControlCode)
	item.Orientation = layoutFrameEnumLabel("ORIENTATION", item.OrientationCode)
	item.SpaceUse = layoutFrameEnumLabel("SPACEUSE", item.SpaceUseCode)
	item.ContentType = layoutFrameEnumLabel("CONTENTTYPE", item.ContentTypeCode)
	item.FlowAround = layoutFrameEnumLabel("FLOWAROUND", item.FlowAroundCode)
	item.FootnoteType = layoutFrameEnumLabel("FOOTNOTETYPE", item.FootnoteTypeCode)
	item.RelativeAbove = layoutFrameEnumLabel("RELTOABOVE", item.RelativeAboveCode)
	item.MultiMessageType = layoutFrameEnumLabel("MULTIMESSAGETYPE", item.MultiMessageTypeCode)
	if item.MultiMessageType == "" {
		item.MultiMessageType = item.MultiMessageTypeCode
	}
	return item, objectVersionKey(owner, version), nil
}
