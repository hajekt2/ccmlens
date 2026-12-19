package exstream

type DecodedContentContainer struct {
	ContainerType     string                        `json:"container_type"`
	ContainerClip     string                        `json:"container_clip,omitempty"`
	ContainerLabelOI  *int64                        `json:"container_label_oi,omitempty"`
	TopContainer      *bool                         `json:"top_container,omitempty"`
	HasMaxWidth       *bool                         `json:"has_max_width,omitempty"`
	HasMinWidth       *bool                         `json:"has_min_width,omitempty"`
	HasPercentWidth   *bool                         `json:"has_percent_width,omitempty"`
	MaxWidth          *int64                        `json:"max_width,omitempty"`
	MinWidth          *int64                        `json:"min_width,omitempty"`
	PercentWidth      *int64                        `json:"percent_width,omitempty"`
	Width             *int64                        `json:"width,omitempty"`
	Height            *int64                        `json:"height,omitempty"`
	StretchToChildren *bool                         `json:"stretch_to_children,omitempty"`
	IsResponsive      *bool                         `json:"is_responsive,omitempty"`
	AutoResizeColumns *bool                         `json:"auto_resize_columns,omitempty"`
	AutoResizeRows    *bool                         `json:"auto_resize_rows,omitempty"`
	PaddingTile       *int64                        `json:"padding_tile,omitempty"`
	PaddingLeft       *int64                        `json:"padding_left,omitempty"`
	PaddingRight      *int64                        `json:"padding_right,omitempty"`
	PaddingTop        *int64                        `json:"padding_top,omitempty"`
	PaddingBottom     *int64                        `json:"padding_bottom,omitempty"`
	PaddingElement    *int64                        `json:"padding_elem,omitempty"`
	NumTiles          *int64                        `json:"num_tiles,omitempty"`
	Grid              *DecodedContentGrid           `json:"grid,omitempty"`
	ContainedItems    []DecodedContentContainedItem `json:"contained_refs,omitempty"`
}

type DecodedContentContainedItem struct {
	OI             int64  `json:"oi,omitempty"`
	PageOI         int64  `json:"page_oi,omitempty"`
	X              int64  `json:"x"`
	Y              int64  `json:"y"`
	FixedWidth     *bool  `json:"fixed_width,omitempty"`
	FixedHeight    *bool  `json:"fixed_height,omitempty"`
	PercentWidth   *int64 `json:"percent_width,omitempty"`
	PercentHeight  *int64 `json:"percent_height,omitempty"`
	HasMinWidth    *bool  `json:"has_min_width,omitempty"`
	HasMaxWidth    *bool  `json:"has_max_width,omitempty"`
	MinWidth       *int64 `json:"min_width,omitempty"`
	MaxWidth       *int64 `json:"max_width,omitempty"`
	HasZIndex      *bool  `json:"has_z_index,omitempty"`
	ZIndex         *int64 `json:"z_index,omitempty"`
	AttachedObject *bool  `json:"attached_object,omitempty"`
}

type DecodedContentGrid struct {
	Columns int64                       `json:"columns"`
	Rows    int64                       `json:"rows"`
	Cells   []DecodedContentLogicalCell `json:"cells"`
}

type DecodedContentLogicalCell struct {
	ID             int64                `json:"id"`
	ChildIndex     int64                `json:"child_index"`
	HSpan          int64                `json:"hspan"`
	VSpan          int64                `json:"vspan"`
	StartColumn    int64                `json:"start_column"`
	StartRow       int64                `json:"start_row"`
	PaddingTop     int64                `json:"padding_top"`
	PaddingRight   int64                `json:"padding_right"`
	PaddingBottom  int64                `json:"padding_bottom"`
	PaddingLeft    int64                `json:"padding_left"`
	Alignment      string               `json:"alignment"`
	Brush          bool                 `json:"brush"`
	BrushFillColor *DecodedContentColor `json:"brush_fill_color,omitempty"`
	CellHide       *bool                `json:"cell_hide,omitempty"`
	Width          int64                `json:"width"`
	Height         int64                `json:"height"`
	Unit           string               `json:"unit"`
	Raw            *DecodedContentRaw   `json:"raw,omitempty"`
}
