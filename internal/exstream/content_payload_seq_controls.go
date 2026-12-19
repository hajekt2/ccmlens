package exstream

import (
	"github.com/hajekt2/ccmlens/internal/payload"
)

// The three live-control types are one payload family, so one adapter is
// registered under each.
func init() {
	registerSequentialAdapter(radioButtonComponentType, adaptControls)
	registerSequentialAdapter(checkBoxComponentType, adaptControls)
	registerSequentialAdapter(otherControlComponentType, adaptControls)
}

// The live-control family adapter: COMPTYPE 38, 39 and 40.
//
// The family reports values from two derived records read in the payload:
//
//   - The button record holds the caption, the clicked value, the content
//     variable, the sizing trailer and the font reference.
//   - The editable-properties record, written inline in the base record when
//     the object is live editable, holds the live-control property set.
//
// Both are read by counting from byte zero, and the result is used only when
// the payload was consumed to its last byte, so a field's position is proven
// by where the reader lands rather than by a marker beside it.
//
// The three component types are one payload family. The type selects the
// reported label and nothing else: every field below is read the same way for
// all three.
//
// Two areas remain partial: the parent object's two unowned configuration
// attributes and four control attributes that the button record does not
// store. The two serialized enum members are mapped below.

// adaptControls maps a live control's sequential read onto the decode result.
//
// It is registered for all three component types in sequentialAdapters.
func adaptControls(got payload.Component, a *sequentialDecode) {
	if got.Button == nil {
		return
	}
	adaptDecodedComponent(got, a)
	adaptComponentRect(got.Header, a)
	button := controlButton(got)

	// The complete control block belongs to the sequential read.
	a.result.Button = ReportedDecoded(*button)

	// The family verdict. A payload the sequential reader consumed exactly is
	// a live control this package read whole, so it carries no envelope reason
	// or rejection classification.
	a.ownString(&a.result.Status, "decoded", true)
	a.ownString(&a.result.Format, controlPayloadFormat(got.Type), true)
	a.ownString(&a.result.Encoding, "utf-16le", true)
	a.result.Reason = ""
	a.result.RejectionReason = ""
}

// controlPayloadFormat labels the payload family. The three live-control
// component types share one envelope, so the label is reported from the
// relational component type and never selects a decoder path.
func controlPayloadFormat(componentType int32) string {
	switch int64(componentType) {
	case radioButtonComponentType:
		return "exstream-component-0xffffff48-radio-button"
	case checkBoxComponentType:
		return "exstream-component-0xffffff48-check-box"
	}
	return "exstream-component-0xffffff48-control"
}

// controlButtonType reports the DXF button-type value for the component types
// whose mapping is established.
//
// COMPTYPE 38 maps to radio-button and COMPTYPE 39 to check-box. COMPTYPE 40
// reports no type at all rather than choosing between the two remaining values,
// custom-button and signature-button.
func controlButtonType(componentType int32) string {
	switch int64(componentType) {
	case radioButtonComponentType:
		return "radio-button"
	case checkBoxComponentType:
		return "check-box"
	}
	return ""
}

