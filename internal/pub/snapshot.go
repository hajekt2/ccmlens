package pub

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
)

// JSONSchemaVersion is the compatibility boundary for the package report JSON.
const JSONSchemaVersion = 6

// PackageReportKind names the document. A stored report says what it is, so a
// consumer never has to infer it from the fields that happen to be present.
const PackageReportKind = "package_report"

// Code origins reported alongside a code body, so consumers can tell the
// package's own source from a body reconstructed out of the compiled form.
const (
	codeOriginStoredSource  = "stored_source"
	codeOriginReconstructed = "reconstructed"
)

type JSONMode string

const (
	JSONModeStandard JSONMode = "standard"
	JSONModeDetailed JSONMode = "detailed"
)

// Detailed reports whether the mode includes code, arguments, and wording.
func (mode JSONMode) Detailed() bool { return mode == JSONModeDetailed }

// Weaker returns the shallower of two modes. Comparing a detailed projection
// with a standard one can only be done at standard depth: the fields the
// standard side never carried are absent, not empty.
func (mode JSONMode) Weaker(other JSONMode) JSONMode {
	if mode == JSONModeStandard || other == JSONModeStandard {
		return JSONModeStandard
	}
	return JSONModeDetailed
}

// SnapshotObject is one object as the report describes it. It is the only
// projection of a PackageObject that leaves this package: the report JSON
// encodes it, a stored report decodes back into it, and the diff compares it.
// Internal parser bookkeeping - catalog offsets, type codes, and record
// pointers - has no field here, which is what keeps it out of public output.
// Those are positions inside one file, meaningless to anything outside this
// parser.
//
// The catalog's local id is not in that list. It is not a position but the
// object's identity in the Design repository the package was built from
// (BIN_CONTENTS.OI), so it is reported as oi: it is the only key that survives a
// rename and the only one that can pair a package object with the database
// object it was built from.
type SnapshotObject struct {
	ObjectType string `json:"object_type"`
	Name       string `json:"name"`
	// OI is the object's Design repository identity, taken from the catalog row.
	// It is unique per object type within one package, not across types, so a
	// pairing key is the pair (object_type, oi). It is meaningful only within one
	// repository lineage - a database and the packages built from it - because two
	// unrelated repositories number their objects independently. Null when the
	// catalog row carries none.
	OI          *uint32         `json:"oi"`
	Version     *float64        `json:"version"`
	LastEditISO string          `json:"last_edit_iso"`
	Owner       string          `json:"owner"`
	Font        *FontProperties `json:"font,omitempty"`
	// NamedColors is present only on the Named Colors object: the decoded
	// palette a run's selector-50 ordinal selects from.
	NamedColors      []NamedColor               `json:"named_colors,omitempty"`
	DataType         string                     `json:"data_type,omitempty"`
	CalcMethod       string                     `json:"calc_method,omitempty"`
	ComputeTime      string                     `json:"compute_time,omitempty"`
	PostSort         string                     `json:"post_sort,omitempty"`
	VariableSettings *VariableSettings          `json:"variable_settings,omitempty"`
	Availability     []PackageFieldAvailability `json:"availability,omitempty"`
	FileInfo         *FileInfo                  `json:"file_info,omitempty"`
	Arguments        []string                   `json:"arguments,omitempty"`
	ArgumentDetails  []FunctionArgumentDetails  `json:"argument_details,omitempty"`
	Code             *string                    `json:"code,omitempty"`
	CodeOrigin       string                     `json:"code_origin,omitempty"`
	TextContent      []string                   `json:"text_content,omitempty"`
	TextBlocks       []ParagraphBlock           `json:"text_blocks,omitempty"`
	TextRuns         []TextRun                  `json:"text_runs,omitempty"`
	// ComposedTextBlocks and ComposedTextRuns are the flattened composed stream
	// of a Page or Page Template owner. See
	// PackageObject, which documents why it is a separate question from the
	// owner's own text rather than a wider answer to it.
	ComposedTextBlocks []ParagraphBlock `json:"composed_text_blocks,omitempty"`
	ComposedTextRuns   []TextRun        `json:"composed_text_runs,omitempty"`
}

