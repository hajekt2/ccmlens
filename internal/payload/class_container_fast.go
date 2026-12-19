package payload

// The direct container reader for repository and package reads. It reads the
// stored fields the container declaration lists, without building a decoded
// value tree.

const logicalCellVersionAfter int32 = 0x65

const (
	logicalCellDiscardFrom     int32 = 0x66
	logicalCellDiscardSpan     int32 = 2
	logicalCellDimensionsAfter int32 = 0x66
	logicalCellColorAfter      int32 = 0x68
	logicalCellVisibilityFrom  int32 = 0x6a
	logicalCellVisibilitySpan  int32 = 3
	logicalCellObjectAfter     int32 = 0x6a
	logicalCellField3After     int32 = 0x6b
	logicalCellVisibilityAfter int32 = 0x6c
	logicalCellField5After     int32 = 0x6d
	logicalCellField6After     int32 = 0x6e
	logicalCellNameAfter       int32 = 0x6f
)

func readContainerRecordFast(c *Cursor, baseVersion int32) ContainerRecord {
	var d ContainerRecord
	read := func(value *int32, present *bool) {
		*value = c.I32()
		*present = c.Err() == nil
	}

	d.ContainerType = c.I32()                     // ContainerType.
	d.NumTiles = c.I32()                          // NumTiles.
	read(&d.PaddingElement, &d.HasPaddingElement) // PaddingElement.
	read(&d.TopContainer, &d.HasTopContainer)     // TopContainer.
	read(&d.PaddingLeft, &d.HasPaddingLeft)       // PaddingLeft.
	read(&d.PaddingRight, &d.HasPaddingRight)     // PaddingRight.
	read(&d.PaddingTop, &d.HasPaddingTop)         // PaddingTop.
	read(&d.PaddingBottom, &d.HasPaddingBottom)   // PaddingBottom.
	d.Tuples = c.I32()
	if c.Err() != nil {
		return d
	}
	if d.Tuples < 0 || int64(d.Tuples)*containTupleMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return d
	}
	d.Children = make([]ContainedItem, 0, d.Tuples)
	for i := int32(0); i < d.Tuples && c.Ok(); i++ {
		d.Children = append(d.Children, readContainTupleFast(c))
	}
	if c.Err() != nil {
		d.Stopped = "container tuple"
		return d
	}
	if baseVersion < containerRecordGroupBefore {
		read(&d.ContainerClip, &d.HasContainerClip)     // ContainerClip.
		read(&d.MinWidthEnabled, &d.HasMinWidthEnabled) // MinWidthEnabled.
		read(&d.MinWidth, &d.HasMinWidth)               // MinWidth.
		read(&d.MaxWidthEnabled, &d.HasMaxWidthEnabled) // MaxWidthEnabled.
		read(&d.MaxWidth, &d.HasMaxWidth)               // MaxWidth.
		read(&d.PaddingTile, &d.HasPaddingTile)         // PaddingTile.
		read(&d.PaddingLeft, &d.HasPaddingLeft)         // PaddingLeft.
		read(&d.PaddingRight, &d.HasPaddingRight)       // PaddingRight.
		read(&d.PaddingTop, &d.HasPaddingTop)           // PaddingTop.
		read(&d.PaddingBottom, &d.HasPaddingBottom)     // PaddingBottom.
	}
	if baseVersion < containerRecordLabelOIBefore {
		read(&d.LabelOI, &d.HasLabelOI) // LabelOI.
	}
	if baseVersion < containerRecordSizeBefore {
		read(&d.Width, &d.HasWidth)                         // Width.
		read(&d.Height, &d.HasHeight)                       // Height.
		read(&d.StretchToChildren, &d.HasStretchToChildren) // StretchToChildren.
	}
	if baseVersion < containerRecordNestedBefore {
		// The grid, behind a flag of its own.
		//
		// The flag is the container's own field: when set, a grid record follows at
		// base 100 with a version, row, column and cell counts, a row-major backbone,
		// and a counted list of logical-cell records. readGridFast reads the complete
		// nested record.
		read(&d.GridPresent, &d.HasGridPresent)
		if d.GridPresent != 0 {
			grid := readGridFast(c)
			d.Grid = &grid
			if c.Err() != nil {
				d.Stopped = grid.Stopped
				if d.Stopped == "" {
					d.Stopped = "container grid"
				}
				return d
			}
		}
	}
	if baseVersion < containerRecordPercentWidthBefore {
		read(&d.PercentWidthEnabled, &d.HasPercentWidth) // PercentWidthEnabled.
		read(&d.PercentWidth, &d.HasPercentWidthValue)   // PercentWidth.
	}
	if uint32(baseVersion-containerRecordResponsiveWindowFrom) < 5 {
		read(&d.IsResponsive, &d.HasIsResponsive) // IsResponsive.
	}
	if baseVersion < containerRecordAutoResizeBefore {
		read(&d.AutoResizeColumns, &d.HasAutoResizeColumns) // AutoResizeColumns.
		read(&d.AutoResizeRows, &d.HasAutoResizeRows)       // AutoResizeRows.
	}
	if baseVersion < containerRecordResponsiveLegacyBefore {
		read(&d.IsResponsive, &d.HasIsResponsive) // IsResponsive.
	}
	if baseVersion < containerRecordNameBefore {
		d.Name = c.Text()
		d.HasName = c.Err() == nil
	}
	if c.Err() == nil {
		d.End = c.At()
	}
	return d
}

