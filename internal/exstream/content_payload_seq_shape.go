package exstream

import (
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The shape family covers the two component types that carry a shape derived
// record: a page shape and a library shape.
func init() {
	registerSequentialAdapter(2, adaptShape)
	registerSequentialAdapter(20, adaptShape)
}

var shapeTypeNames = [...]string{
	"misc", "circle", "bullet", "sbullet", "diamond", "arrow", "sarrow",
	"darrow", "dlarrow", "linearrow", "parallel", "plus", "rightangle",
	"trapezoid", "rdrect", "check", "triangle", "rect", "poly5", "poly6",
	"poly7", "poly8", "poly9", "poly10", "multigon", "multistar",
	"half-circle", "half-moon", "quarter-circle", "eighth-circle", "tab",
	"rdleft", "rdright", "bevel", "arrowleft", "arrowdown", "arrowup",
	"bezier",
}

// The shape family's adapter, COMPTYPE 2 and 20.
//
// A shape's derived record holds a closed flag, the outline, the same
// outline again as the design geometry, that geometry's bounding rectangle, the
// shape selector, the straightness result and the four endpoint settings.
// Everything else a shape reports - its identity, its rectangle, its pen and
// brush, its angle - is the base record, which every family shares.
//
// This file also holds the presentation and rectangle helpers the image and
// text-frame adapters use, because the three families report the same header
// under three different field sets and one reading of it is worth more than
// three.

// The two entry points the shared decoder calls for a shape.
//
// They name the format and say what a failure would mean, and that is all: the
// decode itself is adaptShape, which runs on the single sequential read
// decodeSequentialComponent already has in hand. Reading the payload a second time
// here to reach the same answer would be paid on every row, and on large
// payloads that is not free.
//
// A payload the reader cannot consume exactly keeps this reason and stays
// unknown, which is the fail-closed half of the same rule.
func decodeComponentShapePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48"
	result.Reason = shapeSequentialStopReason
	return result
}

func decodeLibraryComponentShapePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-library-component-0xffffff48-shape"
	result.Reason = shapeSequentialStopReason
	return result
}

const shapeSequentialStopReason = "the implemented shape classes did not consume the payload exactly"

// adaptShape maps a shape's sequential read onto the decode result.
func adaptShape(got payload.Component, a *sequentialDecode) {
	if got.Poly == nil {
		return
	}
	h := got.Header
	shape := a.result.Shape
	if shape == nil {
		shape = &DecodedContentShape{}
		a.result.Shape = shape
	}
	adaptDecodedComponent(got, a)

	a.ownString(&shape.Name, h.ReferenceName, h.HasReferenceName)
	a.ownInt64(&shape.RefID, int64(h.RefID), h.BaseComplete)
	adaptShapeType(*got.Poly, shape)
	adaptShapeGeometry(*got.Poly, h, a, shape)
	adaptShapeEndpoints(*got.Poly, a, shape)
	adaptShapeStraightness(*got.Poly, shape)
	appearance := appearanceFromHeader(h)
	a.ownAppearance(shapeAppearanceFields(shape), appearance)
	a.ownAppearanceBrush(shapeAppearanceFields(shape), appearance, false)
	// ignore-shape-angle is a DXF attribute, not a member stored in CONTENT. The header's ignore-relative flag is a different attribute. Keep
	// this field unknown rather than deriving it from the angle or another
	// correlated value.
	shape.IgnoreShapeAngle = ReportedUnknown[bool]("ignore-shape-angle is not stored in CONTENT")
}

// adaptShapeType owns the shape-selector member. The numeric code remains
// alongside the label so an unrecognized format extension is not silently
// converted to a nearby shape.
func adaptShapeType(poly payload.PolygonRecord, shape *DecodedContentShape) {
	if !poly.HasShapeType {
		shape.ShapeType = ReportedUnknown[string]("shape selector is not serialized for this base version")
		return
	}
	code := int64(poly.ShapeType)
	shape.ShapeTypeCode = &code
	if poly.ShapeType < 0 || int(poly.ShapeType) >= len(shapeTypeNames) {
		shape.ShapeType = ReportedUnknown[string]("shape selector code has no stored label")
		return
	}
	shape.ShapeType = ReportedDecoded(shapeTypeNames[poly.ShapeType])
}