// PackageSnapshot is a whole package as the report describes it, and the
// document the report JSON is.
//
// Everything a consumer needs to decide what this may safely be compared with
// travels with it: the schema version, the document kind, the depth it was
// produced at, the object types it was narrowed to, the digest of the package
// bytes behind it, the tool that produced it, and the limits that applied while
// it was produced.
type PackageSnapshot struct {
	SchemaVersion int      `json:"schema_version"`
	Kind          string   `json:"kind"`
	JSONMode      JSONMode `json:"json_mode"`
	ToolVersion   string   `json:"tool_version"`
	File          string   `json:"file"`
	SHA256        string   `json:"sha256"`
	// ObjectTypes is the --type selection the inventory was narrowed to, absent
	// when it covers the whole package. Two snapshots narrowed differently
	// describe different scopes and must not be compared.
	ObjectTypes []string       `json:"object_types,omitempty"`
	Overview    map[string]any `json:"overview"`
	// Format is the container generation this package belongs to and what this
	// build reads from it. It travels with the document because an absent field
	// means different things on different generations, and a stored report
	// outlives the run that could have explained it.
	Format           FormatGeneration     `json:"format"`
	Summary          map[string]any       `json:"summary"`
	Warnings         []string             `json:"warnings,omitempty"`
	UnsupportedTypes []UnknownCatalogType `json:"unsupported_types,omitempty"`
	Objects          []SnapshotObject     `json:"objects"`
}

// NewPackageSnapshot projects a parsed report onto its public form.
func NewPackageSnapshot(report *PackageReport) PackageSnapshot {
	objects := make([]SnapshotObject, 0, len(report.Objects))
	for _, object := range report.Objects {
		objects = append(objects, snapshotObject(object, report.Mode.Detailed()))
	}
	return PackageSnapshot{
		SchemaVersion: JSONSchemaVersion, Kind: PackageReportKind, JSONMode: report.Mode,
		ToolVersion: buildinfo.Version, File: report.File, SHA256: report.SHA256,
		ObjectTypes: report.ObjectTypes, Overview: report.Overview, Format: report.Format,
		Summary:  report.Summary,
		Warnings: report.Warnings, UnsupportedTypes: report.UnknownCatalogTypes, Objects: objects,
	}
}

// snapshotObject projects one object onto its public form. It is the only place
// that mapping exists, so an object a report encodes and one a streaming reader
// hands to its visitor are described by the same fields.
func snapshotObject(object PackageObject, detailed bool) SnapshotObject {
	item := SnapshotObject{ObjectType: object.ObjectType, Name: object.Name, OI: copyUint32(object.LocalID),
		Version:     object.Version,
		LastEditISO: object.LastEditISO, Owner: object.Owner, Font: object.Font,
		NamedColors: object.NamedColors, DataType: object.DataType,
		CalcMethod: object.CalcMethod, ComputeTime: object.ComputeTime, PostSort: object.PostSort,
		VariableSettings: object.VariableSettings, Availability: object.Availability, FileInfo: object.FileInfo}
	if detailed {
		item.Arguments = object.Arguments
		item.ArgumentDetails = object.ArgumentDetails
		item.TextContent = object.TextContent
		item.TextBlocks = object.TextBlocks
		item.TextRuns = object.TextRuns
		item.ComposedTextBlocks = object.ComposedTextBlocks
		item.ComposedTextRuns = object.ComposedTextRuns
		if object.Code != nil {
			code, origin := objectCode(*object.Code)
			item.Code, item.CodeOrigin = stringPtr(code), origin
		}
	}
	return item
}

// objectCode picks the body to report. Detail mode returns what the author
// typed: the Design source the package stores beside the compiled block. The
// reconstruction from compiled code is the fallback for artifacts that carry no
// stored source, which is the normal case for condition-editor rules. The
// compiled block itself is decoded but not emitted.
func objectCode(artifact CodeArtifact) (string, string) {
	if artifact.SourceText != "" {
		return artifact.SourceText, codeOriginStoredSource
	}
	return reconstructDesignSource(artifact), codeOriginReconstructed
}

