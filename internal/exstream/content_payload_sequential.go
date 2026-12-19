package exstream

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The sequential reader decodes registered component families.
//
// internal/payload reads a CONTENT value by its exact field order. It arrives at
// values by counting from byte zero and applies them only when the reader
// consumes the payload exactly.
//
// Both entry points run it. A LIBRARYCOMPONENT payload is the same format as a
// COMPONENT one - the same base record, the same derived records, the same
// terminator - so decoding one through DecodeLibraryComponent and the other
// through DecodeComponent is a routing detail, not a difference in the data.
//
// # One read
//
// decodeSequentialComponent calls payload.ReadComponent exactly once per payload and
// hands the result to the base-header owner and the family's adapter. The read
// is the expensive part of a decode on a large page, so a second one for the
// adapter would be paid on every row for nothing.
//
// # Field ownership
//
// A family adapter declares which result fields it owns.
// Ownership is conditional on an exact sequential read.
// A reader that stopped before the family terminator has no reading to publish.

// A sequentialAdapter maps one family's sequential read onto the JSON result.
//
// It receives the whole component so that it can reach its own derived class,
// and an owner that applies each field it owns.
type sequentialAdapter func(payload.Component, *sequentialDecode)

// sequentialAdapters maps a COMPTYPE to the adapter that owns its fields.
//
// Every family registers itself from its own file.
// A type with no adapter gets no sequential family fields.
var sequentialAdapters = map[int64]sequentialAdapter{}

// registerSequentialAdapter records one family's adapter for one COMPTYPE.
//
// A family registers from an init function in its own
// content_payload_seq_<family>.go.
//
// A family that covers several COMPTYPEs - live controls are 38, 39 and 40 -
// registers the same adapter under each.
//
// Registering a type twice is a programming error rather than a payload to try
// both ways, so it panics at startup instead of letting whichever file's init
// ran last decide.
func registerSequentialAdapter(componentType int64, adapt sequentialAdapter) {
	if _, taken := sequentialAdapters[componentType]; taken {
		panic(fmt.Sprintf("two sequential adapters are registered for COMPTYPE %d", componentType))
	}
	sequentialAdapters[componentType] = adapt
}

// A sequentialDecode maps one exact sequential read into its result.
type sequentialDecode struct {
	result *ContentPayloadDecodeResult
}

// ownString takes a string field for the sequential read.
//
// present is the reader's own statement that it reached the field, which is not
// the same as the value being non-empty: a field that was read and is genuinely
// empty is a reading, and a field the reader never got to is not.
func (a *sequentialDecode) ownString(target *string, value string, present bool) {
	if !present {
		return
	}
	*target = value
}

// ownInt64 takes an integer field for the sequential read.
//
// Zero is treated as absent because these fields use omitempty and consumers
// cannot distinguish a reported zero from an absent field.
func (a *sequentialDecode) ownInt64(target *int64, value int64, present bool) {
	if !present || value == 0 {
		return
	}
	*target = value
}

// ownPointer takes an optional field for the sequential read.
//
// Most optional JSON fields are pointers, where nil is "this decoder has
// nothing to say" rather than a zero value.
//
// It is a function rather than a method because Go does not allow type
// parameters on methods, and one generic body is worth more than four
// near-identical ones.
func ownPointer[T any](target **T, value T, present bool) {
	if !present {
		return
	}
	owned := value
	*target = &owned
}

// ownBool, ownOptionalInt64, ownColor and ownRect are ownPointer at the four
// types the contract uses.
func (a *sequentialDecode) ownBool(target **bool, value, present bool) {
	ownPointer(target, value, present)
}

func (a *sequentialDecode) ownOptionalInt64(target **int64, value int64, present bool) {
	ownPointer(target, value, present)
}

func (a *sequentialDecode) ownRect(target **DecodedContentRect, value DecodedContentRect, present bool) {
	ownPointer(target, value, present)
}

// ownReportedRect takes a rectangle field, and the status and reason that
// travel with it in this contract, for the sequential read.
//
// All three move together: a reader that produced the rectangle by consuming
// the payload has also settled that its status is decoded, and leaving a stale
// reason beside a decoded value would describe a failure that did not happen.
func (a *sequentialDecode) ownReportedRect(target *Reported[DecodedContentRect], value payload.Rect, present bool) {
	if !present {
		return
	}
	*target = ReportedDecoded(decodedRect(value))
}