// adaptShapeStraightness owns the stored straightness boolean. It is stored
// as exactly 0 or 1, so other words are retained by the sequential reader but
// are not coerced into a Boolean result.
func adaptShapeStraightness(poly payload.PolygonRecord, shape *DecodedContentShape) {
	if !poly.HasAllStraight {
		shape.AllStraight = ReportedUnknown[bool]("straightness result is not serialized for this base version")
		return
	}
	switch poly.AllStraight {
	case 0, 1:
		value := poly.AllStraight == 1
		shape.AllStraight = ReportedDecoded(value)
	default:
		shape.AllStraight = ReportedUnknown[bool]("straightness result is not a Boolean")
	}
}

// adaptShapeGeometry owns the shape's kind, closed state, outline and
// rectangle.
//
// The kind is the relation between two records the reader has both of: a shape
// whose outline is the four-corner path of its own bounding rectangle is the
// rectangle is reported as shape="rect" with a dlg:rect child and no point
// list, and anything else is shape="misc" with the list. Nothing is searched
// for and nothing is compared with a literal coordinate.
func adaptShapeGeometry(poly payload.PolygonRecord, h payload.DrawingObjectHeader, a *sequentialDecode, shape *DecodedContentShape) {
	closed, ok := poly.IsClosed()
	if !ok {
		shape.GeometryStatus = "unknown"
		shape.GeometryReason = "the shape's closed flag is not a boolean"
		shape.Kind = ReportedUnknown[string](shape.GeometryReason)
		return
	}
	rectangle := poly.IsRectangle(h.Rect)
	shape.GeometryStatus = "decoded"
	shape.GeometryReason = ""
	a.ownBool(&shape.Closed, closed, true)
	switch {
	case rectangle:
		shape.Kind = ReportedDecoded("rect")
		// The corner path is what proved the rectangle rather than a second
		// geometry to report, which is how the rectangle form splits as well.
		shape.Points = nil
		adaptComponentRect(h, a)
	default:
		shape.Kind = ReportedDecoded("misc")
		if h.Angle != 0 && h.Angle != 90 {
			shape.GeometryStatus = "unknown"
			shape.GeometryReason = fmt.Sprintf("shape point projection for current-angle %d is not established", h.Angle)
			shape.Points = nil
			return
		}
		points := poly.Points
		if h.Angle == 90 {
			points = rotatedShapePoints(h.Rect, points)
		}
		a.ownPoints(&shape.Points, points)
		a.result.Rect = ReportedUnknown[DecodedContentRect]("misc shape uses point geometry")
	}
}

// rotatedShapePoints rotates a shape outline by 90 degrees. It emits the
// transformed outline with the same direction and integer truncation.
func rotatedShapePoints(r payload.Rect, points []payload.Point) []payload.Point {
	centerX := float64(int64(r.Left)+int64(r.Right)) / 2
	centerY := float64(int64(r.Top)+int64(r.Bottom)) / 2
	rotated := make([]payload.Point, len(points))
	for i, point := range points {
		rotated[i] = payload.Point{
			X: int32(math.Trunc(centerX + (float64(point.Y) - centerY))),
			Y: int32(math.Trunc(centerY - (float64(point.X) - centerX))),
		}
	}
	return rotated
}

// ownPoints owns an outline.
func (a *sequentialDecode) ownPoints(target *[]DecodedContentPoint, points []payload.Point) {
	owned := decodedPoints(points)
	*target = owned
}

