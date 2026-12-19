package exstream

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

const (
	AssetKindOriginalImage    = "original-image"
	AssetKindLibcompThumbnail = "libcomp-thumbnail"
)

// AssetInventory is the read-only inventory of standalone image resources.
// The resources are not eArchive payloads: their bytes are stored directly in
// repository BLOB columns.
type AssetInventory struct {
	Driver string                `json:"driver"`
	Tables []AssetTableInventory `json:"tables"`
}

type AssetTableInventory struct {
	Kind    string                `json:"kind"`
	Table   string                `json:"table"`
	Exists  bool                  `json:"exists"`
	Rows    int64                 `json:"rows"`
	Summary AssetInventorySummary `json:"summary"`
	Assets  []AssetRecord         `json:"assets,omitempty"`
}

type AssetInventorySummary struct {
	PayloadRows     int64 `json:"payload_rows"`
	TotalBytes      int64 `json:"total_bytes"`
	UniqueHashes    int64 `json:"unique_hashes"`
	DuplicateGroups int64 `json:"duplicate_groups"`
	DuplicateRows   int64 `json:"duplicate_rows"`
}

// AssetRecord describes one exact (kind, OI, VERSION) resource.
type AssetRecord struct {
	Kind             string                 `json:"kind"`
	Table            string                 `json:"table"`
	OI               int64                  `json:"oi"`
	Version          int64                  `json:"version"`
	DisplayVersion   string                 `json:"display_version"`
	Bytes            int64                  `json:"bytes"`
	HasBytes         bool                   `json:"has_bytes"`
	PayloadStatus    string                 `json:"payload_status"`
	SHA256           string                 `json:"sha256,omitempty"`
	Signature        string                 `json:"signature,omitempty"`
	MediaType        string                 `json:"media_type,omitempty"`
	MetadataStatus   string                 `json:"metadata_status"`
	MetadataReason   string                 `json:"metadata_reason,omitempty"`
	Width            int64                  `json:"width,omitempty"`
	Height           int64                  `json:"height,omitempty"`
	BitsPerSample    int64                  `json:"bits_per_sample,omitempty"`
	Components       int64                  `json:"components,omitempty"`
	DensityUnit      string                 `json:"density_unit,omitempty"`
	DensityX         int64                  `json:"density_x,omitempty"`
	DensityY         int64                  `json:"density_y,omitempty"`
	JPEGProcess      string                 `json:"jpeg_process,omitempty"`
	CanDelete        *int64                 `json:"can_delete,omitempty"`
	Resolution       *int64                 `json:"resolution,omitempty"`
	StoredWidth      *int64                 `json:"stored_width,omitempty"`
	StoredHeight     *int64                 `json:"stored_height,omitempty"`
	DataType         *int64                 `json:"data_type,omitempty"`
	LibraryComponent *AssetLibraryComponent `json:"library_component,omitempty"`
}

type AssetLibraryComponent struct {
	Name          string `json:"name,omitempty"`
	ComponentType *int64 `json:"component_type,omitempty"`
	VersionStatus *int64 `json:"version_status,omitempty"`
	StatusLabel   string `json:"status_label,omitempty"`
}

type AssetExtraction struct {
	Asset        AssetRecord `json:"asset"`
	OutputPath   string      `json:"output_path"`
	BytesWritten int64       `json:"bytes_written"`
}

type assetTableSpec struct {
	kind  string
	table string
}

var assetTableSpecs = []assetTableSpec{
	{kind: AssetKindOriginalImage, table: "ORIGINAL_IMAGE"},
	{kind: AssetKindLibcompThumbnail, table: "LIBCOMP_THUMBNAIL"},
}

func NormalizeAssetKind(kind string) (string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case "", "all":
		return "", nil
	case AssetKindOriginalImage, "original_image", "originalimage":
		return AssetKindOriginalImage, nil
	case AssetKindLibcompThumbnail, "libcomp_thumbnail", "libcompthumbnail", "thumbnail":
		return AssetKindLibcompThumbnail, nil
	default:
		return "", fmt.Errorf("unsupported asset kind %q; expected %s or %s", kind, AssetKindOriginalImage, AssetKindLibcompThumbnail)
	}
}

