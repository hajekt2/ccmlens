package pub

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
)

// InspectionSchemaVersion is the compatibility boundary for the inspection
// document. It is independent of the report, diff, and error versions: an
// inspection is its own document kind and evolves for its own reasons.
const InspectionSchemaVersion = 1

// PackageInspectionKind names the document.
const PackageInspectionKind = "package_inspection"

// Whether a full report could be produced from the file.
const (
	ParseStatusOK     = "ok"
	ParseStatusFailed = "failed"
)

// PackageContainer is what the fixed header says about the file, read at the
// four offsets that do not move between package generations.
//
// Everything here is recovered before the catalog is walked and before any
// payload is decoded, which is what lets an inspection answer for a package this
// build cannot fully parse.
type PackageContainer struct {
	// SizeBytes is the file's actual length.
	SizeBytes int64 `json:"size_bytes"`
	// WriterVersion is the first word: the format version stored at the start of
	// the file. It runs slightly ahead of the Design Manager version.
	WriterVersion uint32 `json:"writer_version"`
	// HeaderMarkerOffset is where the ExstreamPackageFile marker was found. It
	// sits at 0x28, 0x2C, or 0x30, and is the anchor every other header field is
	// read from.
	HeaderMarkerOffset *int `json:"header_marker_offset"`
	// WideStrings reports the tagged UTF-16 string form used by DBCS packages.
	WideStrings bool `json:"wide_strings"`
	// CatalogAnchor is the offset the header points the object index at.
	CatalogAnchor uint32 `json:"catalog_anchor"`
	// CatalogMagicOK reports whether the index header was found where the
	// anchor points. When false, nothing below the header can be trusted.
	CatalogMagicOK bool `json:"catalog_magic_ok"`
	// CatalogRows is the row count the index declares, which is not the same as
	// the object count a report emits: rows a parser filters never become
	// objects.
	CatalogRows uint32 `json:"catalog_rows"`
	// DeclaredSizeBytes is the length the header claims, including the trailer.
	DeclaredSizeBytes uint64 `json:"declared_size_bytes"`
	// EndMarker reports the twelve-byte package terminator.
	EndMarker bool `json:"end_marker"`
}

// PackageInspection is what can be read from a file without committing to
// parsing it.
//
// It exists because refusing a file and explaining it are different jobs. A
// report has to be right or absent; an inspection only has to say what is
// there, so it answers for a package from a version this build has never seen,
// and for one whose catalog does not walk. It fails only when the file cannot
// be read from disk.
type PackageInspection struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
	ToolVersion   string `json:"tool_version"`
	File          string `json:"file"`
	SHA256        string `json:"sha256"`
	// Recognized reports whether this is an Exstream package at all: the header
	// marker and the fixed constants behind it.
	Recognized bool             `json:"recognized"`
	Container  PackageContainer `json:"container"`
	// Format is the generation the version places it in. It is reported for an
	// unrecognized file too, where it says so rather than guessing.
	Format FormatGeneration `json:"format"`
	// Overview is the header metadata, absent when the header could not be read.
	// The keys match the report document's overview.
	Overview map[string]any `json:"overview,omitempty"`
	// ParseStatus reports whether a full report was produced from this file, and
	// ParseError says why not. An inspection runs the real parse rather than
	// predicting it, so the answer matches the default report output.
	ParseStatus string `json:"parse_status"`
	ParseError  string `json:"parse_error,omitempty"`
	// ObjectCount is the number of objects a successful parse produced.
	ObjectCount *int     `json:"object_count,omitempty"`
	Notes       []string `json:"notes,omitempty"`
}

// InspectPackage reads a package as far as it can and reports what it found.
//
// The only error it returns is a failure to read the file. A file that is not a
// package, a package from an unknown version, and a package whose catalog does
// not walk all produce a document rather than an error, because a caller asking
// what a file is has not yet been told it cannot be parsed.
func InspectPackage(path string) (*PackageInspection, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read package: %w", err)
	}
	return inspectPackageData(path, data), nil
}

