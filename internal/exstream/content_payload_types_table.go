package exstream

// DecodedContentTable contains the validated structural envelope of a page- or
// library-owned DXF table. Independently decoded structure remains available
// with explicit unknown statuses when geometry or a table body fails closed.
type DecodedContentTable struct {
	ColumnCount int64                                 `json:"column_count"`
	Columns     []DecodedContentTableColumn           `json:"columns"`
	CellKind    string                                `json:"cell_kind,omitempty"`
	Settings    Reported[DecodedContentTableSettings] `json:"settings,omitzero"`
	RowCount    int64                                 `json:"row_count,omitempty"`
	Rows        Reported[[]DecodedContentTableRow]    `json:"rows,omitzero"`
	CellCount   int64                                 `json:"cell_count,omitempty"`
	Cells       Reported[[]DecodedContentTableCell]   `json:"cells,omitzero"`
	BodyStatus  string                                `json:"body_status"`
	BodyReason  string                                `json:"body_reason,omitempty"`
}

// DecodedContentTableSettings preserves every named scalar and counted record
// in the table record. Values stay raw where no semantic enumeration is
// established, so unseen values remain reportable without allowlists.
type DecodedContentTableSettings struct {
	TitlePosition                   int64                          `json:"title_position"`
	TitleHeight                     int64                          `json:"title_height"`
	AlternateFill                   int64                          `json:"alternate_fill"`
	RemoveEmptyRows                 int64                          `json:"remove_empty_rows"`
	SortVariableOI                  int64                          `json:"sort_variable_oi"`
	SortVariableIndex               int64                          `json:"sort_variable_index"`
	FrameStyle                      int64                          `json:"frame_style"`
	FrameStyleExtent                int64                          `json:"frame_style_extent"`
	UnicodeScript                   int64                          `json:"unicode_script"`
	UnicodeDigits                   int64                          `json:"unicode_digits"`
	EnableLegendBoxes               int64                          `json:"enable_legend_boxes"`
	LegendBoxPosition               int64                          `json:"legend_box_position"`
	LegendBoxPositionY              int64                          `json:"legend_box_position_y"`
	LegendBoxSize                   int64                          `json:"legend_box_size"`
	LegendFrameStyle                int64                          `json:"legend_frame_style"`
	LegendColor                     DecodedContentColor            `json:"legend_color"`
	KeepGroupsTogether              int64                          `json:"keep_groups_together"`
	TableType                       int64                          `json:"table_type"`
	EnableDataSections              int64                          `json:"enable_data_sections"`
	BreakFlowHorizontal             int64                          `json:"break_flow_horizontal"`
	AutoFitWidth                    int64                          `json:"auto_fit_width"`
	AutoWidth                       int64                          `json:"auto_width"`
	TableBreakDelta                 int64                          `json:"table_break_delta"`
	UsesSystemTableColumn           int64                          `json:"uses_system_table_column"`
	IgnoreOrphansWithSerpentineRows int64                          `json:"ignore_orphans_with_serpentine_rows"`
	RTFTable                        int64                          `json:"rtf_table"`
	PageTotals                      []DecodedContentTablePageTotal `json:"page_totals,omitempty"`
}

type DecodedContentTablePageTotal struct {
	Type              int64 `json:"type"`
	VariableOI        int64 `json:"variable_oi"`
	BasisVariableOI   int64 `json:"basis_variable_oi"`
	CalculationMethod int64 `json:"calculation_method"`
}