// adaptShapeEndpoints owns the four endpoint settings.
//
// The two sizes are stored and reported as stored. The endpoint type has no
// established stored labels: a zero type word is mapped to none and anything
// else leaves the slice unknown rather than inventing a label.
func adaptShapeEndpoints(poly payload.PolygonRecord, a *sequentialDecode, shape *DecodedContentShape) {
	if poly.BeginPointType != 0 || poly.EndPointType != 0 {
		shape.EndpointStatus = "unknown"
		shape.EndpointReason = "endpoint type is not one the named exports cover"
		return
	}
	shape.EndpointStatus = "decoded"
	shape.EndpointReason = ""
	a.ownString(&shape.BeginPointType, "none", true)
	a.ownString(&shape.EndPointType, "none", true)
	a.ownInt64(&shape.BeginPointSize, int64(poly.BeginPointSize), true)
	a.ownInt64(&shape.EndPointSize, int64(poly.EndPointSize), true)
	a.ownString(&shape.EndpointUnit, "lu", true)
}

func decodedPoints(points []payload.Point) []DecodedContentPoint {
	if len(points) == 0 {
		return nil
	}
	out := make([]DecodedContentPoint, len(points))
	for i, p := range points {
		out[i] = DecodedContentPoint{X: int64(p.X), Y: int64(p.Y)}
	}
	return out
}

// adaptDecodedComponent settles the whole-result fields every shared family has.
//
// It runs only where the reader consumed the payload exactly -
// decodeSequentialComponent does not call an adapter otherwise - so the family
// decode succeeded by exact consumption of the payload. Status is set rather
// than arbitrated: it is the verdict the sequential reader reached.
func adaptDecodedComponent(got payload.Component, a *sequentialDecode) {
	a.result.Status = "decoded"
	a.result.Reason = ""
	a.result.RejectionReason = ""
	if a.result.Encoding == "" {
		a.result.Encoding = "utf-16le"
	}
	a.result.Appearance = a.ownComponentAppearance(got.Header)
}

// adaptComponentRect owns the component's bounding rectangle.
//
// The base record stores the rectangle, a second rectangle for the object's
// design geometry, and four corner points. The corner envelope has to reproduce
// the rectangle for it to be the object's bounds rather than a transform of
// them; the serialized order is not fixed across the supported record forms. The design
// rectangle is a field in its own right and is not required to agree, because a
// resized object is exactly where the two differ.
func adaptComponentRect(h payload.DrawingObjectHeader, a *sequentialDecode) {
	if !cornersReproduceRect(h) {
		a.result.Rect = ReportedUnknown[DecodedContentRect]("component rectangle coordinate copies do not agree")
		return
	}
	a.result.Rect = ReportedDecoded(decodedRect(h.Rect))
}

// cornersReproduceRect reports whether the corner envelope has exactly the
// rectangle's stored extents. The format stores the same four corners in more
// than one supported order, so order is not a fixed invariant.
func cornersReproduceRect(h payload.DrawingObjectHeader) bool {
	if h.Rect.Right < h.Rect.Left || h.Rect.Bottom < h.Rect.Top {
		return false
	}
	return h.CornersMatchRect()
}

func decodedRect(r payload.Rect) DecodedContentRect {
	return DecodedContentRect{
		Left: int64(r.Left), Top: int64(r.Top),
		Right: int64(r.Right), Bottom: int64(r.Bottom), Unit: "lu",
	}
}

// decodedColor renders a nested colour object as the contract's colour.
//
// The selector is the same one the table decoder reads: zero is a direct BGR
// value and 50 a repository NAMED_COLOR identifier. Anything else is a colour
// this package cannot name, and says so.
func decodedColor(c payload.Color) (DecodedContentColor, bool) {
	switch c.Selector {
	case 0:
		if c.Value > 0x00ffffff {
			return DecodedContentColor{}, false
		}
		return DecodedContentColor{Kind: "rgb", RGB: &DecodedContentRGB{
			Red: int64(c.Red()), Green: int64(c.Green()), Blue: int64(c.Blue()),
		}}, true
	case 50:
		if c.Value == 0 {
			return DecodedContentColor{}, false
		}
		return DecodedContentColor{Kind: "named-color", NamedColorOI: int64(c.Value)}, true
	default:
		return DecodedContentColor{}, false
	}
}