// WriteSnapshot writes the snapshot document to out, one object at a time.
//
// A detailed report of a large package is hundreds of megabytes, and encoding it
// as one value holds the whole document in memory before its first byte reaches
// the destination. The document is therefore written in two parts: the fields
// that describe the snapshot, then each object as it is reached. The bytes are
// the ones a single encode of the whole snapshot produces, indented or compact
// as asked, which is a promise every stored report and every comparison relies on.
func WriteSnapshot(out io.Writer, snapshot PackageSnapshot, compact bool) error {
	// The objects are dropped from this encode by shadowing the field with an
	// always-omitted one, so the encoder still writes every other field and a
	// field added later cannot be forgotten here.
	describe := struct {
		PackageSnapshot
		Objects *struct{} `json:"objects,omitempty"`
	}{PackageSnapshot: snapshot}
	fields, err := encodeJSONValue(describe, "", compact)
	if err != nil {
		return err
	}
	// A whole document ends with its closing brace, which the objects are
	// inserted in front of. Trimming it and the line it starts leaves the last
	// described field open for the member that follows it.
	closing := []byte("}")
	if !compact {
		closing = []byte("\n}")
	}
	fields = bytes.TrimSuffix(fields, closing)

	buffered := bufio.NewWriterSize(out, 1<<16)
	if err := writeSnapshotDocument(buffered, fields, snapshot.Objects, compact); err != nil {
		return err
	}
	if err := buffered.Flush(); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}

// writeSnapshotDocument writes what follows the described fields: the objects
// member and its elements, one element at a time, then the document's close.
func writeSnapshotDocument(out io.Writer, fields []byte, objects []SnapshotObject, compact bool) error {
	member := ",\n  \"objects\": "
	if compact {
		member = `,"objects":`
	}
	if err := writeJSONBytes(out, fields); err != nil {
		return err
	}
	if err := writeJSONString(out, member); err != nil {
		return err
	}
	switch {
	case objects == nil:
		if err := writeJSONString(out, "null"); err != nil {
			return err
		}
	case len(objects) == 0:
		if err := writeJSONString(out, "[]"); err != nil {
			return err
		}
	default:
		if err := writeSnapshotObjects(out, objects, compact); err != nil {
			return err
		}
	}
	end := "\n}\n"
	if compact {
		end = "}\n"
	}
	return writeJSONString(out, end)
}

// writeSnapshotObjects writes the objects array itself.
//
// An indented object element sits two levels inside the document, so its own
// brace is four spaces in and its members two more. Encoding it with that prefix
// and the same indent yields exactly the bytes the whole document would have
// carried, because an element's formatting does not depend on what precedes it.
func writeSnapshotObjects(out io.Writer, objects []SnapshotObject, compact bool) error {
	open, element, separator, close := "[\n", "    ", ",\n", "\n  ]"
	if compact {
		open, element, separator, close = "[", "", ",", "]"
	}
	if err := writeJSONString(out, open); err != nil {
		return err
	}
	for index := range objects {
		if index > 0 {
			if err := writeJSONString(out, separator); err != nil {
				return err
			}
		}
		encoded, err := encodeJSONValue(objects[index], element, compact)
		if err != nil {
			return err
		}
		if err := writeJSONString(out, element); err != nil {
			return err
		}
		if err := writeJSONBytes(out, encoded); err != nil {
			return err
		}
	}
	return writeJSONString(out, close)
}

// writeJSONString and writeJSONBytes report a destination that stopped taking
// bytes as the encoding failure it is.
func writeJSONString(out io.Writer, text string) error {
	_, err := io.WriteString(out, text)
	return encodeJSONError(err)
}

func writeJSONBytes(out io.Writer, written []byte) error {
	_, err := out.Write(written)
	return encodeJSONError(err)
}

func encodeJSONError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("encode JSON: %w", err)
}