type DecodedContentTableColumn struct {
	Number            int64                      `json:"number"`
	Width             int64                      `json:"width"`
	Unit              string                     `json:"unit"`
	LeftBorder        *DecodedContentTableBorder `json:"left_border,omitempty"`
	RightBorder       *DecodedContentTableBorder `json:"right_border,omitempty"`
	HasComponentRule  bool                       `json:"has_usage_rule"`
	ComponentRuleOI   int64                      `json:"usage_rule_oi"`
	ComponentRuleName string                     `json:"usage_rule_name,omitempty"`
	AutoWidth         int64                      `json:"auto_width"`
	MaxAutoWidth      int64                      `json:"max_auto_width"`
	MinAutoWidth      int64                      `json:"min_auto_width"`
	AutoColumnType    int64                      `json:"auto_column_type"`
	RepeatMethod      int64                      `json:"repeat_method"`
	RepeatCount       int64                      `json:"repeat_count"`
	RepeatVariableOI  int64                      `json:"repeat_variable_oi"`
	PageBegin         int64                      `json:"page_begin"`
	OrphanColumns     int64                      `json:"orphan_columns"`
	BreakVariableOI   int64                      `json:"break_variable_oi"`
	Grouped           int64                      `json:"grouped"`
	GroupedColumnMode int64                      `json:"grouped_column_mode"`
}

type DecodedContentTableRow struct {
	Number            int64                      `json:"number"`
	Height            int64                      `json:"height"`
	Unit              string                     `json:"unit"`
	TopBorder         *DecodedContentTableBorder `json:"top_border,omitempty"`
	BottomBorder      *DecodedContentTableBorder `json:"bottom_border,omitempty"`
	Joined            int64                      `json:"joined"`
	RowSplit          int64                      `json:"row_split"`
	SizedCells        int64                      `json:"cells_sized"`
	RowType           int64                      `json:"row_type"`
	RepeatCount       int64                      `json:"repeat_count"`
	Process           int64                      `json:"process"`
	SectionBegin      int64                      `json:"section_begin"`
	SectionOrphan     int64                      `json:"section_orphan"`
	SectionMaxRows    int64                      `json:"section_max_rows"`
	ReferenceVarOI    int64                      `json:"reference_variable_oi"`
	AutoSized         int64                      `json:"auto_size"`
	RepeatVarCount    int64                      `json:"repeat_variable_count"`
	SerpentineCells   int64                      `json:"serpentine_cells"`
	SectionUse        int64                      `json:"section_use"`
	SectionName       string                     `json:"section_name"`
	SectionRefVarOI   int64                      `json:"section_reference_variable_oi"`
	PageBegin         int64                      `json:"page_begin"`
	SpecialRowProps   int64                      `json:"special_row_properties"`
	HasComponentRule  bool                       `json:"has_usage_rule"`
	ComponentRuleOI   int64                      `json:"usage_rule_oi"`
	ComponentRuleName string                     `json:"usage_rule_name,omitempty"`
	Grouped           int64                      `json:"grouped"`
	GroupedRowMode    int64                      `json:"grouped_row_mode"`
	Level             int64                      `json:"level"`
	IncludeLevel      int64                      `json:"include_level"`
	RepeatHeaders     int64                      `json:"repeat_headers"`
	IncludeHigher     int64                      `json:"include_higher"`
	ColumnFlow        int64                      `json:"column_flow"`
	FixedSize         int64                      `json:"fixed_size"`
	Filter            string                     `json:"filter"`
	LegendBox         int64                      `json:"legend_box"`
	Overlap           int64                      `json:"overlap"`
	DividedRepeatRows int64                      `json:"num_divided_repeat_rows"`
}

// DecodedContentTableBorder is one side-specific border stored by a table
// column or row. Style and width are raw stream values; Color is decoded from
// the same typed color record.
type DecodedContentTableBorder struct {
	Style int64               `json:"style"`
	Color DecodedContentColor `json:"color"`
	Width int64               `json:"width"`
	Unit  string              `json:"unit"`
}

// DecodedContentTableCellBorder is the cell-owned frame record. FrameStyle
// selects the affected sides and LineType selects the line style.
type DecodedContentTableCellBorder struct {
	FrameStyle int64                                    `json:"frame_style"`
	LineType   int64                                    `json:"line_type"`
	Color      *DecodedContentColor                     `json:"color,omitempty"`
	Width      int64                                    `json:"width"`
	Unit       string                                   `json:"unit"`
	SideWidths *DecodedContentTableCellBorderSideWidths `json:"side_widths,omitempty"`
}

