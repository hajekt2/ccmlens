package payload

type frameShapeProjection struct {
	shape           FrameShape
	boundsIndex     int
	segmentIndex    int
	segmentCapacity uint64
}

func (p *frameShapeProjection) observe(scope string, field *codecField, value codecProjectionValue, listItem bool) {
	if listItem {
		if scope == "" && field.name == "Segments" {
			if p.shape.Segments == nil {
				capacity := int(p.segmentCapacity)
				if capacity < 0 || uint64(capacity) != p.segmentCapacity {
					capacity = 0
				}
				p.shape.Segments = make([]FrameSegment, 0, capacity)
			}
			p.shape.Segments = append(p.shape.Segments, FrameSegment{})
			p.segmentIndex = len(p.shape.Segments) - 1
		}
		return
	}
	switch scope {
	case "":
		switch field.name {
		case "ShapeType":
			p.shape.ShapeType = int32(value.word)
		case "SegmentCount":
			p.shape.SegmentCount = int32(value.word)
			p.segmentCapacity = value.word
		case "Segments":
			if p.shape.Segments == nil {
				p.shape.Segments = make([]FrameSegment, 0)
			}
		}
	case "Bounds":
		if field.name == "value" && p.boundsIndex < len(p.shape.Bounds) {
			p.shape.Bounds[p.boundsIndex] = int32(value.word)
			p.boundsIndex++
		}
	case "Segments":
		segment := &p.shape.Segments[p.segmentIndex]
		switch field.name {
		case "Header":
			segment.Version = value.version
			segment.TailOffset = value.end
		case "LineTail", "CornerTail":
			if segment.TailOffset == 0 {
				segment.TailOffset = value.start
			}
			segment.End = value.end
		}
	case "Header":
		segment := &p.shape.Segments[p.segmentIndex]
		switch field.name {
		case "Type":
			segment.Type = int32(value.word)
		case "LineType":
			segment.LineType = int32(value.word)
		case "Weight":
			segment.Weight = int32(value.word)
			segment.WeightOffset = value.start
		case "Active":
			segment.Active = int32(value.word)
		}
	case "Color":
		color := &p.shape.Segments[p.segmentIndex].Color
		switch field.name {
		case "selector":
			color.Selector = uint32(value.word)
		case "value":
			color.Value = uint32(value.word)
		}
	case "LineTail":
		if field.name == "Position" {
			p.shape.Segments[p.segmentIndex].Position = int32(value.word)
		}
	case "CornerTail":
		segment := &p.shape.Segments[p.segmentIndex]
		switch field.name {
		case "Position":
			segment.Position = int32(value.word)
		case "RawAux1":
			segment.Aux1 = int32(value.word)
		case "RawAux2":
			segment.Aux2 = int32(value.word)
		}
	}
}

func (p *frameShapeProjection) result(value codecValue, err error) FrameShape {
	p.shape.Version = value.version
	if value.end > value.start {
		p.shape.End = value.end
	}
	if err != nil {
		p.shape.End = 0
	}
	return p.shape
}
