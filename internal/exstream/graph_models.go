package exstream

type GraphObject struct {
	Seq            int64  `json:"seq"`
	RefOI          int64  `json:"ref_oi"`
	DXFElement     string `json:"dxf_element,omitempty"`
	DXFReference   string `json:"dxf_reference,omitempty"`
	OI             int64  `json:"oi,omitempty"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	Name           string `json:"name,omitempty"`
	Status         int64  `json:"status,omitempty"`
	StatusLabel    string `json:"status_label,omitempty"`
	CheckoutStatus string `json:"checkout_status,omitempty"`
	CheckoutUser   string `json:"checkout_user,omitempty"`
	PageCount      int64  `json:"page_count,omitempty"`
	SectionCount   int64  `json:"section_count,omitempty"`
	PrinterOI      string `json:"printer_oi,omitempty"`
	PrinterName    string `json:"printer_name,omitempty"`
	FileFormatCode string `json:"file_format_code,omitempty"`
	FileFormat     string `json:"file_format,omitempty"`
	LayoutRows     int64  `json:"layout_rows,omitempty"`
}

type UnresolvedRef struct {
	Relation string `json:"relation"`
	Seq      int64  `json:"seq"`
	RefOI    int64  `json:"ref_oi"`
}

type FolderInfo struct {
	OI       int64
	ParentOI int64
	Name     string
}