// ownStrings takes a string-list field for the sequential read.
//
// An empty list is treated as absent for the same reason ownInt64 treats zero
// that way: the field is omitempty, so a consumer cannot tell an empty list
// from a missing one.
func (a *sequentialDecode) ownStrings(target *[]string, value []string, present bool) {
	if !present || len(value) == 0 {
		return
	}
	*target = value
}

// The other own* helpers are not all here. A family that needs a shape this
// file has no method for keeps one beside its own adapter: ownSlice,
// ownStatus and ownDecoded are in content_payload_seq_text.go, and ownPoints
// and the appearance helpers in content_payload_seq_shape.go. Look there before
// writing another, because two files that define the same method name in one
// package do not compile.

// decodeSequentialComponent reads the payload once and maps the exact result.
//
// It does nothing unless the reader consumed the payload exactly. That is the
// whole check: the derived class writes the object's terminator, so landing on
// the last byte is only possible if every field before it was the right width.
//
// It starts from a fail-closed result and replaces it only after exact
// structural consumption.
//
// Status and RejectionReason are the verdict on the *family* decode: whether
// this package resolved a table's cell grid, a paragraph's text runs, a group's
// members. Every caller gates on them and drops the row.
// ReferenceName and RefID are not family content.
// They come from the object's base header and are published when the reader
// goes on to land on the family terminator.
//
// So the answer to "does a rejection mean this package could not read the
// payload" is: it means this package could not read the payload's *body*. The
// object's identity is a separate question when the sequential reader consumed
// the object exactly but a semantic family check rejected its body.
func decodeSequentialComponent(componentType int64, raw []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	if len(raw) == 0 || !payload.ReadsComponentType(int32(componentType)) {
		return result
	}
	got := payload.ReadComponent(raw, int32(componentType))
	if !got.Complete {
		return result
	}
	decoded := sequentialDecode{result: &result}
	adaptBaseHeader(got, &decoded)
	if adapt := sequentialAdapters[componentType]; adapt != nil {
		adapt(got, &decoded)
	}
	return result
}

// adaptBaseHeader is the adapter every family gets, whether or not it has one
// of its own.
//
// The base header is shared by every drawing component, so these two fields
// are owned by the sequential reader across the whole surface rather than per
// family. They are also the two the reader has the strongest claim on: it
// reaches them by counting from byte zero and then goes on to land on the
// payload's last byte.
func adaptBaseHeader(got payload.Component, a *sequentialDecode) {
	a.ownString(&a.result.ReferenceName,
		got.Header.ReferenceName, got.Header.HasReferenceName)

	a.ownInt64(&a.result.RefID,
		int64(got.Header.RefID), got.Header.BaseComplete)

	// The accessibility record is set separately because it has no direct field
	// in the result. The metadata record is not available from any relational
	// column.
	a.result.Accessibility = decodedAccessibility(got.Header.MetadataRecord)
	// The base component block reports the members of the base drawing record, so a
	// payload that serializes none reports none. COMPTYPE 15 is a bare text object
	// and a COMPTYPE 37 group envelope opens with the group marker, and the shared
	// reader reports that by leaving BaseComplete false: their headers carry no
	// stored values, and a group's own base members belong to each length-prefixed
	// member, which publishes them for itself. Publishing the zero header here would
	// claim sixteen members the payload never wrote, and an empty value object would
	// still publish the base record's fixed six-word raw transform array, so the
	// block reports decoded with no value. The JSON contract records
	// this as the one decoded carrier that carries no value.
	if !got.Header.BaseComplete {
		a.result.Component = Reported[DecodedContentComponent]{Status: "decoded"}
		return
	}
	component, status, reason := decodedBaseComponent(got.Header)
	a.result.Component = reportedPointerState(component, status, reason)
}