// encodeJSONValue encodes one value the way the encoder encodes it inside a
// document: at prefix as its indentation, without escaping HTML, and without the
// line break the encoder ends a document with.
func encodeJSONValue(value any, prefix string, compact bool) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent(prefix, "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// WriteJSONReport writes a package report as the report document, one object at
// a time, so a caller whose destination can take the bytes as they arrive never
// holds the document.
func WriteJSONReport(out io.Writer, report *PackageReport, compact bool) error {
	return WriteSnapshot(out, NewPackageSnapshot(report), compact)
}

// ParsePackageSnapshot reads a stored report back.
//
// Every check here exists because a stored report outlives the run that made
// it. A file that is not this document, or is a version whose fields this build
// does not know, is refused rather than read for whatever happens to parse: a
// comparison built on a misread report would be wrong without being obviously
// wrong.
func ParsePackageSnapshot(data []byte, path string) (PackageSnapshot, error) {
	var snapshot PackageSnapshot
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&snapshot); err != nil {
		return PackageSnapshot{}, fmt.Errorf("read %s: not a package report: %w", path, err)
	}
	if snapshot.Kind != PackageReportKind {
		kind := snapshot.Kind
		if kind == "" {
			kind = "none"
		}
		return PackageSnapshot{}, fmt.Errorf("read %s: document kind is %s, want %s", path, kind, PackageReportKind)
	}
	if snapshot.SchemaVersion != JSONSchemaVersion {
		return PackageSnapshot{}, fmt.Errorf(
			"read %s: schema_version %d, want %d; regenerate the report with this build",
			path, snapshot.SchemaVersion, JSONSchemaVersion)
	}
	if snapshot.JSONMode != JSONModeStandard && snapshot.JSONMode != JSONModeDetailed {
		return PackageSnapshot{}, fmt.Errorf("read %s: json_mode %q, want standard or detailed", path, snapshot.JSONMode)
	}
	if snapshot.Objects == nil {
		snapshot.Objects = []SnapshotObject{}
	}
	return snapshot, nil
}

// FilterSnapshotByObjectTypes narrows a snapshot to the given object types and
// records the narrowing, so a snapshot always states the scope it describes.
func FilterSnapshotByObjectTypes(snapshot PackageSnapshot, objectTypes []string) PackageSnapshot {
	if len(objectTypes) == 0 {
		return snapshot
	}
	selected := make(map[string]struct{}, len(objectTypes))
	for _, objectType := range objectTypes {
		selected[objectType] = struct{}{}
	}
	objects := make([]SnapshotObject, 0, len(snapshot.Objects))
	counts := make(map[string]int, len(objectTypes))
	for _, object := range snapshot.Objects {
		if _, ok := selected[object.ObjectType]; !ok {
			continue
		}
		objects = append(objects, object)
		counts[object.ObjectType]++
	}
	filtered := snapshot
	filtered.Objects = objects
	filtered.ObjectTypes = narrowScope(snapshot.ObjectTypes, objectTypes)
	filtered.Summary = make(map[string]any, len(snapshot.Summary))
	for key, value := range snapshot.Summary {
		filtered.Summary[key] = value
	}
	filtered.Summary["object_count"] = len(objects)
	filtered.Summary["counts_by_type"] = orderedCounts(counts)
	updateVariableDefaultSummary(filtered.Summary, objects)
	return filtered
}

// narrowScope intersects an existing selection with a new one. A nil scope is
// the whole package, so intersecting it yields the new selection outright.
func narrowScope(existing, applied []string) []string {
	if len(existing) == 0 {
		return sortedUnique(applied)
	}
	keep := make(map[string]struct{}, len(applied))
	for _, objectType := range applied {
		keep[objectType] = struct{}{}
	}
	var scope []string
	for _, objectType := range existing {
		if _, ok := keep[objectType]; ok {
			scope = append(scope, objectType)
		}
	}
	return sortedUnique(scope)
}

func sortedUnique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	sort.Strings(unique)
	return unique
}