func (s Store) AssetInventory(ctx context.Context, kind string) (AssetInventory, error) {
	normalized, err := NormalizeAssetKind(kind)
	if err != nil {
		return AssetInventory{}, err
	}
	result := AssetInventory{Driver: s.dialect.Driver()}
	for _, spec := range assetTableSpecs {
		if normalized != "" && normalized != spec.kind {
			continue
		}
		table, err := s.assetTableInventory(ctx, spec)
		if err != nil {
			return result, err
		}
		result.Tables = append(result.Tables, table)
	}
	return result, nil
}

func (s Store) assetTableInventory(ctx context.Context, spec assetTableSpec) (AssetTableInventory, error) {
	result := AssetTableInventory{Kind: spec.kind, Table: spec.table}
	exists, err := s.tableExists(ctx, spec.table)
	if err != nil || !exists {
		result.Exists = exists
		return result, err
	}
	result.Exists = true
	var hashes = map[string]int64{}
	err = s.readModel.VisitAssets(ctx, rowstore.AssetRead{Table: spec.table}, func(row designmodel.ScalarReadRow) error {
		record, _ := assetFromRow(row, spec)
		result.Assets = append(result.Assets, record)
		result.Rows++
		if record.HasBytes {
			result.Summary.PayloadRows++
			result.Summary.TotalBytes += record.Bytes
			hashes[record.SHA256]++
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	result.Summary.UniqueHashes = int64(len(hashes))
	for _, count := range hashes {
		if count > 1 {
			result.Summary.DuplicateGroups++
			result.Summary.DuplicateRows += count - 1
		}
	}
	return result, nil
}

func (s Store) ReadAsset(ctx context.Context, kind string, oi, version int64) (AssetRecord, []byte, error) {
	normalized, err := NormalizeAssetKind(kind)
	if err != nil || normalized == "" {
		if err == nil {
			err = fmt.Errorf("asset kind is required")
		}
		return AssetRecord{}, nil, err
	}
	if oi <= 0 || version <= 0 {
		return AssetRecord{}, nil, fmt.Errorf("asset OI and VERSION must be positive")
	}
	var record AssetRecord
	var data []byte
	found := false
	err = s.readModel.VisitAssets(ctx, rowstore.AssetRead{Table: assetTableForKind(normalized), OI: oi, Version: version, Exact: true}, func(row designmodel.ScalarReadRow) error {
		found = true
		record, data = assetFromRow(row, assetTableSpec{kind: normalized, table: assetTableForKind(normalized)})
		return nil
	})
	if err != nil {
		return AssetRecord{}, nil, err
	}
	if !found {
		return AssetRecord{}, nil, fmt.Errorf("asset %s OI %d VERSION %d not found", normalized, oi, version)
	}
	return record, data, nil
}

func assetFromRow(row designmodel.ScalarReadRow, spec assetTableSpec) (AssetRecord, []byte) {
	record := AssetRecord{OI: parseInt(row.Text("OI")), Version: parseInt(row.Text("VERSION"))}
	field := "IMAGE_DATA"
	if spec.kind == AssetKindOriginalImage {
		record.CanDelete = recordedInt(row.Text("CANDELETE"))
		record.Resolution = recordedInt(row.Text("RESOLUTION"))
		record.StoredWidth = recordedInt(row.Text("WIDTH"))
		record.StoredHeight = recordedInt(row.Text("HEIGHT"))
		record.DataType = recordedInt(row.Text("DATA_TYPE"))
	} else {
		field = "THUMBNAIL"
		name := strings.TrimSpace(row.Text("NAME"))
		componentType, status := recordedInt(row.Text("COMPTYPE")), recordedInt(row.Text("VERSION_STATUS"))
		if name != "" || componentType != nil || status != nil {
			record.LibraryComponent = &AssetLibraryComponent{Name: name, ComponentType: componentType, VersionStatus: status}
			if status != nil {
				record.LibraryComponent.StatusLabel = VersionStatusLabel(*status)
			}
		}
	}
	data, _ := row.Stored(field).Blob()
	return describeAsset(spec, record, data), data
}

func assetTableForKind(kind string) string {
	if kind == AssetKindOriginalImage {
		return "ORIGINAL_IMAGE"
	}
	return "LIBCOMP_THUMBNAIL"
}

func describeAsset(spec assetTableSpec, record AssetRecord, data []byte) AssetRecord {
	record.Kind = spec.kind
	record.Table = spec.table
	record.DisplayVersion = displayVersion(record.Version)
	switch {
	case data == nil:
		record.PayloadStatus = "null"
		record.MetadataStatus = "unknown"
		record.MetadataReason = "payload is null"
	default:
		record.HasBytes = true
		record.Bytes = int64(len(data))
		sum := sha256.Sum256(data)
		record.SHA256 = hex.EncodeToString(sum[:])
		if len(data) == 0 {
			record.PayloadStatus = "empty"
			record.MetadataStatus = "unknown"
			record.MetadataReason = "payload is empty"
			return record
		}
		record.PayloadStatus = "present"
		record.Signature = hex.EncodeToString(data[:min(len(data), 8)])
		metadata, err := parseStandardImage(data)
		if err != nil {
			record.MetadataStatus = "unknown"
			record.MetadataReason = err.Error()
		} else {
			record.MetadataStatus = "decoded"
			record.MediaType = metadata.MediaType
			record.Width = metadata.Width
			record.Height = metadata.Height
			record.BitsPerSample = metadata.BitsPerSample
			record.Components = metadata.Components
			record.DensityUnit = metadata.DensityUnit
			record.DensityX = metadata.DensityX
			record.DensityY = metadata.DensityY
			record.JPEGProcess = metadata.JPEGProcess
		}
	}
	return record
}

type standardImageMetadata struct {
	MediaType     string
	Width         int64
	Height        int64
	BitsPerSample int64
	Components    int64
	DensityUnit   string
	DensityX      int64
	DensityY      int64
	JPEGProcess   string
}

func parseStandardImage(data []byte) (standardImageMetadata, error) {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return parsePNG(data)
	case len(data) >= 2 && data[0] == 0xff && data[1] == 0xd8:
		return parseJPEG(data)
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return parseBMP(data)
	case len(data) >= 4 && (string(data[:4]) == "II*\x00" || string(data[:4]) == "MM\x00*"):
		return parseTIFF(data)
	default:
		return standardImageMetadata{}, fmt.Errorf("image signature is not a supported JPEG, PNG, BMP, or TIFF header")
	}
}

func parsePNG(data []byte) (standardImageMetadata, error) {
	if len(data) < 33 || binary.BigEndian.Uint32(data[8:12]) != 13 || string(data[12:16]) != "IHDR" {
		return standardImageMetadata{}, fmt.Errorf("PNG IHDR header is truncated or invalid")
	}
	width, height := binary.BigEndian.Uint32(data[16:20]), binary.BigEndian.Uint32(data[20:24])
	if width == 0 || height == 0 {
		return standardImageMetadata{}, fmt.Errorf("PNG dimensions are zero")
	}
	bits := int64(data[24])
	components := map[byte]int64{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[data[25]]
	if bits == 0 || components == 0 {
		return standardImageMetadata{}, fmt.Errorf("PNG bit depth or color type is unsupported")
	}
	return standardImageMetadata{MediaType: "image/png", Width: int64(width), Height: int64(height), BitsPerSample: bits, Components: components}, nil
}

func parseJPEG(data []byte) (standardImageMetadata, error) {
	if len(data) < 4 || data[len(data)-2] != 0xff || data[len(data)-1] != 0xd9 {
		return standardImageMetadata{}, fmt.Errorf("JPEG bounds are truncated or missing EOI")
	}
	for offset := 2; offset+1 < len(data); {
		if data[offset] != 0xff {
			return standardImageMetadata{}, fmt.Errorf("JPEG marker framing is invalid")
		}
		for offset < len(data) && data[offset] == 0xff {
			offset++
		}
		if offset >= len(data) {
			break
		}
		marker := data[offset]
		offset++
		if marker == 0xd9 {
			break
		}
		if marker == 0xda {
			break
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if offset+2 > len(data) {
			return standardImageMetadata{}, fmt.Errorf("JPEG segment length is truncated")
		}
		segmentBytes := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if segmentBytes < 2 || offset+segmentBytes > len(data) {
			return standardImageMetadata{}, fmt.Errorf("JPEG segment bounds are invalid")
		}
		if isJPEGStartOfFrame(marker) {
			if segmentBytes < 8 || offset+8 > len(data) {
				return standardImageMetadata{}, fmt.Errorf("JPEG frame header is truncated")
			}
			components := int64(data[offset+7])
			if components == 0 || segmentBytes != 8+3*int(components) {
				return standardImageMetadata{}, fmt.Errorf("JPEG component envelope is invalid")
			}
			process := ""
			switch marker {
			case 0xc0, 0xc1, 0xc2:
				process = map[byte]string{0xc0: "baseline-dct", 0xc1: "extended-sequential-dct", 0xc2: "progressive-dct"}[marker]
			case 0xc3:
				process = "lossless-sequential"
			default:
				process = fmt.Sprintf("sof-0x%02x", marker)
			}
			return standardImageMetadata{MediaType: "image/jpeg", Width: int64(binary.BigEndian.Uint16(data[offset+5 : offset+7])), Height: int64(binary.BigEndian.Uint16(data[offset+3 : offset+5])), BitsPerSample: int64(data[offset+2]), Components: components, JPEGProcess: process}, nil
		}
		offset += segmentBytes
	}
	return standardImageMetadata{}, fmt.Errorf("JPEG start-of-frame metadata is missing")
}

func isJPEGStartOfFrame(marker byte) bool {
	return marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc
}

func parseBMP(data []byte) (standardImageMetadata, error) {
	if len(data) < 54 {
		return standardImageMetadata{}, fmt.Errorf("BMP header is truncated")
	}
	fileSize := binary.LittleEndian.Uint32(data[2:6])
	if fileSize != 0 && int64(fileSize) != int64(len(data)) {
		return standardImageMetadata{}, fmt.Errorf("BMP file size does not match the payload")
	}
	bitmapSize := binary.LittleEndian.Uint32(data[14:18])
	pixelOffset := binary.LittleEndian.Uint32(data[10:14])
	if bitmapSize < 40 || int64(14+bitmapSize) > int64(len(data)) || int64(pixelOffset) < int64(14+bitmapSize) || int64(pixelOffset) > int64(len(data)) {
		return standardImageMetadata{}, fmt.Errorf("BMP header bounds are invalid")
	}
	width := int64(int32(binary.LittleEndian.Uint32(data[18:22])))
	height := int64(int32(binary.LittleEndian.Uint32(data[22:26])))
	if width <= 0 || height == 0 || binary.LittleEndian.Uint16(data[26:28]) != 1 {
		return standardImageMetadata{}, fmt.Errorf("BMP dimensions or planes are invalid")
	}
	if height < 0 {
		height = -height
	}
	bits := int64(binary.LittleEndian.Uint16(data[28:30]))
	components, bitsPerSample := assetBMPSampleLayout(bits)
	if components == 0 {
		return standardImageMetadata{}, fmt.Errorf("BMP bit count is unsupported")
	}
	return standardImageMetadata{MediaType: "image/bmp", Width: width, Height: height, BitsPerSample: bitsPerSample, Components: components}, nil
}

func assetBMPSampleLayout(bitCount int64) (int64, int64) {
	switch bitCount {
	case 1, 4, 8:
		return 1, bitCount
	case 24:
		return 3, 8
	case 32:
		return 4, 8
	case 48:
		return 3, 16
	default:
		return 0, 0
	}
}

func parseTIFF(data []byte) (standardImageMetadata, error) {
	if len(data) < 8 {
		return standardImageMetadata{}, fmt.Errorf("TIFF header is truncated")
	}
	order := binary.ByteOrder(binary.LittleEndian)
	if data[0] == 'M' {
		order = binary.BigEndian
	}
	if order.Uint16(data[2:4]) != 42 {
		return standardImageMetadata{}, fmt.Errorf("TIFF magic is invalid")
	}
	ifdOffset := uint64(order.Uint32(data[4:8]))
	if ifdOffset > uint64(len(data)-2) {
		return standardImageMetadata{}, fmt.Errorf("TIFF IFD offset is outside the payload")
	}
	count := int(order.Uint16(data[ifdOffset:]))
	if count > (len(data)-int(ifdOffset)-2)/12 {
		return standardImageMetadata{}, fmt.Errorf("TIFF IFD entries are truncated")
	}
	var width, height, bits, components int64
	var densityX, densityY int64
	var densityUnit int64
	for i := 0; i < count; i++ {
		entry := data[int(ifdOffset)+2+i*12:]
		tag := order.Uint16(entry[0:2])
		typ := order.Uint16(entry[2:4])
		valueCount := uint64(order.Uint32(entry[4:8]))
		value, ok := tiffFirstValue(data, order, typ, valueCount, entry[8:12])
		if !ok {
			continue
		}
		switch tag {
		case 256:
			width = int64(value)
		case 257:
			height = int64(value)
		case 258:
			bits = int64(value)
		case 277:
			components = int64(value)
		case 282:
			densityX = int64(value)
		case 283:
			densityY = int64(value)
		case 296:
			densityUnit = int64(value)
		}
	}
	if width <= 0 || height <= 0 {
		return standardImageMetadata{}, fmt.Errorf("TIFF dimensions are missing or zero")
	}
	if bits == 0 {
		bits = 8
	}
	if components == 0 {
		components = 1
	}
	metadata := standardImageMetadata{MediaType: "image/tiff", Width: width, Height: height, BitsPerSample: bits, Components: components}
	if densityX > 0 && densityY > 0 {
		metadata.DensityX, metadata.DensityY = densityX, densityY
		switch densityUnit {
		case 2:
			metadata.DensityUnit = "dpi"
		case 3:
			metadata.DensityUnit = "dpcm"
		default:
			metadata.DensityUnit = "unknown"
		}
	}
	return metadata, nil
}

func tiffFirstValue(data []byte, order binary.ByteOrder, typ uint16, count uint64, inline []byte) (uint32, bool) {
	if count == 0 {
		return 0, false
	}
	unit := map[uint16]uint64{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8}[typ]
	if unit == 0 || count > math.MaxUint64/unit {
		return 0, false
	}
	total := unit * count
	valueBytes := inline
	if total > 4 {
		offset := uint64(order.Uint32(inline))
		if offset > uint64(len(data)) || total > uint64(len(data))-offset {
			return 0, false
		}
		valueBytes = data[offset : offset+total]
	}
	switch typ {
	case 3:
		if len(valueBytes) < 2 {
			return 0, false
		}
		return uint32(order.Uint16(valueBytes)), true
	case 4:
		if len(valueBytes) < 4 {
			return 0, false
		}
		return order.Uint32(valueBytes), true
	case 5:
		if len(valueBytes) < 8 {
			return 0, false
		}
		denominator := order.Uint32(valueBytes[4:8])
		if denominator == 0 {
			return 0, false
		}
		return order.Uint32(valueBytes[0:4]) / denominator, true
	default:
		return 0, false
	}
}
