package payload

type polygonRecordProjection struct{ poly PolygonRecord }

func (p *polygonRecordProjection) observe(scope string, field *codecField, v codecProjectionValue, listItem bool) {
	if scope == "" && listItem {
		switch field.name {
		case "Points":
			p.poly.Points = append(p.poly.Points, Point{})
		case "DesignPoints":
			p.poly.DesignPoints = append(p.poly.DesignPoints, Point{})
		}
		return
	}
	word := int32(v.word)
	switch scope {
	case "Points", "DesignPoints":
		points := p.poly.Points
		if scope == "DesignPoints" {
			points = p.poly.DesignPoints
		}
		if field.name == "x" {
			points[len(points)-1].X = word
		}
		if field.name == "y" {
			points[len(points)-1].Y = word
		}
	case "":
		switch field.name {
		case "Closed":
			p.poly.Closed = word
		case "PointCount":
			// The declaration has already bounded this count against both stored
			// point lists.
			if v.word != 0 {
				p.poly.Points = make([]Point, 0, int(v.word))
				p.poly.DesignPoints = make([]Point, 0, int(v.word))
			}
		case "BoxLeft":
			p.poly.Box.Left = word
		case "BoxTop":
			p.poly.Box.Top = word
		case "BoxRight":
			p.poly.Box.Right = word
		case "BoxBottom":
			p.poly.Box.Bottom = word
		case "ShapeType":
			p.poly.ShapeType, p.poly.HasShapeType = word, true
		case "AllStraight":
			p.poly.AllStraight, p.poly.HasAllStraight = word, true
		case "BeginPointType":
			p.poly.BeginPointType = word
		case "EndPointType":
			p.poly.EndPointType = word
		case "BeginPointSize":
			p.poly.BeginPointSize = word
		case "EndPointSize":
			p.poly.EndPointSize, p.poly.objectStart = word, v.start
		}
	}
}
