package exstream

// DecodedContentShape contains validated shape identity, the binary shape
// selector, geometry, and appearance slices. Unrecognized styling and path
// instructions remain proprietary boundaries.
type DecodedContentShape struct {
	Name                    string                        `json:"name"`
	RefID                   int64                         `json:"ref_id,omitempty"`
	ShapeTypeCode           *int64                        `json:"shape_type_code,omitempty"`
	ShapeType               Reported[string]              `json:"shape_type,omitzero"`
	Kind                    Reported[string]              `json:"kind,omitzero"`
	GeometryStatus          string                        `json:"geometry_status"`
	GeometryReason          string                        `json:"geometry_reason,omitempty"`
	Closed                  *bool                         `json:"closed,omitempty"`
	Points                  []DecodedContentPoint         `json:"points,omitempty"`
	LockProportions         Reported[bool]                `json:"lock_proportions,omitzero"`
	Dynamic                 Reported[int64]               `json:"dynamic,omitzero"`
	CurrentAngle            Reported[int64]               `json:"current_angle,omitzero"`
	CurrentAngleUnit        string                        `json:"current_angle_unit,omitempty"`
	IgnoreShapeAngle        Reported[bool]                `json:"ignore_shape_angle,omitzero"`
	PositionRelativeToAbove Reported[int64]               `json:"position_relative_to_above,omitzero"`
	EndpointStatus          string                        `json:"endpoint_status"`
	EndpointReason          string                        `json:"endpoint_reason,omitempty"`
	AllStraight             Reported[bool]                `json:"all_straight,omitzero"`
	BeginPointType          string                        `json:"begin_point_type,omitempty"`
	BeginPointSize          int64                         `json:"begin_point_size,omitempty"`
	EndPointType            string                        `json:"end_point_type,omitempty"`
	EndPointSize            int64                         `json:"end_point_size,omitempty"`
	EndpointUnit            string                        `json:"endpoint_unit,omitempty"`
	Pen                     Reported[bool]                `json:"pen,omitzero"`
	PenStyle                string                        `json:"pen_style,omitempty"`
	PenColor                Reported[DecodedContentColor] `json:"pen_color,omitzero"`
	PenWidth                Reported[int64]               `json:"pen_width,omitzero"`
	PenWidthUnit            string                        `json:"pen_width_unit,omitempty"`
	Brush                   Reported[bool]                `json:"brush,omitzero"`
	BrushFillColor          Reported[DecodedContentColor] `json:"brush_fill_color,omitzero"`
}

type DecodedContentPoint struct {
	X int64 `json:"x"`
	Y int64 `json:"y"`
}