func inspectPackageData(path string, data []byte) *PackageInspection {
	digest := sha256.Sum256(data)
	inspection := &PackageInspection{
		SchemaVersion: InspectionSchemaVersion,
		Kind:          PackageInspectionKind,
		ToolVersion:   buildinfo.Version,
		File:          path,
		SHA256:        hex.EncodeToString(digest[:]),
		Container:     PackageContainer{SizeBytes: int64(len(data))},
		ParseStatus:   ParseStatusFailed,
	}

	marker, markerOK := findPackageMarker(data)
	if markerOK {
		offset := marker.start
		inspection.Container.HeaderMarkerOffset = &offset
		inspection.Container.WideStrings = marker.wide
	}
	if len(data) >= packageWriterVersionOffset+4 {
		inspection.Container.WriterVersion = u32(data, packageWriterVersionOffset)
	}
	if len(data) >= packageDeclaredSizeOffset+4 {
		inspection.Container.DeclaredSizeBytes = uint64(u32(data, packageDeclaredSizeOffset)) + packageSizeTrailer
	}
	inspection.Container.EndMarker = bytes.HasSuffix(data, packageEndMarker)
	if len(data) >= catalogAnchorOffset+4 {
		anchor := u32(data, catalogAnchorOffset)
		inspection.Container.CatalogAnchor = anchor
		if int(anchor) > 0 && int(anchor)+catalogHeaderSize <= len(data) && u32(data, int(anchor)) == catalogMagic {
			inspection.Container.CatalogMagicOK = true
			inspection.Container.CatalogRows = u32(data, int(anchor)+8)
		}
	}
	inspection.Recognized = markerOK && validatePackageMagic(data) == nil
	inspection.Format = describeGeneration(packageFormatVersion(data))

	// The parse is run rather than predicted, so the status reported here is the
	// one the default report output would produce for the same file.
	report, err := buildPackageReportData(path, data, false)
	if err != nil {
		inspection.ParseError = err.Error()
	} else {
		inspection.ParseStatus = ParseStatusOK
		count := len(report.Objects)
		inspection.ObjectCount = &count
		inspection.Overview = report.Overview
		inspection.Notes = report.Warnings
	}
	if inspection.Overview == nil {
		if header := headerOverview(data); len(header) > 0 {
			inspection.Overview = header
		}
	}
	if !inspection.Recognized {
		inspection.Notes = append(inspection.Notes,
			"no Exstream package header was found; nothing below the file digest is meaningful")
	}
	return inspection
}

// validatePackageMagic checks only the fixed constants, so the recognition flag
// does not depend on the size rules that vary by generation.
func validatePackageMagic(data []byte) error {
	if len(data) < packageMinimumSize {
		return fmt.Errorf("file is too small")
	}
	magicOne := u32(data, 0x04)
	magicTwo := u32(data, 0x08)
	if (magicOne != packageMagicOne && magicOne != packageMagicOneDBCS) || (magicTwo != packageMagicTwo && magicTwo != packageMagicTwoBatch) {
		return fmt.Errorf("fixed header constants do not match")
	}
	return nil
}

// headerOverview reads the header metadata on its own, for a file whose catalog
// never walked. The fields after the marker are laid out identically in every
// package generation, so this succeeds wherever the marker was found even when
// the object index behind it does not.
func headerOverview(data []byte) map[string]any {
	header := readPackageHeader(data)
	overview := map[string]any{}
	for key, value := range map[string]*string{
		"creation_date":       header.creationDate,
		"created_by":          header.createdBy,
		"application":         header.appName,
		"application_revised": header.appRevisedDate,
		"application_version": headerAppVersion(header),
		"package_as_of_date":  header.asOfDate,
	} {
		if value != nil {
			overview[key] = *value
		}
	}
	if value := extractPackageObjectVersion(data); value != nil {
		overview["package_object_version"] = *value
	}
	if len(overview) == 0 {
		return nil
	}
	return overview
}

// EncodeInspection renders the document the way the CLI's other JSON is
// rendered, so one decoder reads all of it.
func EncodeInspection(inspection *PackageInspection, compact bool) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(inspection); err != nil {
		return "", fmt.Errorf("encode the inspection document: %w", err)
	}
	return out.String(), nil
}