// A componentAppearance is the presentation block as the base record stores it,
// before it is written into whichever of the family structs carries it.
type componentAppearance struct {
	LockProportions         bool
	HasLockProportions      bool
	Dynamic                 int64
	CurrentAngle            int64
	PositionRelativeToAbove int64
	Pen                     bool
	PenStyle                string
	PenColor                DecodedContentColor
	HasPen, HasPenColor     bool
	PenWidth                int64
	HasPenWidth             bool
	Brush                   bool
	BrushFillColor          DecodedContentColor
	HasBrush, HasBrushColor bool
}

// Pen and brush enable flags and styles, as the base record stores them. The
// style word is the pen style, where zero is a solid pen and -1 the null pen the
// format stores when the pen is off.
const (
	componentPenStyleSolid int32 = 0
	componentPenStyleNone  int32 = -1
	componentMaxPenWidth   int32 = 1 << 16
)

func appearanceFromHeader(h payload.DrawingObjectHeader) componentAppearance {
	out := componentAppearance{
		LockProportions:         h.ProportionalResize == 1,
		HasLockProportions:      h.ProportionalResize == 0 || h.ProportionalResize == 1,
		Dynamic:                 int64(h.Dynamic),
		CurrentAngle:            int64(h.Angle),
		PositionRelativeToAbove: int64(h.RelativePositionMode),
		PenWidth:                int64(h.PenWidth),
	}
	switch {
	case h.PenOn == 1 && h.PenStyle == componentPenStyleSolid:
		out.Pen, out.PenStyle, out.HasPen = true, "solid", true
	case h.PenOn == 0 && h.PenStyle == componentPenStyleNone:
		out.Pen, out.PenStyle, out.HasPen = false, "none", true
	}
	out.PenColor, out.HasPenColor = decodedColor(h.PenColor)
	out.HasPenWidth = h.PenWidth > 0 && h.PenWidth <= componentMaxPenWidth
	if h.BrushOn == 0 || h.BrushOn == 1 {
		out.Brush, out.HasBrush = h.BrushOn == 1, true
	}
	out.BrushFillColor, out.HasBrushColor = decodedColor(h.BrushColor)
	return out
}

// appearanceFields addresses one family struct's copy of the presentation
// block. The three appearance families carry the same fields under the same JSON names
// in three different structs, so the fields are reached by pointer rather than
// written three times.
type appearanceFields struct {
	prefix          string
	lockProportions *Reported[bool]
	dynamic         *Reported[int64]
	angle           *Reported[int64]
	angleUnit       *string
	position        *Reported[int64]
	pen             *Reported[bool]
	penStyle        *string
	penColor        *Reported[DecodedContentColor]
	penWidth        *Reported[int64]
	penWidthUnit    *string
	brush           *Reported[bool]
	brushColor      *Reported[DecodedContentColor]
}

// ownAppearance owns the presentation fields every shared family carries.
func (a *sequentialDecode) ownAppearance(f appearanceFields, from componentAppearance) {
	if from.HasLockProportions {
		*f.lockProportions = ReportedDecoded(from.LockProportions)
	} else {
		*f.lockProportions = ReportedUnknown[bool]("component lock-proportions value is not boolean")
	}
	*f.dynamic = ReportedDecoded(from.Dynamic)
	*f.angle, *f.angleUnit = ReportedDecoded(from.CurrentAngle), "degrees"
	*f.position = ReportedDecoded(from.PositionRelativeToAbove)

	if from.HasPen {
		*f.pen = ReportedDecoded(from.Pen)
		a.ownString(f.penStyle, from.PenStyle, true)
	} else {
		*f.pen = ReportedUnknown[bool]("component pen enabled/style values are not recognized")
	}
	if from.HasPenColor {
		*f.penColor = ReportedDecoded(from.PenColor)
	} else {
		*f.penColor = ReportedUnknown[DecodedContentColor]("component pen colour selector is not recognized")
	}
	if from.HasPenWidth {
		*f.penWidth, *f.penWidthUnit = ReportedDecoded(from.PenWidth), "lu"
	} else {
		*f.penWidth = ReportedUnknown[int64]("component pen width is out of range")
	}
}