// DecodedContentTableCellBorderSideWidths are the per-side line weights in
// left, right, top, bottom order. They come from the cell's border-shape line
// children and are present only when those side records are structurally
// decoded.
type DecodedContentTableCellBorderSideWidths struct {
	Left   int64 `json:"left"`
	Right  int64 `json:"right"`
	Top    int64 `json:"top"`
	Bottom int64 `json:"bottom"`
}

type DecodedContentTableCell struct {
	StreamOrdinal               int64                                   `json:"stream_ordinal,omitempty"`
	Column                      int64                                   `json:"column"`
	Row                         int64                                   `json:"row"`
	ColumnSpan                  int64                                   `json:"column_span,omitempty"`
	RowSpan                     int64                                   `json:"row_span,omitempty"`
	GeometryStatus              string                                  `json:"geometry_status,omitempty"`
	GeometryReason              string                                  `json:"geometry_reason,omitempty"`
	ConditionalColorsOrdinal    int64                                   `json:"conditional_colors_ordinal,omitempty"`
	BackgroundColor             Reported[DecodedContentColor]           `json:"background_color,omitzero"`
	Border                      Reported[DecodedContentTableCellBorder] `json:"border,omitzero"`
	Accessibility               *DecodedContentAccessibility            `json:"accessibility,omitempty"`
	VerticalJustificationStatus string                                  `json:"vertical_justification_status"`
	VerticalJustification       int64                                   `json:"vertical_justification"`
	Width                       int64                                   `json:"width"`
	CellWidth                   Reported[int64]                         `json:"cell_width,omitzero"`
	ColumnStart                 Reported[int64]                         `json:"column_start,omitzero"`
	CurrentVariableIndex        Reported[int64]                         `json:"current_variable_index,omitzero"`
	Height                      int64                                   `json:"height"`
	MarginTop                   int64                                   `json:"margin_top"`
	MarginRight                 int64                                   `json:"margin_right"`
	MarginBottom                int64                                   `json:"margin_bottom"`
	MarginLeft                  int64                                   `json:"margin_left"`
	Unit                        string                                  `json:"unit"`
	BodyStatus                  string                                  `json:"body_status"`
	BodyReason                  string                                  `json:"body_reason,omitempty"`
	BodyRuns                    []DecodedContentTextRun                 `json:"body_runs,omitempty"`
	Blocks                      Reported[[]DecodedContentTextBlock]     `json:"blocks,omitzero"`
	BasicLinks                  Reported[[]DecodedContentBasicLink]     `json:"basic_links,omitzero"`
	VariableLinks               Reported[[]DecodedContentVariableLink]  `json:"variable_links,omitzero"`
	InternalLinks               Reported[[]DecodedContentInternalLink]  `json:"internal_links,omitzero"`
	ColumnBreaks                Reported[[]DecodedContentColumnBreak]   `json:"column_breaks,omitzero"`
	EmbeddedObjectStatus        string                                  `json:"embedded_object_status,omitempty"`
	EmbeddedObjectReason        string                                  `json:"embedded_object_reason,omitempty"`
	EmbeddedObjects             []DecodedContentEmbeddedObject          `json:"embedded_objects,omitempty"`
}

// DecodedContentConditionalColors is one validated dlg:conditional-colors
// record from a table payload. Ordinal preserves payload/DXF order while the
// owning table-cell association remains outside this slice.
type DecodedContentConditionalColors struct {
	Ordinal             int64                            `json:"ordinal"`
	ConditionVariableOI int64                            `json:"condition_variable_oi"`
	DefaultBackground   DecodedContentColor              `json:"default_background"`
	DefaultForeground   DecodedContentColor              `json:"default_foreground"`
	Conditions          []DecodedContentConditionalColor `json:"conditions"`
}

type DecodedContentConditionalColor struct {
	ConditionType  string              `json:"condition_type"`
	ConditionValue string              `json:"condition_value"`
	Background     DecodedContentColor `json:"background"`
	Foreground     DecodedContentColor `json:"foreground"`
}