func readContainTupleFast(c *Cursor) ContainedItem {
	var r ContainedItem
	r.TupleType = c.I32()
	if r.TupleType != 0 {
		c.FailWith(ErrMismatch, "a container tuple whose type is not a contained reference")
		return r
	}
	obj := readObjectValue(c, ContainedItemBase)
	r.Version = obj.Version
	RequireVersion(c, ContainedItemVersions, obj.Version)
	r.Props = readContainedObjPropsFast(c)
	r.Field1 = c.I32()
	r.AttachedObject = c.I32()
	if r.AttachedObject != 0 {
		// The object is a drawing-object reference: a version, two words and a
		// terminator at base 100.
		ref := readObjectValue(c, ContainedItemBase)
		r.RefVersion = ref.Version
		RequireVersion(c, DrawingObjectRefVersions, ref.Version)
		r.ObjectOI = c.I32()
		r.PageOI = c.I32()
		ref.End()
	}
	obj.End()
	return r
}

func readContainedObjPropsFast(c *Cursor) ContainedObjProps {
	obj := readObjectValue(c, ContainedObjPropsBase)
	p := ContainedObjProps{Version: obj.Version}
	RequireVersion(c, ContainedObjPropsVersions, obj.Version)
	p.X = c.I32()
	p.Y = c.I32()
	if _, present := obj.Block(16); present { // 102
		p.FixedWidth = c.I32()
		p.FixedHeight = c.I32()
		p.PercentWidth = c.I32()
		p.PercentHeight = c.I32()
		p.HasSizeProperties = c.Err() == nil
	}
	if _, present := obj.Block(8); present { // 103
		p.ZIndex = c.I32()
		p.HasZIndex = c.I32()
		p.HasZIndexProperties = c.Err() == nil
	}
	if _, present := obj.Block(16); present { // 104
		p.HasMinWidth = c.I32()
		p.HasMaxWidth = c.I32()
		p.MinWidth = c.I32()
		p.MaxWidth = c.I32()
		p.HasWidthBounds = c.Err() == nil
	}
	obj.End()
	return p
}