func decodedBaseComponent(h payload.DrawingObjectHeader) (*DecodedContentComponent, string, string) {
	out := &DecodedContentComponent{
		Shadow:     componentEnumLabel(h.Shadow, "none"),
		FlowAround: componentEnumLabel(h.FlowAround, "no"),
		FlowBreak:  flowBreakLabel(h.FlowBreak),
	}
	userSizable := int64(h.SizableByUser)
	out.SizableByUserCode = &userSizable
	out.Raw = &DecodedContentRaw{
		Words: []DecodedContentRawWord{
			{Label: "field 1", Value: int64(h.Field1)},
			{Value: int64(h.RawWordAfterReference2)},
		},
	}
	for i, value := range h.Transform {
		out.RawTransformBits[i] = math.Float32bits(value)
	}
	if transform, ok := decodedContentTransform(h.Transform); ok {
		out.TransformMatrix = ReportedDecoded(transform)
	} else {
		out.TransformMatrix = ReportedUnknown[DecodedContentTransform]("one or more serialized transform words is non-finite and cannot be emitted as JSON numbers")
	}
	penStyleCode := int64(h.PenStyle)
	out.PenStyleCode = &penStyleCode
	brushFillTypeCode := int64(h.BrushFillType)
	out.BrushFillTypeCode = &brushFillTypeCode
	brushHatch := int64(h.BrushHatch)
	out.BrushHatch = &brushHatch
	if h.HasEngine {
		engineOI := int64(h.Engine)
		out.EngineOI = &engineOI
	}
	unitsPerInch := int64(h.Resolution)
	out.UnitsPerInch = &unitsPerInch
	storedUnitsPerInch := int64(h.StoredUnitsPerInch)
	out.StoredUnitsPerInch = &storedUnitsPerInch
	duplex := h.Duplex != 0
	out.Duplex = &duplex
	referenceOI1 := int64(h.ReferenceOI1)
	out.ReferenceOI1 = &referenceOI1
	referenceOI2 := int64(h.ReferenceOI2)
	out.ReferenceOI2 = &referenceOI2
	if h.HasShadowFill {
		shadowFill := int64(h.ShadowFill)
		out.ShadowFillCode = &shadowFill
	}
	if h.HasLocked {
		locked := int64(h.Locked)
		out.LockedCode = &locked
	}
	if h.HasFlowBreakMargin {
		flowBreakMargin := int64(h.FlowBreakMargin)
		out.FlowBreakMargin = &flowBreakMargin
	}
	if h.HasEnableChecksum {
		enableChecksum := h.EnableChecksum != 0
		out.EnableChecksum = &enableChecksum
	}
	if h.ComponentRule != nil {
		out.ComponentRuleStatus = "decoded"
		out.ComponentRule = decodedComponentRule(h.ComponentRule)
	}
	if h.HasDesignVariableIndex {
		designVariableIndex := int64(h.DesignVariableIndex)
		out.DesignVariableIndex = &designVariableIndex
	}
	if h.HasEmbedInfo {
		embedInfo := int64(h.EmbedInfo)
		out.EmbedInfo = &embedInfo
	}
	if h.HasDelayComp {
		out.DelayComposition = delayCompLabel(h.DelayComp)
	}
	if h.HasRelativeYRequired {
		relativePositionRequiredY := int64(h.RelativeYRequired)
		out.RelativePositionRequiredY = &relativePositionRequiredY
	}
	var invalid []string
	setBool := func(name string, raw int32, target **bool) {
		switch raw {
		case 0:
			value := false
			*target = &value
		case 1:
			value := true
			*target = &value
		default:
			invalid = append(invalid, name)
		}
	}
	setBool("flip-h", h.FlipH, &out.FlipHorizontal)
	setBool("flip-v", h.FlipV, &out.FlipVertical)
	setBool("h-auto-size", h.HAutoSize, &out.HorizontalAutoSize)
	setBool("v-auto-size", h.VAutoSize, &out.VerticalAutoSize)
	if h.HasSplitAllowed {
		switch h.SplitAllowed {
		case -123, 0:
			value := false
			out.SplitAllowed = &value
		default:
			value := true
			out.SplitAllowed = &value
		}
	}
	if h.HasFlowTarget {
		out.FlowTargetType = componentFlowTargetType(h.FlowTargetType)
	}
	if h.HasNamedFlowOI {
		flowTargetOI := int64(uint32(h.NamedFlowOI))
		out.FlowTargetOI = &flowTargetOI
	}
	if h.HasFlowLimits {
		minimumHeight := int64(h.SizeMinimum)
		pageFlowLimit := int64(h.SizeMaximum)
		out.MinimumHeight = &minimumHeight
		out.PageFlowLimit = &pageFlowLimit
	}
	if h.HasMinFlowSize {
		minimumFlowSize := int64(h.MinFlowSize)
		out.MinimumFlowSize = &minimumFlowSize
	}
	if h.HasOwnedBy {
		ownedBy := int64(h.OwnedBy)
		out.OwnedBy = &ownedBy
	}
	if h.HasRelatedObjectOI {
		associatedObjectID := int64(h.RelatedObjectOI)
		out.RelatedObjectOI = &associatedObjectID
	}
	if h.HasLayer {
		layerOI := int64(h.Layer)
		out.LayerOI = &layerOI
	}
	if h.HasOverlapFlagBits {
		overlapFlags := int64(h.OverlapFlagBits)
		out.OverlapFlagBits = &overlapFlags
	}
	if h.HasHidden {
		hidden := h.Hidden != 0
		visibleVariableOI := int64(h.VisibleVariable)
		out.Hidden = &hidden
		out.VisibleVariableOI = &visibleVariableOI
	}
	if h.HasLiveEditable {
		liveEditable := h.LiveEditable != 0
		out.LiveEditable = &liveEditable
	}
	if h.HasHoverHighlight {
		hoverHighlight := h.HoverHighlight != 0
		out.HoverHighlight = &hoverHighlight
	}
	if h.HasNextEditArea {
		nextEditAreaID := int64(h.NextEditingAreaID)
		tabObjectID := int64(h.TabOrderObjectID)
		out.NextEditingAreaID = &nextEditAreaID
		out.TabOrderObjectID = &tabObjectID
	}
	if h.HasCurrentVariableIndex {
		currentVariableIndex := int64(h.CurrentVariableIndex)
		out.CurrentVariableIndex = &currentVariableIndex
	}
	if h.HasNoFillFlags {
		noFillAbove := h.NoFillAbove != 0
		noFillBelow := h.NoFillBelow != 0
		noFillBetween := h.NoFillBetween != 0
		out.NoFillAbove = &noFillAbove
		out.NoFillBelow = &noFillBelow
		out.NoFillBetween = &noFillBetween
	}
	if h.HasCommentRevision {
		commentRevisionOI := int64(h.CommentRevision)
		out.CommentRevisionOI = &commentRevisionOI
	}
	if h.HasDynamicFlowForced {
		forceDynamicFlow := h.DynamicFlowForced != 0
		out.DynamicFlowForced = &forceDynamicFlow
	}
	if h.HasImportedFromDXF {
		importedFromDXF := h.ImportedFromDXF != 0
		out.ImportedFromDXF = &importedFromDXF
	}
	if h.HasComposeLate {
		lateComposeCode := int64(h.ComposeLate)
		out.ComposeLateCode = &lateComposeCode
	}
	if h.HasHyperlinkSettings {
		out.HyperlinkTypeCode = formatEnumCode(int64(h.HyperlinkType))
		out.HyperlinkType = hyperlinkTypeLabel(h.HyperlinkType)
		staticHyperlink := h.Hyperlink
		out.StaticHyperlink = &staticHyperlink
		variableHyperlink := int64(h.HyperlinkVariable)
		out.VariableHyperlinkOI = &variableHyperlink
		switch h.HyperlinkOpensWindow {
		case 0:
			value := false
			out.HyperlinkOpensWindow = &value
		case 1:
			value := true
			out.HyperlinkOpensWindow = &value
		default:
			invalid = append(invalid, "hyperlink-new-window")
		}
		if h.HasHyperlinkAnchor {
			hyperlinkAnchor := int64(h.HyperlinkAnchorVariable)
			out.HyperlinkAnchorOI = &hyperlinkAnchor
		}
		if h.HasHyperlinkMetadataRecord {
			out.HyperlinkMeta = decodedHyperlinkMetadataRecord(&h.HyperlinkMetadataRecord)
		}
		if out.HyperlinkType == "" {
			invalid = append(invalid, "link-type")
		}
	}
	if h.HasAvailableObjectsListed {
		setBool("in-available-objects", h.AvailableObjectsListed, &out.AvailableObjectsListed)
	}
	if h.HasRelativePositionIgnored {
		out.RelativePositionIgnored = ignoreRelativeLabel(h.RelativePositionIgnored)
	}
	if h.HasAnchor {
		out.Anchor = anchorLabel(h.Anchor)
	}
	for name, value := range map[string]string{
		"shadow": out.Shadow, "flow-around": out.FlowAround,
		"flow-break": out.FlowBreak, "anchor": out.Anchor,
	} {
		if value == "" {
			invalid = append(invalid, name)
		}
	}
	if h.HasRelativePositionIgnored && out.RelativePositionIgnored == "" {
		invalid = append(invalid, "ignore-relative")
	}
	if h.HasDelayComp && out.DelayComposition == "" {
		invalid = append(invalid, "delay-comp")
	}
	if h.HasFlowTarget && out.FlowTargetType == "" {
		invalid = append(invalid, "flow-target-type")
	}
	if !h.HasDelayComp {
		invalid = append(invalid, "delay-comp absent")
	}
	if !h.HasEmbedInfo {
		invalid = append(invalid, "embed-info absent")
	}
	if !h.HasRelativePositionIgnored {
		invalid = append(invalid, "ignore-relative absent")
	}
	if !h.HasDesignVariableIndex {
		invalid = append(invalid, "design-var-ndx absent")
	}
	if !h.HasAvailableObjectsListed {
		invalid = append(invalid, "in-available-objects absent")
	}
	if len(invalid) != 0 {
		return out, "partial", "unrecognized or absent base-component fields: " + strings.Join(invalid, ", ")
	}
	return out, "decoded", ""
}

