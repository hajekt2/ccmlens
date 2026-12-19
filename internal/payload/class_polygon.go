package payload

// PolygonRecord is the derived class of a shape. Its fields follow the stored
// layout.

// A PolygonRecord is the derived part of a shape, COMPTYPE 2: a line, rectangle,
// ellipse or free path.
//
// Two things about it are unusual. Its point count is a half word, which is the
// third place in this format where a field narrower than a word breaks
// alignment for everything after it. And its version word is at the *end* of
// the object rather than the start, read the same optional way as elsewhere,
// which is what decides whether a terminator follows.
type PolygonRecord struct {
	Version Version
	// Closed is the first field: whether the outline closes back on its first
	// point.
	Closed int32
	// Points is the shape's outline and DesignPoints the second copy stored after
	// it, the pair the resized and unresized geometry live in.
	Points, DesignPoints []Point
	// Box is the four coordinates stored after the point lists: the design
	// points' own bounding rectangle.
	Box Rect
	// ShapeType is the stored shape selector.
	ShapeType    int32
	HasShapeType bool
	// AllStraight is the stored all-straight flag.
	AllStraight    int32
	HasAllStraight bool
	// BeginPointType, BeginPointSize, EndPointType and EndPointSize are the
	// endpoint settings, stored in the order type, type, size, size. In each pair
	// the first stored member is the begin one.
	BeginPointType, BeginPointSize int32
	EndPointType, EndPointSize     int32
	// End is the offset after the object's terminator.
	End         int
	objectStart int
}

// PolygonRecordBase is the class base, and polygonRecordVersionBelow the value its
// trailing word must be under to be a version.
const (
	PolygonRecordBase         int32 = -101
	polygonRecordVersionBelow int32 = -100
)

// Version thresholds for the fields that follow, against the drawing-object
// version.
const (
	polygonRecordShapeTypeBefore   int32 = -6
	polygonRecordAllStraightBefore int32 = -27
	polygonRecordTailBefore        int32 = -92
)

// IsClosed reports the outline's closed state, and whether the field holds a
// value that is a closed state at all.
func (p PolygonRecord) IsClosed() (bool, bool) {
	if p.Closed != 0 && p.Closed != 1 {
		return false, false
	}
	return p.Closed == 1, true
}

// IsRectangle reports whether the outline is the closed four-corner path of
// rect, in the order the archive stores those corners: bottom-left, top-left,
// top-right, bottom-right.
//
// That is the whole distinction DXF draws between a shape="rect" with a
// dlg:rect child and a shape="misc" with a point list, and it is a property of
// the two records rather than a search: a rectangle stores its rectangle twice,
// once as the object's bounds and once as the outline.
func (p PolygonRecord) IsRectangle(rect Rect) bool {
	if closed, ok := p.IsClosed(); !ok || !closed || len(p.Points) != 4 {
		return false
	}
	corners := [4]Point{
		{X: rect.Left, Y: rect.Bottom},
		{X: rect.Left, Y: rect.Top},
		{X: rect.Right, Y: rect.Top},
		{X: rect.Right, Y: rect.Bottom},
	}
	for i, corner := range corners {
		if p.Points[i] != corner {
			return false
		}
	}
	return true
}