// controlButton builds the family's result block from the sequential read.
func controlButton(got payload.Component) *DecodedContentButton {
	read := got.Button
	button := &DecodedContentButton{
		ButtonType:        controlButtonType(got.Type),
		Caption:           read.Caption,
		ContentVariableOI: int64(read.ContentVariable),
		ValueIfClicked:    read.ClickedValue,
		Live:              controlLive(got.Header.LiveControlProperties),

		// The parent configuration is the twenty-three DXF attributes of the
		// object itself rather than of its control. The mapped button members below are
		// the ones with established ownership; enabled-variable and
		// variable-index remain unclaimed because their payload ownership is not
		// established.
		ConfigurationStatus: "partial",
		ConfigurationReason: "enabled-variable and variable-index are not structurally mapped",

		StyleStatus: "partial",
		StyleReason: "disabled, text-align, enabled-variable and variable-index are not CONTENT members of the serialized button tail",
	}
	localVersion := int64(read.Version)
	button.LocalVersion = &localVersion
	if read.HasTooltip {
		button.Tooltip = controlText(read.Tooltip)
	}
	if read.HasCaptionDown {
		button.CaptionDown = controlText(read.CaptionDown)
	}
	button.ClickOn = controlButtonBool(read.ClickOn, read.HasClickOn)
	button.Toggle = controlButtonBool(read.Toggle, read.HasToggle)
	button.IsLockedOnSign = controlButtonBool(read.IsLockedOnSign, read.HasIsLockedOnSign)
	button.ButtonStyle = controlButtonStyle(read.ButtonStyle)
	button.ButtonBorderStyle = controlButtonBorderStyle(read.ButtonBorderStyle)
	if button.ButtonStyle != "" && button.ButtonBorderStyle != "" {
		button.StyleStatus = "decoded"
		button.StyleReason = ""
	}
	button.DownImagePlaceholderOI = controlIntIfPresent(read.DownImagePlaceholder, read.HasDownImagePlaceholder)
	button.SelectionsVariableOI = controlIntIfPresent(read.SelectionsVariable, read.HasSelectionsVariable)
	button.SignatureScope = controlButtonSignatureScope(read.SignatureScope, read.HasSignatureScope)
	button.SignatureMethod = controlButtonSignatureMethod(read.SignatureMethod, read.HasSignatureMethod)
	button.Raw = mappedButtonRecordRaw(read.Words)

	button.SizingStatus = "unknown"
	if read.HasSizing && read.HasStandardSize {
		button.SizingStatus = "decoded"
		button.ButtonEdgeSize = int64(read.EdgeSize)
		button.FrameWidth = int64(read.FrameWidth)
		button.StandardButtonSize = int64(read.StandardSize)
		button.SizingUnit = "lu"
	} else {
		button.SizingReason = "the control's version ends the class before the sizing trailer"
	}

	// The font reference stays a reference. FONT.OI resolves to a family and a
	// point size through the relational path, which font describe owns, so
	// copying either into a byte-level result would duplicate it somewhere it
	// cannot be kept in step.
	button.FontProps = ReportedUnknown[DecodedContentFontProps]("")
	switch {
	case !read.HasFontOI:
		button.FontProps = ReportedUnknown[DecodedContentFontProps]("the control's version ends the class before the font reference")
	case read.FontOI == 0:
		button.FontProps = ReportedUnknown[DecodedContentFontProps]("control font OI is unavailable")
	default:
		button.FontProps = ReportedDecoded(DecodedContentFontProps{FontOI: int64(read.FontOI)})
	}

	controlAppearance(got.Header, button)
	return button
}

func mappedButtonRecordRaw(words []int32) *DecodedContentRaw {
	if len(words) == 0 {
		return nil
	}
	labels := [...]string{"field 1", "field 2"}
	if len(words) != len(labels) {
		return nil
	}
	result := make([]DecodedContentRawWord, len(words))
	for index, value := range words {
		result[index] = DecodedContentRawWord{
			Label: labels[index],
			Value: int64(value),
		}
	}
	return &DecodedContentRaw{Words: result}
}

// controlButtonStyle maps the serialized enum values to their labels. The
// values are enum members, not decoder gates.
func controlButtonStyle(value int32) string {
	switch value {
	case 15:
		return "check-flat"
	case 20:
		return "radio-flat"
	default:
		return ""
	}
}

// controlButtonBorderStyle maps the serialized border enum values for the control.
// Unknown enum members remain absent.
func controlButtonBorderStyle(value int32) string {
	switch value {
	case 0:
		return "square"
	case 1:
		return "round"
	default:
		return ""
	}
}

// controlButtonSignatureScope maps the serialized signature-scope enum. The order
// is file, customer, document, page and none.
func controlButtonSignatureScope(value int32, present bool) *string {
	if !present {
		return nil
	}
	labels := map[int32]string{
		0: "file",
		1: "customer",
		2: "document",
		3: "page",
		4: "none",
	}
	label, ok := labels[value]
	if !ok {
		return nil
	}
	return &label
}