func decodedContentTransform(values [6]float32) (DecodedContentTransform, bool) {
	for _, value := range values {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return DecodedContentTransform{}, false
		}
	}
	return DecodedContentTransform{
		M00:        values[0],
		M01:        values[1],
		M10:        values[2],
		M11:        values[3],
		TranslateX: values[4],
		TranslateY: values[5],
	}, true
}

func decodedComponentRule(rule *payload.ComponentRule) *DecodedContentComponentRule {
	out := &DecodedContentComponentRule{
		Version:  int64(rule.Version),
		OI:       int64(rule.OI),
		Raw:      singleRawList(rawPayloadWords(rule.Words)),
		BodyKind: "empty",
	}
	if rule.HasOwnerTN {
		value := int64(rule.OwnerTableNumber)
		out.OwnerTN = &value
	}
	if rule.HasDefaultInclude {
		value := int64(rule.DefaultInclude)
		out.DefaultInclude = &value
	}
	if rule.HasSimpleCondition {
		value := int64(rule.SimpleCondition)
		out.SimpleCondition = &value
	}
	if rule.HasConditionVarOI {
		value := int64(rule.ConditionVarOI)
		out.ConditionVariableOI = &value
	}
	if rule.HasInLibrary {
		value := int64(rule.InLibrary)
		out.InLibrary = &value
	}
	if rule.HasWatchLevel {
		value := int64(rule.WatchLevel)
		out.WatchLevel = &value
		out.WatchLevelLabel = variableEnumLabel("WATCHLEVEL", strconv.FormatInt(value, 10))
	}
	if rule.HasTraceLevel {
		value := int64(rule.TraceLevel)
		out.TraceLevel = &value
		out.TraceLevelLabel = variableEnumLabel("TRACELEVEL", strconv.FormatInt(value, 10))
	}
	if rule.HasSubstitutionTime {
		value := int64(rule.SubstitutionTime)
		out.SubstitutionTime = &value
		out.SubstitutionTimeLabel = componentRuleSubstitutionTimeLabel(value)
	}
	if rule.HasCompareValue {
		value := rule.CompareValue
		out.CompareValue = &value
	}
	if rule.HasName {
		value := rule.Name
		out.Name = &value
	}
	if rule.HasScript {
		value := rule.Script
		out.Script = &value
		out.BodyKind = "script"
	}
	if rule.HasCodeBlob && rule.CodeBlob != nil {
		out.BodyKind = "code-blob"
		out.CodeBlob = decodedCodeBlob(rule.CodeBlob)
	}
	return out
}