func readGridFast(c *Cursor) Grid {
	var g Grid
	outer := readObjectValue(c, GridContainerBase)
	RequireVersion(c, GridContainerVersions, outer.Version)
	g.Version = outer.Version

	inner := readObjectValue(c, GridStructureBase)
	RequireVersion(c, GridStructureVersions, inner.Version)
	g.StructureVersion = inner.Version
	version := int32(g.StructureVersion)

	g.Rows = c.I32()
	g.Columns = c.I32()
	g.NextCellID = c.I32()
	if c.Err() != nil {
		g.Stopped = "grid counts"
		return g
	}
	if g.Rows < 0 || g.Columns < 0 {
		c.Fail(ErrMismatch)
		g.Stopped = "grid counts"
		return g
	}
	backboneCount := int64(g.Rows) * int64(g.Columns)
	if backboneCount > int64(1<<31-1) || backboneCount > int64(c.Remaining())/4 {
		c.Fail(ErrMismatch)
		g.Stopped = "grid counts"
		return g
	}
	g.Backbone = readWordList(c, int32(backboneCount))

	if count, ok := readListCount(c, gridCellMinBytes); ok {
		g.Cells = make([]GridEntry, 0, count)
		for i := int32(0); i < count && c.Ok(); i++ {
			var e GridEntry
			e.ID = c.I32()
			e.Cell = readLogicalCellFast(c, version)
			g.Cells = append(g.Cells, e)
		}
	}
	if c.Err() != nil {
		g.Stopped = "grid cell"
		if n := len(g.Cells); n > 0 && g.Cells[n-1].Cell.Stopped != "" {
			g.Stopped = g.Cells[n-1].Cell.Stopped
		}
		return g
	}

	inner.End()
	outer.End()
	return g
}

func readLogicalCellFast(c *Cursor, version int32) LogicalCell {
	cell := LogicalCell{RawWords: make([]LogicalCellRawWord, 0, 6)}
	word := func(index int) int32 {
		streamOffset := c.At()
		value := c.I32()
		cell.RawWords = append(cell.RawWords, LogicalCellRawWord{
			Index:        index,
			StreamOffset: streamOffset,
			Value:        value,
		})
		return value
	}
	obj := objectAtValue(c, LogicalCellBase, Version(LogicalCellBase), c.At())
	if version > logicalCellVersionAfter {
		// The version the cell stores replaces the one it was handed, and every
		// gate below tests the replacement.
		obj = readObjectValue(c, LogicalCellBase)
		version = int32(obj.Version)
	}
	cell.Version = obj.Version
	RequireVersion(c, LogicalCellVersions, obj.Version)

	cell.ChildIndex = c.I32()
	cell.VerticalSpan = c.I32()
	cell.HorizontalSpan = c.I32()
	cell.StartRow = c.I32()
	cell.StartColumn = c.I32()
	cell.Field1 = word(1)
	cell.Field2 = word(2)
	cell.PaddingLeft = c.I32()
	cell.PaddingRight = c.I32()
	cell.PaddingTop = c.I32()
	cell.PaddingBottom = c.I32()
	cell.Alignment = c.I32()
	if uint32(version-logicalCellDiscardFrom) < uint32(logicalCellDiscardSpan) {
		// Two stored words whose meaning is not established.
		c.Skip(8)
	}
	if version > logicalCellDimensionsAfter {
		cell.Width = c.I32()
		cell.Height = c.I32()
		cell.HasDimensions = c.Err() == nil
	}
	if version > logicalCellColorAfter {
		cell.Brush = c.I32()
		cell.BrushFillColor = ReadColor(c)
		cell.HasBrushProperties = c.Err() == nil
	}
	if uint32(version-logicalCellVisibilityFrom) < uint32(logicalCellVisibilitySpan) {
		cell.HideOnSmallScreens = c.I32()
		cell.HasVisibility = c.Err() == nil
	}
	if version > logicalCellObjectAfter {
		// A flag, and behind a non-zero one a drawing object's metadata. A
		// non-zero flag stops the read.
		if c.I32() != 0 {
			cell.Stopped = "the drawing object metadata in a grid cell"
			c.Fail(ErrMismatch)
			return cell
		}
	}
	if version > logicalCellField3After {
		cell.Field3 = word(3)
		cell.Field4 = word(4)
	}
	if version > logicalCellVisibilityAfter {
		cell.HideOnSmallScreens = c.I32()
		cell.HasVisibility = c.Err() == nil
	}
	if version > logicalCellField5After {
		cell.Field5 = word(5)
	}
	if version > logicalCellField6After {
		cell.Field6 = word(6)
	}
	if version > logicalCellNameAfter {
		// The trailing name is gated by the record version, not unconditional.
		cell.Name = c.Text()
	}
	obj.End()
	return cell
}