// controlButtonSignatureMethod maps the serialized signature-method enum. The order
// is built-in and function.
func controlButtonSignatureMethod(value int32, present bool) *string {
	if !present {
		return nil
	}
	labels := map[int32]string{0: "built-in", 1: "function"}
	label, ok := labels[value]
	if !ok {
		return nil
	}
	return &label
}

// controlAppearance fills the presentation fields the button block repeats from
// the base class.
//
// These are the same values the shared appearance block reports, read from the
// header the sequential reader walked directly from byte zero.
func controlAppearance(header payload.DrawingObjectHeader, button *DecodedContentButton) {
	angle := int64(header.Angle)
	button.CurrentAngle = ReportedDecoded(angle)
	button.CurrentAngleUnit = "degrees"

	position := int64(header.RelativePositionMode)
	button.PositionRelativeToAbove = ReportedDecoded(position)

	// The pen is two members, a half word and a word: whether it is on, and
	// which style it draws in. The two established combinations are the enabled solid
	// pen and the disabled one; a third is a pen this package cannot name rather than
	// one it guesses at.
	button.Pen = ReportedUnknown[bool]("")
	switch {
	case header.PenOn == 1 && header.PenStyle == 0:
		on := true
		button.Pen = ReportedDecoded(on)
		button.PenStyle = "solid"
	case header.PenOn == 0 && header.PenStyle == -1:
		off := false
		button.Pen = ReportedDecoded(off)
		button.PenStyle = "none"
	default:
		button.Pen = ReportedUnknown[bool]("component pen enabled/style values are not recognized")
	}

	button.PenWidth = ReportedDecoded(int64(header.PenWidth))
	button.PenWidthUnit = "lu"

	button.PenColor = ReportedUnknown[DecodedContentColor]("")
	if color, ok := decodedPayloadColor(header.PenColor); ok {
		button.PenColor = ReportedDecoded(color)
	} else {
		button.PenColor = ReportedUnknown[DecodedContentColor]("component pen color selector is not recognized")
	}

	button.Brush = ReportedUnknown[bool]("")
	if header.BrushOn == 0 || header.BrushOn == 1 {
		on := header.BrushOn == 1
		button.Brush = ReportedDecoded(on)
	} else {
		button.Brush = ReportedUnknown[bool]("component brush enabled value is not recognized")
	}

	button.BrushFillColor = ReportedUnknown[DecodedContentColor]("")
	if color, ok := decodedPayloadColor(header.BrushColor); ok {
		button.BrushFillColor = ReportedDecoded(color)
	} else {
		button.BrushFillColor = ReportedUnknown[DecodedContentColor]("component brush color selector is not recognized")
	}

	// These are the control's own projection of the shared base drawing members.
	// The header reader names both serialized words directly; do not copy them
	// from the separate JSON appearance object or infer them from a marker.
	switch header.ProportionalResize {
	case 0, 1:
		lock := header.ProportionalResize == 1
		button.LockProportions = ReportedDecoded(lock)
	default:
		button.LockProportions = ReportedUnknown[bool]("component lock-proportions value is not boolean")
	}
	dynamic := int64(header.Dynamic)
	button.Dynamic = ReportedDecoded(dynamic)
}

// decodedPayloadColor converts a nested colour object to the reported form.
//
// The selector decides how to read the second word: zero is a direct COLORREF
// and fifty a reference to a named colour. Anything else is a colour this
// package does not know how to report, and reporting the raw word as an RGB
// triple would invent one.
func decodedPayloadColor(color payload.Color) (DecodedContentColor, bool) {
	switch color.Selector {
	case 0:
		if color.Value > 0x00ffffff {
			return DecodedContentColor{}, false
		}
		return DecodedContentColor{
			Kind: "rgb",
			RGB: &DecodedContentRGB{
				Red:   int64(color.Red()),
				Green: int64(color.Green()),
				Blue:  int64(color.Blue()),
			},
		}, true
	case 50:
		if color.Value == 0 {
			return DecodedContentColor{}, false
		}
		return DecodedContentColor{Kind: "named-color", NamedColorOI: int64(color.Value)}, true
	default:
		return DecodedContentColor{}, false
	}
}

