package exstream

import (
	"bytes"
	"encoding/binary"
)

// decodeJPEGMetadata reads the standard JPEG/JFIF envelope stored by an image
// record. The surrounding proprietary record is owned by the sequential image
// reader.
func decodeJPEGMetadata(jpeg []byte) (*DecodedContentBinary, string) {
	if len(jpeg) < 20 || !bytes.Equal(jpeg[:4], []byte{0xff, 0xd8, 0xff, 0xe0}) || !bytes.Equal(jpeg[len(jpeg)-2:], []byte{0xff, 0xd9}) {
		return nil, "JPEG bounds are not recognized"
	}
	if binary.BigEndian.Uint16(jpeg[4:6]) != 16 || !bytes.Equal(jpeg[6:11], []byte{'J', 'F', 'I', 'F', 0}) {
		return nil, "JPEG JFIF envelope is not recognized"
	}
	if jpeg[18] != 0 || jpeg[19] != 0 {
		return nil, "JPEG JFIF thumbnail envelope is not recognized"
	}

	result := &DecodedContentBinary{MediaType: "image/jpeg"}
	switch jpeg[13] {
	case 0:
		result.DensityUnit = "aspect-ratio"
	case 1:
		result.DensityUnit = "dpi"
	case 2:
		result.DensityUnit = "dpcm"
	default:
		return nil, "JPEG JFIF density unit is not recognized"
	}
	result.DensityX = int64(binary.BigEndian.Uint16(jpeg[14:16]))
	result.DensityY = int64(binary.BigEndian.Uint16(jpeg[16:18]))

	seenFrame := false
	seenScan := false
	for offset := 2; offset+4 <= len(jpeg); {
		if jpeg[offset] != 0xff {
			return nil, "JPEG marker framing is not recognized"
		}
		for offset < len(jpeg) && jpeg[offset] == 0xff {
			offset++
		}
		if offset >= len(jpeg) {
			return nil, "JPEG marker is truncated"
		}
		marker := jpeg[offset]
		offset++
		if marker == 0xd9 {
			break
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if offset+2 > len(jpeg) {
			return nil, "JPEG segment length is truncated"
		}
		segmentBytes := int(binary.BigEndian.Uint16(jpeg[offset : offset+2]))
		if segmentBytes < 2 || offset+segmentBytes > len(jpeg) {
			return nil, "JPEG segment bounds are not recognized"
		}
		if marker == 0xda {
			seenScan = true
			break
		}
		if marker == 0xc0 || marker == 0xc3 {
			if seenFrame {
				return nil, "JPEG has multiple supported start-of-frame segments"
			}
			if segmentBytes < 8 {
				return nil, "JPEG start-of-frame segment is truncated"
			}
			result.BitsPerSample = int64(jpeg[offset+2])
			result.Height = int64(binary.BigEndian.Uint16(jpeg[offset+3 : offset+5]))
			result.Width = int64(binary.BigEndian.Uint16(jpeg[offset+5 : offset+7]))
			result.Components = int64(jpeg[offset+7])
			if segmentBytes != 8+3*int(result.Components) {
				return nil, "JPEG start-of-frame component envelope is not recognized"
			}
			if marker == 0xc0 {
				result.JPEGProcess = "baseline-dct"
			} else {
				result.JPEGProcess = "lossless-sequential"
			}
			seenFrame = true
		}
		offset += segmentBytes
	}
	if !seenFrame || !seenScan || result.Width == 0 || result.Height == 0 || result.BitsPerSample == 0 || result.Components == 0 || result.JPEGProcess == "" {
		return nil, "JPEG start-of-frame metadata is missing or unsupported"
	}
	return result, ""
}

// decodeBMPMetadata reads the fixed BITMAPFILEHEADER and BITMAPINFOHEADER
// envelope used by the BMP blocks stored in image records. The enclosing image
// block length is the stored boundary; this reader only interprets fields at
// their defined offsets inside that bounded object.
func decodeBMPMetadata(bmp []byte) (*DecodedContentBinary, string) {
	const (
		fileHeaderBytes = 14
		infoHeaderBytes = 40
		headerBytes     = fileHeaderBytes + infoHeaderBytes
	)
	if len(bmp) < headerBytes || bmp[0] != 'B' || bmp[1] != 'M' {
		return nil, "BMP file header is not recognized"
	}
	if int64(binary.LittleEndian.Uint32(bmp[2:6])) != int64(len(bmp)) {
		return nil, "BMP file length does not match the bounded image block"
	}
	bitmapHeaderSize := int64(binary.LittleEndian.Uint32(bmp[14:18]))
	pixelOffset := int64(binary.LittleEndian.Uint32(bmp[10:14]))
	if bitmapHeaderSize < infoHeaderBytes || fileHeaderBytes+bitmapHeaderSize > int64(len(bmp)) ||
		pixelOffset < fileHeaderBytes+bitmapHeaderSize || pixelOffset > int64(len(bmp)) {
		return nil, "BMP header bounds are not recognized"
	}
	width := int64(int32(binary.LittleEndian.Uint32(bmp[18:22])))
	height := int64(int32(binary.LittleEndian.Uint32(bmp[22:26])))
	if width <= 0 || height == 0 || binary.LittleEndian.Uint16(bmp[26:28]) != 1 {
		return nil, "BMP dimensions or planes are not recognized"
	}
	if height < 0 {
		height = -height
	}
	bitCount := int64(binary.LittleEndian.Uint16(bmp[28:30]))
	components, bitsPerSample := bmpSampleLayout(bitCount)
	if components == 0 || bitsPerSample == 0 {
		return nil, "BMP bit-count layout is not recognized"
	}

	result := &DecodedContentBinary{
		MediaType:     "image/bmp",
		Width:         width,
		Height:        height,
		BitsPerSample: bitsPerSample,
		Components:    components,
	}
	return result, ""
}

func bmpSampleLayout(bitCount int64) (components, bitsPerSample int64) {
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