// componentRuleSubstitutionTimeLabel maps the stored substitution-time code to
// its label. The integer remains public because it is the serialized value; an
// unrecognized value is deliberately left unlabeled.
func componentRuleSubstitutionTimeLabel(code int64) string {
	switch code {
	case -1:
		return "use-settings"
	case 0:
		return "initial-engine"
	case 1:
		return "live-editor"
	case 2:
		return "final-engine"
	default:
		return ""
	}
}

func rawPayloadWords(values []int32) []int64 {
	if len(values) == 0 {
		return nil
	}
	out := make([]int64, len(values))
	for i, value := range values {
		out[i] = int64(value)
	}
	return out
}

// singleRawList wraps an ordered, unlabelled run of stored scalars as a
// DecodedContentRaw for a carrier whose run order is established but not a
// per-element label. It returns nil for an empty run so the carrier's raw field
// is omitted rather than emitted empty.
func singleRawList(values []int64) *DecodedContentRaw {
	if len(values) == 0 {
		return nil
	}
	return &DecodedContentRaw{Lists: []DecodedContentRawList{{Values: values}}}
}

func decodedCodeBlob(blob *payload.CodeBlob) *DecodedContentCodeBlob {
	out := &DecodedContentCodeBlob{
		Version: int64(blob.Version),
		Source:  blob.Source,
	}
	for i, value := range blob.Counts {
		out.Counts[i] = int64(value)
	}
	for i, value := range blob.Halves {
		out.Halves[i] = int64(value)
	}
	if blob.HasExtra {
		out.Extra = &DecodedContentCodeBlobExtra{
			Word1: int64(blob.Word1), Word2: int64(blob.Word2),
			Half1: int64(blob.Half1), Byte: int64(blob.Byte),
		}
	}
	out.Variables = decodedCodeBlobRefs(blob.Variables)
	out.Functions = decodedCodeBlobRefs(blob.Functions)
	out.Labels = decodedCodeBlobRefs(blob.Labels)
	for _, value := range blob.Ops {
		out.Ops = append(out.Ops, DecodedContentCodeBlobOp{
			Word: int64(value.Word), A: int64(value.A), B: int64(value.B),
			Half: int64(value.Half), Extra: int64(value.Extra),
		})
	}
	for _, value := range blob.Slots {
		out.Slots = append(out.Slots, DecodedContentCodeBlobSlot{
			Word: int64(value.Word), Half: int64(value.Half), Hi: int64(value.Hi),
		})
	}
	out.Numbers = append([]string(nil), blob.Numbers...)
	for _, value := range blob.Dates {
		out.Dates = append(out.Dates, DecodedContentCodeBlobDate{Ticks: value.Ticks, Zone: int64(value.Zone)})
	}
	for _, value := range blob.Pairs {
		out.Pairs = append(out.Pairs, [2]int64{int64(value[0]), int64(value[1])})
	}
	for _, value := range blob.Operands {
		operand := DecodedContentCodeBlobOperand{Flag: int64(value.Flag), Length: int64(value.Length), Words: rawPayloadWords(value.Words)}
		if value.HasKind {
			kind := int64(value.Kind)
			operand.Kind = &kind
			if value.Kind == 0 {
				text := value.Text
				operand.Text = &text
			}
		}
		for _, pair := range value.Pairs {
			operand.Pairs = append(operand.Pairs, DecodedContentCodeBlobPair{A: int64(pair.A), B: int64(pair.B), C: int64(pair.C), D: int64(pair.D)})
		}
		out.Operands = append(out.Operands, operand)
	}
	for _, value := range blob.Traces {
		trace := DecodedContentCodeBlobTrace{Byte: int64(value.Byte)}
		for i, word := range value.Words {
			trace.Words[i] = int64(word)
		}
		for i, half := range value.Halves {
			trace.Halves[i] = int64(half)
		}
		out.Traces = append(out.Traces, trace)
	}
	return out
}

