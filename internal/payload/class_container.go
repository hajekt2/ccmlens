package payload

import "fmt"

// ContainerRecord is the derived class of a container, and the two nested
// classes one of its children is made of.
//
// Its fields follow the stored order, named after the DXF export where it
// names them.

// A ContainerRecord is the derived part of a container, COMPTYPE 43: the region a
// document flows other components into.
//
// It has no object framing of its own, so a container payload ends on its last
// field rather than on a terminator.
type ContainerRecord struct {
	// ContainerType is the first word.
	ContainerType int32
	// NumTiles is the first word after the container type, the DXF export's
	// num-tiles value.
	NumTiles int32
	// The following fields are the clip and padding members. The Has* booleans
	// describe field presence, not the value of a stored Boolean member.
	ContainerClip        int32
	HasContainerClip     bool
	TopContainer         int32
	HasTopContainer      bool
	LabelOI              int32
	HasLabelOI           bool
	MaxWidthEnabled      int32
	HasMaxWidthEnabled   bool
	MinWidthEnabled      int32
	HasMinWidthEnabled   bool
	PercentWidthEnabled  int32
	HasPercentWidth      bool
	MaxWidth             int32
	HasMaxWidth          bool
	MinWidth             int32
	HasMinWidth          bool
	PercentWidth         int32
	HasPercentWidthValue bool
	Width                int32
	HasWidth             bool
	Height               int32
	HasHeight            bool
	StretchToChildren    int32
	HasStretchToChildren bool
	IsResponsive         int32
	HasIsResponsive      bool
	AutoResizeColumns    int32
	HasAutoResizeColumns bool
	AutoResizeRows       int32
	HasAutoResizeRows    bool
	PaddingTile          int32
	HasPaddingTile       bool
	PaddingLeft          int32
	HasPaddingLeft       bool
	PaddingRight         int32
	HasPaddingRight      bool
	PaddingTop           int32
	HasPaddingTop        bool
	PaddingBottom        int32
	HasPaddingBottom     bool
	PaddingElement       int32
	HasPaddingElement    bool
	GridPresent          int32
	HasGridPresent       bool
	// Tuples is the stored child count, and Children the child records that
	// follow it.
	Tuples   int32
	Children []ContainedItem
	// Grid is the container's grid, present when the flag before it is set.
	Grid *Grid
	// Name is the string the class ends with.
	Name string
	// HasName is false when the version ends the class before it.
	HasName bool
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset the reader reached.
	End int
}

// Version thresholds for the fields that follow, against the drawing-object
// version.
const (
	containerRecordGroupBefore            int32 = -154
	containerRecordLabelOIBefore          int32 = -158
	containerRecordSizeBefore             int32 = -160
	containerRecordNestedBefore           int32 = -163
	containerRecordPercentWidthBefore     int32 = -169
	containerRecordResponsiveWindowFrom   int32 = -178
	containerRecordAutoResizeBefore       int32 = -174
	containerRecordResponsiveLegacyBefore int32 = -178
	containerRecordNameBefore             int32 = -179
)

// ReadContainerRecord reads the derived part of a container.
func ReadContainerRecord(c *Cursor, baseVersion int32) ContainerRecord {
	return readContainerRecordFast(c, baseVersion)
}

// A ContainedItem is one child of a container: the tuple type word and the
// contained reference that follows it.
//
// The container stores a count followed by that many children. The reference
// is base 100 version 101, and its first field is a nested contained-object
// properties record at base 100 version 107. This record carries no component
// class selector of its own; the enclosing component's COMPTYPE selects the
// component class before its reference list is read.
type ContainedItem struct {
	// TupleType is the child's type word.
	TupleType int32
	// Version is the contained reference's own version.
	Version Version
	// Props is the contained-object properties nested as its first field.
	Props ContainedObjProps
	// Field1 is an uninterpreted stored word.
	Field1 int32
	// AttachedObject is the presence word after Field1.
	AttachedObject int32
	// RefVersion, ObjectOI and PageOI are the drawing-object reference stored
	// when the attached-object flag is set.
	RefVersion Version
	ObjectOI   int32
	PageOI     int32
}

// A ContainedObjProps is the geometry and flow properties of a contained
// object. Its two plain fields precede blocks 102 to 107.
type ContainedObjProps struct {
	Version             Version
	X                   int32
	Y                   int32
	FixedWidth          int32
	FixedHeight         int32
	PercentWidth        int32
	PercentHeight       int32
	HasSizeProperties   bool
	ZIndex              int32
	HasZIndex           int32
	HasZIndexProperties bool
	HasMinWidth         int32
	HasMaxWidth         int32
	MinWidth            int32
	MaxWidth            int32
	HasWidthBounds      bool
}

// The class bases of a container's child records, and the smallest a child can
// be: two version words, five fields and two terminators.
const (
	ContainedItemBase     int32 = 100
	ContainedObjPropsBase int32 = 100
	containTupleMinBytes        = 36
)

// Validate checks the container relationships that are intrinsic to the
// sequential records.
func (d ContainerRecord) Validate() error {
	if d.ContainerType == 0 {
		if d.Grid != nil {
			return fmt.Errorf("vertical-span container unexpectedly carries a grid")
		}
		if len(d.Children) != 0 {
			return fmt.Errorf("vertical-span container unexpectedly carries contained references")
		}
		return nil
	}
	if d.ContainerType != 4 {
		return fmt.Errorf("container type %d is not recognized", d.ContainerType)
	}
	if d.Grid == nil {
		return fmt.Errorf("grid-layout container does not carry a grid")
	}

	assigned, err := d.Grid.Validate(len(d.Children))
	if err != nil {
		return err
	}
	for _, ref := range d.Children {
		if err := ref.Validate(); err != nil {
			return err
		}
	}
	if assigned != len(d.Children) {
		return fmt.Errorf("contained-reference count does not equal the assigned logical-cell count")
	}
	return nil
}

// Validate checks the Boolean flags and the conditional drawing-object
// reference owned by one contained reference.
func (r ContainedItem) Validate() error {
	if r.TupleType != 0 {
		return fmt.Errorf("a container tuple whose type is not a contained reference")
	}
	if r.Props.HasSizeProperties &&
		(!isStoredBoolean(r.Props.FixedWidth) || !isStoredBoolean(r.Props.FixedHeight)) {
		return fmt.Errorf("contained-reference fixed-size flag is not a boolean")
	}
	if r.Props.HasZIndexProperties && !isStoredBoolean(r.Props.HasZIndex) {
		return fmt.Errorf("contained-reference z-index flag is not a boolean")
	}
	if r.Props.HasWidthBounds &&
		(!isStoredBoolean(r.Props.HasMinWidth) || !isStoredBoolean(r.Props.HasMaxWidth)) {
		return fmt.Errorf("contained-reference width-bound flag is not a boolean")
	}
	if !isStoredBoolean(r.AttachedObject) {
		return fmt.Errorf("contained-reference attached-object flag is not a boolean")
	}
	if r.AttachedObject == 0 {
		return nil
	}
	if r.ObjectOI == 0 {
		return fmt.Errorf("contained-reference object OI is zero")
	}
	if r.PageOI == 0 {
		return fmt.Errorf("contained-reference page OI is zero")
	}
	return nil
}