// controlLive maps the live-control property set onto the live block.
//
// Every named field below is one live-property member, read in the stored
// order, so a value is matched to the right member rather than to its
// neighbour. Raw is the separate ordered preservation of the two serialized
// words that have no established name. The twelve live-control attributes this
// build does not map are absent rather than guessed.
//
// The live property set is written inline in the base record only when the object
// is live editable, so a control that carries no property set reports no live
// block rather than an empty one.
func controlLive(props *payload.LiveControlProperties) *DecodedContentLive {
	if props == nil {
		return nil
	}
	live := &DecodedContentLive{
		ButtonFunctionOI:    controlInt(props.ButtonFunctionOI),
		Changed:             controlBool(props.Changed),
		ConfigurationStatus: "partial",
		ConfigurationReason: contentLiveConfigurationPartialReason,

		FunctionCallButtonEndOI:   int64(props.EndButtonFunctionOI),
		FunctionCallButtonStartOI: controlInt(props.StartButtonFunctionOI),
		SelectionPromptType:       selectionPromptLabels[props.PromptType],
		TextFieldMinimumWidth:     int64(props.MinTextWidth),

		MoveAllowed:            controlBool(props.MoveAllowed),
		ResizeAllowed:          controlBool(props.ResizeAllowed),
		RotateAllowed:          controlBool(props.RotateAllowed),
		FormatChangeAllowed:    controlBool(props.FormatChangeAllowed),
		PropertyChangeAllowed:  controlBool(props.PropertyChangeAllowed),
		TextPropertiesEditable: controlBool(props.TextPropertiesEditable),
		CanDoObjectProperties:  controlInt(props.ObjectPropsAllowed),
		TypingAllowed:          controlBool(props.TypingAllowed),

		ContentVariableIndex: controlInt(props.ContentVariableIndex),
		ContentVariableOI:    controlInt(props.ContentVariable),
		EditableAreaName:     controlText(props.Name),
		EnableVariableOI:     controlInt(props.EnableVariable),
		ExcludeFromOutline:   controlBool(props.OutlineTreeExcluded),
		UserHidden:           controlBool(props.UserHidden),
		InLibrary:            controlBool(props.InLibrary),

		FormFieldLibraryOI: controlInt(props.FormFieldOI),
		FormMaskName:       controlText(props.FormMask),

		ListCanMultiSelect:    controlBool(props.MultiSelectAllowed),
		ListCanSort:           controlBool(props.SortedListEnabled),
		ListDisplayVariableOI: controlInt(props.ListDisplayVariableOI),
		ChoiceList:            decodedContentLiveList(props.Choices),
		ListReturnVariableOI:  controlInt(props.ListReturnVariableOI),
		LiveCaptionText:       controlText(props.LiveCaption),

		StaticPageName:     controlText(props.StaticPageName),
		PageNameVariableOI: controlInt(props.PageNameVariableOI),

		SelectorValue:               controlText(props.SelectionValue),
		ShowTab:                     controlBool(props.DesignerTabVisible),
		StaticHyperlink:             controlText(props.Link),
		TabOrderNumber:              controlInt(props.TabOrderNumber),
		TabStop:                     controlBool(props.TabStopAllowed),
		Tooltip:                     controlText(props.ToolTip),
		UploadPrompt:                controlText(props.UploadPrompt),
		VariableForSelectorOI:       controlInt(props.SelectionVariable),
		VariableHyperlinkOI:         controlInt(props.LinkOI),
		Valid:                       controlBool(props.Valid),
		LinkVisited:                 controlBool(props.LinkVisited),
		RequireComment:              controlBool(props.RequireComment),
		ObjectPropertiesVariableOIs: controlInt32List(props.ObjPropsVars),
		EditRolesPresent:            controlBool(props.EditRolesPresent),
		EditRoleOIs:                 controlInt32List(props.EditRoleOIs),
		Raw:                         singleRawList(rawPayloadWords(props.Words)),
	}
	controlLabel(&live.ContentPickType, contentPickTypeLabels, props.ContentPickType)
	controlLabel(&live.FormFieldSource, formFieldSourceLabels, props.FormFieldSource)
	controlLabel(&live.LinkType, linkTypeLabels, props.LinkType)
	controlLabel(&live.ListType, listTypeLabels, props.ListKind)
	controlLabel(&live.PageNameMode, pageNameMethodLabels, props.PageNameMode)
	controlLabel(&live.TextFieldType, controlTextTypeLabels, props.TextField)
	if label, ok := hiddenTypeLabels[props.HideAllowed]; ok {
		live.HiddenType = label
	}
	controlLabel(&live.LiveValidation, liveValidationLabels, props.LiveValidation)
	live.EditingChangeType = editChangeTypeLabels[props.ChangeKind]
	live.LiveInheritanceType = liveInheritanceLabels[props.Inheritance]
	if info := props.FormFieldRecord; info != nil {
		live.FormInsertAllowed = controlBool(info.FormInsertAllowed)
		live.AutoSized = controlBool(info.AutoSized)
		controlLabel(&live.CombKind, combTypeLabels, info.CombKind)
		live.FillColor = decodedContentColorPointer(info.FillColor)
		live.FormHeight = controlInt(info.FormHeight)
		live.FormSpace = controlInt(info.FormSpace)
		live.FormWidth = controlInt(info.FormWidth)
		live.LineColor = decodedContentColorPointer(info.LineColor)
		live.LineWidth = controlInt(info.LineWidth)
		live.FillEnabled = controlBool(info.FillEnabled)
	}
	if form := props.AcroForm; form != nil {
		live.AcroForm = decodedContentLiveAcroForm(form)
	}
	if scope := props.Scoped; scope != nil {
		metadataCount := controlIntIfPresent(scope.OwnedMetadataCount, scope.OwnedMetadataCountPresent)
		live.Scope = &DecodedContentLiveScope{
			Version:                 int64(scope.Version),
			TableNumber:             int64(scope.TableNumber),
			OI:                      int64(scope.OI),
			Name:                    scope.Name,
			Expires:                 scope.Expires,
			Status:                  int64(scope.Status),
			OwnedMetadataEntryCount: metadataCount,
		}
		if len(scope.OwnedMetadata) > 0 {
			live.Scope.OwnedMetadataEntry = make([]DecodedContentLiveMetadataEntry, len(scope.OwnedMetadata))
			for index, metadata := range scope.OwnedMetadata {
				live.Scope.OwnedMetadataEntry[index] = DecodedContentLiveMetadataEntry{
					Version:          int64(metadata.Version),
					OwnerTableNumber: int64(metadata.OwnerTableNumber),
					MetadataOI:       int64(metadata.MetadataOI),
					ValueText:        metadata.ValueText,
					ValueVarOI:       int64(metadata.ValueVarOI),
				}
			}
		}
	}
	return live
}

