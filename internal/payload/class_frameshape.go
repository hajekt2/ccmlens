package payload

// FrameShape and its line-segment children are the variable block owned by a
// table cell. Each child stores two nested archive objects. The first carries
// type, line type, line weight, colour and active. Type 1's second
// object carries one word; type 2's second object carries three words. An
// unseen child type fails closed instead of treating its tail as a guessed
// opaque record.

const (
	FrameShapeBase      int32 = 100
	FrameShapeVersion   int32 = 101
	FrameSegmentBase    int32 = 100
	FrameSegmentVersion int32 = 101
	frameShapeTypeRect  int32 = 0x11
	frameShapeTypeRound int32 = 0x26
	frameSegmentLine    int32 = 1
	frameSegmentCorner  int32 = 2
)

var (
	FrameShapeVersions = ClassVersion{
		Code: "CLS-043", Label: "a segmented frame shape", Supported: FrameShapeVersion,
	}
	FrameSegmentVersions = ClassVersion{
		Code: "CLS-044", Label: "a frame shape's line and corner segments", Supported: FrameSegmentVersion,
	}
)

// FrameShape is the cell-owned frame shape in block -102.
type FrameShape struct {
	Version      Version
	ShapeType    int32
	Bounds       [5]int32
	SegmentCount int32
	Segments     []FrameSegment
	End          int
}

// SideLineWeights returns the active type-1 line weights in the physical order
// left, right, top, bottom. Positions 8, 2, 1 and 4 set frame bits 1, 2, 4 and
// 8 respectively. A duplicate side with conflicting weights is not collapsed
// into a value: the caller receives that side as not established and can keep
// the semantic slice unknown.
func (s FrameShape) SideLineWeights() (weights [4]int32, present [4]bool, consistent bool) {
	consistent = true
	for _, segment := range s.Segments {
		if segment.Type != frameSegmentLine || segment.Active == 0 {
			continue
		}
		index := -1
		switch segment.Position {
		case 8:
			index = 0 // frame bit 1, left
		case 2:
			index = 1 // frame bit 2, right
		case 1:
			index = 2 // frame bit 4, top
		case 4:
			index = 3 // frame bit 8, bottom
		}
		if index < 0 {
			consistent = false
			continue
		}
		if present[index] && weights[index] != segment.Weight {
			consistent = false
			present[index] = false
			continue
		}
		weights[index] = segment.Weight
		present[index] = true
	}
	return weights, present, consistent
}

// FrameSegment is one frame-shape child. Position and the auxiliary words are
// retained raw because only the type-1 position enum is used for physical side
// ownership.
type FrameSegment struct {
	Version      Version
	Type         int32
	LineType     int32
	Weight       int32
	WeightOffset int
	Color        Color
	Active       int32
	Position     int32
	Aux1         int32
	Aux2         int32
	TailOffset   int
	End          int
}