// ownAppearanceBrush owns the two brush fields, which only the families that
// report a brush call.
//
// withDisabledColor keeps one deliberate difference between the two surfaces
// that report this block. The shape struct withholds the brush colour while the
// brush is off, calling that slice unknown; the shared appearance block reports
// the stored colour either way, because the bytes are there and the attribute
// carries it regardless.
func (a *sequentialDecode) ownAppearanceBrush(f appearanceFields, from componentAppearance, withDisabledColor bool) {
	if !from.HasBrush {
		*f.brush = ReportedUnknown[bool]("component brush enabled value is not recognized")
		*f.brushColor = ReportedUnknown[DecodedContentColor]("component brush enabled value is not recognized")
		return
	}
	*f.brush = ReportedDecoded(from.Brush)
	switch {
	case !from.Brush && !withDisabledColor:
		*f.brushColor = ReportedUnknown[DecodedContentColor]("shape brush is disabled")
	case from.HasBrushColor:
		*f.brushColor = ReportedDecoded(from.BrushFillColor)
	default:
		*f.brushColor = ReportedUnknown[DecodedContentColor]("component brush colour selector is not recognized")
	}
}

// ownComponentAppearance builds the shared appearance block. It is arbitrated
// under its own names so that a family that reports the same value twice
// cannot report it two different ways.
func (a *sequentialDecode) ownComponentAppearance(h payload.DrawingObjectHeader) *DecodedContentAppearance {
	out := a.result.Appearance
	if out == nil {
		out = &DecodedContentAppearance{}
	}
	from := appearanceFromHeader(h)
	fields := appearanceFields{
		prefix:          "appearance.",
		lockProportions: &out.LockProportions,
		dynamic:         &out.Dynamic,
		angle:           &out.CurrentAngle,
		angleUnit:       &out.CurrentAngleUnit,
		position:        &out.PositionRelativeAbove,
		pen:             &out.Pen,
		penStyle:        &out.PenStyle,
		penColor:        &out.PenColor,
		penWidth:        &out.PenWidth,
		penWidthUnit:    &out.PenWidthUnit,
		brush:           &out.Brush,
		brushColor:      &out.BrushFillColor,
	}
	a.ownAppearance(fields, from)
	a.ownAppearanceBrush(fields, from, true)
	a.result.AppearanceStatus = "decoded"
	if out.Pen.Status != "decoded" || out.PenColor.Status != "decoded" ||
		out.PenWidth.Status != "decoded" || out.Brush.Status != "decoded" ||
		out.BrushFillColor.Status != "decoded" {
		a.result.AppearanceStatus = "partial"
	}
	return out
}

func shapeAppearanceFields(shape *DecodedContentShape) appearanceFields {
	return appearanceFields{
		prefix:          "shape.",
		lockProportions: &shape.LockProportions,
		dynamic:         &shape.Dynamic,
		angle:           &shape.CurrentAngle,
		angleUnit:       &shape.CurrentAngleUnit,
		position:        &shape.PositionRelativeToAbove,
		pen:             &shape.Pen,
		penStyle:        &shape.PenStyle,
		penColor:        &shape.PenColor,
		penWidth:        &shape.PenWidth,
		penWidthUnit:    &shape.PenWidthUnit,
		brush:           &shape.Brush,
		brushColor:      &shape.BrushFillColor,
	}
}