// FormatTextInspection renders the inspection for a terminal. It is not the
// package report: the report has a fixed shape, and this says things the report
// has no line for.
func FormatTextInspection(inspection *PackageInspection) string {
	var out strings.Builder
	fmt.Fprintf(&out, "File                  : %s\n", inspection.File)
	fmt.Fprintf(&out, "SHA-256               : %s\n", inspection.SHA256)
	fmt.Fprintf(&out, "Size                  : %d bytes\n", inspection.Container.SizeBytes)
	fmt.Fprintf(&out, "Exstream package      : %s\n", yesNo(inspection.Recognized))
	out.WriteString("\nContainer\n")
	fmt.Fprintf(&out, "  Header marker offset: %s\n", offsetText(inspection.Container.HeaderMarkerOffset))
	fmt.Fprintf(&out, "  String width        : %s\n", stringWidth(inspection.Container.WideStrings))
	fmt.Fprintf(&out, "  Writer version      : %s\n", versionText(inspection.Container.WriterVersion))
	fmt.Fprintf(&out, "  Declared size       : %d bytes\n", inspection.Container.DeclaredSizeBytes)
	fmt.Fprintf(&out, "  End marker          : %s\n", yesNo(inspection.Container.EndMarker))
	fmt.Fprintf(&out, "  Catalog anchor      : 0x%x\n", inspection.Container.CatalogAnchor)
	fmt.Fprintf(&out, "  Catalog readable    : %s\n", yesNo(inspection.Container.CatalogMagicOK))
	fmt.Fprintf(&out, "  Catalog rows        : %d\n", inspection.Container.CatalogRows)

	out.WriteString("\nFormat generation\n")
	fmt.Fprintf(&out, "  Exstream line       : %s\n", inspection.Format.Label)
	fmt.Fprintf(&out, "  Design Manager      : %s\n", versionOrUnknown(inspection.Format.DesignManagerVersion))
	fmt.Fprintf(&out, "  Support             : %s\n", inspection.Format.Support)
	fmt.Fprintf(&out, "  Note                : %s\n", inspection.Format.Note)
	for _, decoder := range decoderRows(inspection.Format.Decoders) {
		fmt.Fprintf(&out, "  %-20s: %s\n", decoder.label, decoder.state)
	}

	out.WriteString("\nParse\n")
	fmt.Fprintf(&out, "  Status              : %s\n", inspection.ParseStatus)
	if inspection.ParseError != "" {
		fmt.Fprintf(&out, "  Error               : %s\n", inspection.ParseError)
	}
	if inspection.ObjectCount != nil {
		fmt.Fprintf(&out, "  Objects             : %d\n", *inspection.ObjectCount)
	}
	if len(inspection.Overview) > 0 {
		out.WriteString("\nOverview\n")
		for _, key := range []string{"creation_date", "created_by", "application", "application_revised",
			"application_version", "package_object_version", "package_as_of_date"} {
			if value, ok := inspection.Overview[key]; ok && value != nil && fmt.Sprint(value) != "" {
				fmt.Fprintf(&out, "  %-*s: %v\n", overviewLabelWidth, key, value)
			}
		}
	}
	for _, note := range inspection.Notes {
		fmt.Fprintf(&out, "\nnote: %s\n", note)
	}
	return out.String()
}

// overviewLabelWidth is wide enough for the longest overview key, so the values
// stay in one column.
const overviewLabelWidth = len("package_object_version")

type decoderRow struct{ label, state string }

func decoderRows(decoders FormatDecoders) []decoderRow {
	return []decoderRow{
		{"inventory", decoders.Inventory},
		{"variable_settings", decoders.VariableSettings},
		{"code", decoders.Code},
		{"text_content", decoders.TextContent},
		{"text_blocks", decoders.TextBlocks},
		{"file_info", decoders.FileInfo},
	}
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func stringWidth(wide bool) string {
	if wide {
		return "wide (UTF-16)"
	}
	return "single-byte"
}

func offsetText(offset *int) string {
	if offset == nil {
		return "not found"
	}
	return fmt.Sprintf("0x%x", *offset)
}

func versionText(version uint32) string {
	if version == 0 {
		return "unknown"
	}
	return fmt.Sprint(version)
}

func versionOrUnknown(version string) string {
	if version == "" {
		return "unknown"
	}
	return version
}