const contentLiveConfigurationPartialReason = "four live-control attributes are not stored in the live field set"

func decodedContentLiveList(list payload.ChoiceList) *DecodedContentLiveList {
	items := make([]DecodedContentLiveListItem, len(list.Items))
	for index, item := range list.Items {
		items[index] = DecodedContentLiveListItem{Display: item.Display, Value: item.Value}
	}
	return &DecodedContentLiveList{Version: int64(list.Version), Items: items}
}

func decodedContentLiveAcroForm(form *payload.AcroFormField) *DecodedContentLiveAcroForm {
	active := form.Active != 0
	decoded := &DecodedContentLiveAcroForm{Active: &active}
	if !active {
		return decoded
	}
	decoded.Name = controlText(form.Name)
	decoded.Required = controlBool(form.Required)
	decoded.Multiline = controlBool(form.Multiline)
	decoded.ListType = controlInt(form.ListType)
	decoded.VariableListOI = controlInt(form.VariableListOI)
	decoded.MaxLength = controlInt(form.MaxLength)
	decoded.ExtraLength = controlInt(form.ExtraLength)
	if form.Choices != nil {
		decoded.ChoiceList = decodedContentLiveList(*form.Choices)
	}
	return decoded
}

func controlInt32List(values []int32) []int64 {
	if values == nil {
		return nil
	}
	result := make([]int64, len(values))
	for index, value := range values {
		result[index] = int64(value)
	}
	return result
}

