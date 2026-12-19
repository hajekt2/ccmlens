package pub

import (
	"bytes"
	"fmt"
)

const (
	// packageHeaderSearchStart and packageHeaderSearchEnd bound the search for
	// the marker.
	//
	// The prologue in front of the marker has grown twice in this format's
	// history and the marker sits at three offsets: 0x28 in 5.05,
	// 0x2C from 8.00 through 16.03, and 0x30 from 16.06. Everything after the
	// marker is identical across all of them, so the marker - not a fixed
	// offset - is what the header is read from. The window extends past 0x30 so
	// that a version with a longer prologue is read rather than rejected.
	packageHeaderSearchStart = 0x20
	packageHeaderSearchEnd   = 0x40

	packageMinimumSize = 0x84
	// packageWriterVersionOffset holds the version of the format that produced
	// the file, which runs slightly ahead of the Design Manager version in the
	// catalog. It is the fallback identity for a file whose catalog is
	// unreachable.
	packageWriterVersionOffset = 0x00
	packageDeclaredSizeOffset  = 0x18
	packageSizeTrailer         = 12
	packageMagicOne            = 12345679
	packageMagicOneDBCS        = 97654321
	packageMagicTwo            = 87654321
	packageMagicTwoBatch       = 11111111
)

// packageExactSizeMinimumVersion is the lowest version whose declared size
// covers the whole file.
//
// From 8.06 the value at 0x18 plus the twelve-byte trailer equals the file
// length exactly, and a file longer than that without the end marker is
// corrupt. Below it the field means something weaker: 8.00 stores a value that
// falls thousands of bytes short of the file, and 5.05 leaves it zero. Those are
// reported rather than refused, because the catalog behind them reads correctly.
const packageExactSizeMinimumVersion = 806000

var packageHeaderMarker = []byte("\x13ExstreamPackageFile")
var packageEndMarker = []byte{0, 0, 0, 0, 0, 0, 0, 0, 0x57, 0x07, 0xf0, 0x42}

// packageMarker is where the header marker was found and which string width it
// was written in.
type packageMarker struct {
	start int
	end   int
	wide  bool
}

// findPackageMarker locates the header marker. Both forms are accepted at every
// offset in the window: the plain single-byte-prefixed string, and the tagged
// wide form the DBCS packages use.
//
// Each candidate offset is rejected on its first byte before anything is
// decoded. The two forms are distinguishable there and nowhere cheaper: a
// single-byte-prefixed string of this length opens with its length, 0x13, and
// the wide form can only be reached through the 0xFFFE width tag, which opens
// with 0xFF. Nothing else can match, so the full compare and the string decode
// run at most once per call. This is a hot path - it answers the archive's
// string width, which is asked once per variable and once per content record -
// so it has to stay as cheap as a fixed-offset check.
func findPackageMarker(data []byte) (packageMarker, bool) {
	for offset := packageHeaderSearchStart; offset <= packageHeaderSearchEnd; offset += 4 {
		if offset >= len(data) {
			break
		}
		switch data[offset] {
		case packageHeaderMarker[0]:
			if offset+len(packageHeaderMarker) <= len(data) &&
				bytes.Equal(data[offset:offset+len(packageHeaderMarker)], packageHeaderMarker) {
				return packageMarker{start: offset, end: offset + len(packageHeaderMarker)}, true
			}
		case 0xFF:
			start, length, wide, ok := encodedStringDetails(data, offset)
			if ok && wide && decodeWideText(data[start:start+length]) == "ExstreamPackageFile" {
				return packageMarker{start: offset, end: start + length, wide: true}, true
			}
		}
	}
	return packageMarker{}, false
}

// packageUsesWideStrings reports whether the archive's strings are the tagged
// wide form. It is answered by the marker itself, which is the first string in
// the file, rather than by a fixed offset that only holds for one generation.
func packageUsesWideStrings(data []byte) bool {
	marker, ok := findPackageMarker(data)
	return ok && marker.wide
}

func packageHeaderEnd(data []byte) (int, bool) {
	marker, ok := findPackageMarker(data)
	return marker.end, ok
}

// packageFormatVersion is the Design Manager version the package declares,
// falling back to the format version in the first word when the catalog cannot
// be reached. Both live at offsets that do not move between package
// generations, so this answers for a package that does not otherwise parse.
func packageFormatVersion(data []byte) uint32 {
	if len(data) < catalogAnchorOffset+4 {
		return 0
	}
	anchor := int(u32(data, catalogAnchorOffset))
	if anchor > 0 && anchor+catalogHeaderSize <= len(data) && u32(data, anchor) == catalogMagic {
		return u32(data, anchor+4)
	}
	if len(data) >= packageWriterVersionOffset+4 {
		return u32(data, packageWriterVersionOffset)
	}
	return 0
}

// validatePackage checks the fixed header and returns whatever the check found
// worth reporting but not worth refusing over.
//
// The size rules are version-aware. A declared size larger than the file is
// always corruption and is always refused. A file longer than its declared size
// is refused only from 8.06, where the field is exact; below that it is reported
// as a warning, because the older formats do not describe the whole file and
// refusing them would reject packages whose catalogs read perfectly.
func validatePackage(data []byte) ([]string, error) {
	if len(data) < packageMinimumSize {
		return nil, fmt.Errorf("invalid package: file is too small (%d bytes, need at least %d)", len(data), packageMinimumSize)
	}
	if _, ok := findPackageMarker(data); !ok {
		return nil, fmt.Errorf("invalid package: no ExstreamPackageFile header marker between offset 0x%x and 0x%x",
			packageHeaderSearchStart, packageHeaderSearchEnd)
	}
	magicOne := u32(data, 0x04)
	magicTwo := u32(data, 0x08)
	if (magicOne != packageMagicOne && magicOne != packageMagicOneDBCS) || (magicTwo != packageMagicTwo && magicTwo != packageMagicTwoBatch) {
		return nil, fmt.Errorf("invalid package: fixed header constants do not match the Exstream package format")
	}

	version := packageFormatVersion(data)
	declared := uint64(u32(data, packageDeclaredSizeOffset))
	if declared == 0 && version < packageExactSizeMinimumVersion {
		// 5.05 leaves the field unused. There is nothing to check it against.
		return nil, nil
	}
	declaredSize := declared + packageSizeTrailer
	if declaredSize > uint64(len(data)) {
		return nil, fmt.Errorf("invalid package: declared size is %d bytes but file contains %d", declaredSize, len(data))
	}
	if declaredSize == uint64(len(data)) || bytes.HasSuffix(data, packageEndMarker) {
		return nil, nil
	}
	trailing := uint64(len(data)) - declaredSize
	if version >= packageExactSizeMinimumVersion {
		return nil, fmt.Errorf("invalid package: file contains %d bytes after its declared size without a valid package terminator", trailing)
	}
	return []string{fmt.Sprintf(
		"package declares %d bytes but the file holds %d and carries no terminator, which is normal for Exstream %s",
		declaredSize, len(data), generationLabel(version))}, nil
}