func decodedCodeBlobRefs(values []payload.CodeBlobRef) []DecodedContentCodeBlobRef {
	if len(values) == 0 {
		return nil
	}
	out := make([]DecodedContentCodeBlobRef, 0, len(values))
	for _, value := range values {
		ref := DecodedContentCodeBlobRef{Name: value.Name, Word: int64(value.Word)}
		for i, word := range value.Words {
			ref.Words[i] = int64(word)
		}
		if value.HasRefID {
			refID := int64(value.RefID)
			ref.RefID = &refID
		}
		out = append(out, ref)
	}
	return out
}

// hyperlinkTypeLabel maps the stored hyperlink type to its label. The numeric
// values are also the values in the repository's HYPERLINK_TYPE column.
func hyperlinkTypeLabel(code int32) string {
	switch code {
	case 0:
		return "static"
	case 1:
		return "dynamic"
	case 2:
		return "none"
	case 3:
		return "internal"
	default:
		return ""
	}
}

func componentFlowTargetType(code int32) string {
	switch code {
	case 0:
		return "any"
	case 1:
		return "any-unnamed"
	case 2:
		return "any-names"
	case 3:
		return "named"
	default:
		return ""
	}
}

func anchorLabel(code int32) string {
	switch code {
	case 0:
		return "tl"
	case 1:
		return "bl"
	case 2:
		return "tr"
	case 3:
		return "br"
	default:
		return ""
	}
}