func decodedContentColorPointer(color payload.Color) *DecodedContentColor {
	decoded, ok := decodedPayloadColor(color)
	if !ok {
		return nil
	}
	return &decoded
}

// label sets a pointer-valued enumeration field, and leaves it absent for a
// value the table does not cover.
func controlLabel(target **string, labels map[int32]string, value int32) {
	if name, ok := labels[value]; ok {
		*target = &name
	}
}

// The live-control enumerations.
//
// Each table maps the members of one serialized enumeration to its label, in the
// stored declaration order, so every member of the enumeration is labelled.
//
// A value outside a table leaves the field absent rather than labelled, so a
// repository generation that extends an enumeration reports nothing there
// instead of the wrong name.
var (
	// contentPickTypeLabels maps the content-pick enum. Values 1 and 3 have no
	// stored label, so they report none.
	contentPickTypeLabels = map[int32]string{
		0: "static-list", 2: "variable-list", 4: "calendar",
		5: "file", 6: "none", 7: "built-in",
	}
	editChangeTypeLabels  = map[int32]string{0: "none", 1: "optional", 2: "required"}
	formFieldSourceLabels = map[int32]string{0: "application", 1: "library", 2: "local"}
	linkTypeLabels        = map[int32]string{0: "none", 1: "static", 2: "variable"}
	listTypeLabels        = map[int32]string{0: "dropdown", 1: "list", 2: "checklist", 3: "basket"}
	liveInheritanceLabels = map[int32]string{0: "never", 1: "always", 2: "honor-parent"}
	pageNameMethodLabels  = map[int32]string{0: "design", 1: "static", 2: "variable"}
	hiddenTypeLabels      = map[int32]string{0: "none", 1: "user-atomic", 2: "variable-user", 3: "variable-auto"}
	liveValidationLabels  = map[int32]string{0: "default", 1: "warn", 2: "require"}
)

// selectionPromptLabels is the stored prompt-type enum, and controlTextTypeLabels
// is the stored text-field enum.
//
// The enum orders are: edit-area-name, object-name and pickup-text, and none
// and text.
var (
	selectionPromptLabels = map[int32]string{
		0: "edit-area-name", 1: "object-name", 2: "pickup-text", 3: "live-caption",
	}
	combTypeLabels = map[int32]string{
		1: "box", 2: "bevel", 3: "comb", 4: "comb-top-bottom",
		5: "underscore", 6: "corners",
	}
	controlTextTypeLabels = map[int32]string{
		0: "none", 1: "data", 2: "form", 3: "text",
	}
)

// controlBool, controlInt and controlText carry a live-property member into
// the reported block.
//
// Every one of these fields is a pointer in the JSON contract, and a pointer to
// the zero value is not the same as an absent one: the reader reached the
// field and it is genuinely zero, empty or false, which is a reading rather
// than a gap.
func controlBool(value int32) *bool {
	result := value != 0
	return &result
}

func controlInt(value int32) *int64 {
	result := int64(value)
	return &result
}

func controlIntIfPresent(value int32, present bool) *int64 {
	if !present {
		return nil
	}
	return controlInt(value)
}

func controlButtonBool(value int32, present bool) *bool {
	if !present {
		return nil
	}
	result := value == 1
	return &result
}

func controlText(value string) *string {
	return &value
}
