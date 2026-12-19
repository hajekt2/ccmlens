// Package designstate holds the canonical design-state contract: one document
// shape that describes an Exstream design regardless of which of the two
// sources it was read from.
//
// The repository database is where a design is developed and a .pub package is
// what gets deployed. One document shape describes either source and compares
// them in the same vocabulary.
//
// # What lives here and what does not
//
// This package is presentation vocabulary. It states what a design object is
// called, how objects are ordered, what a paragraph or a code artifact looks
// like as public output, and how a document says that a field could not be
// compared. It contains no reader, no query, and no byte-level knowledge.
//
// internal/payload keeps the format serialization knowledge, and this package
// may reach it for the enumerations both CLIs already share. It must not import
// internal/exstream or internal/pub: those two produce documents in this shape,
// so a dependency the other way would make the contract depend on its own
// producers.
//
// # The three rules a consumer needs
//
// Identity. Every object carries {object_type, oi, version, name}. The OI is
// the primary pairing key, and it is the same number on both sides: a package
// catalog row's local id is the database OI it was built from. OIs are
// meaningful within one repository lineage - a database and the packages built
// from it - and mean nothing across unrelated repositories, so a consumer
// comparing two lineages must fall back to name and path.
//
// Ordering. Every collection has one documented order and Normalize imposes it,
// so the same state rendered twice is byte-identical and a diff over two
// documents never reports a reordering that is only an encoder artefact.
//
// Absence. A field that is not there means one of three things, and the three
// are not interchangeable. See availability.go; the short version is that a
// document declares the paths it could not fill and why, and everything it does
// not declare is real.
//
// See docs/design-state-contract.md for the prose contract and the per-source
// field availability table.
package designstate

// SchemaVersion is the compatibility boundary for this document. A reader must
// refuse a version it does not know rather than reading whatever parses.
const SchemaVersion = 1

// Kind names the document, so a stored file identifies itself instead of being
// inferred from the fields that happen to be present.
const Kind = "design_state"

// VersionScale is the fixed relationship between a design version as an
// operator writes it and the integer this contract carries.
//
// The repository stores a version as hundredths and a package catalog stores
// the same number as versionX100, so package version 1.00 and database version
// 100 are the same fact written two ways. The contract normalizes to the
// integer hundredths, because that is exact: a diff over float versions would
// have to decide how close is equal, and there is no reading of the format that
// makes that necessary.
const VersionScale = 100

// Depth is how far a document was taken. It carries the same meaning in the
// package CLI and the design CLI, so a consumer that knows one knows the other.
type Depth string

const (
	// DepthStandard carries identity, structure, and settings.
	DepthStandard Depth = "standard"
	// DepthDetailed additionally carries code bodies and wording.
	DepthDetailed Depth = "detailed"
)

// Detailed reports whether the depth includes code and wording.
func (d Depth) Detailed() bool { return d == DepthDetailed }

// Weaker returns the shallower of two depths. Comparing a detailed document
// with a standard one can only be done at standard depth: on the standard side
// the deep fields were never produced, which is absence of the second kind and
// not emptiness.
func (d Depth) Weaker(other Depth) Depth {
	if d == DepthStandard || other == DepthStandard {
		return DepthStandard
	}
	return DepthDetailed
}

// SourceType names which of the two inputs a document was read from.
type SourceType string

const (
	SourceRepository SourceType = "repository"
	SourcePackage    SourceType = "package"
)

// Source is where the document came from, and it is the only part of the
// document that is allowed to differ between the two inputs.
//
// Everything a consumer needs to decide whether two documents may be compared
// travels here: which input, which repository state or which file, and for a
// package the container generation, because an absent field means different
// things on different generations and a stored document outlives the run that
// could have explained it.
type Source struct {
	Type SourceType `json:"type"`

	// Profile, Mode, and Dialect describe a repository document. Mode is the
	// version selector the design CLI accepts - "latest", "approved", or
	// "version:N" - so a document records which state was read rather than
	// leaving the reader to guess from a timestamp. Dialect is the driver the
	// repository was read through, because Access, SQLite, and SQL Server
	// copies of one repository are not always byte-identical.
	Profile string `json:"profile,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Dialect string `json:"dialect,omitempty"`

	// File, SHA256, and FormatGeneration describe a package document. The
	// digest is of the exact bytes parsed, so a document can be tied back to
	// the package it came from after both have been stored.
	File             string            `json:"file,omitempty"`
	SHA256           string            `json:"sha256,omitempty"`
	FormatGeneration *FormatGeneration `json:"format_generation,omitempty"`

	// Build records how a package file was built. Repackaging unchanged
	// content moves these values, so a diff shows them beside its inputs and
	// never counts them as a change.
	Build *PackageBuild `json:"build,omitempty"`
}

// PackageBuild is a package overview's record of one build: which object
// versions were packaged ("Approved only", "WIP for all users"), as of when,
// and when and by whom the package was created.
type PackageBuild struct {
	ObjectVersion string `json:"object_version,omitempty"`
	AsOfDate      string `json:"as_of_date,omitempty"`
	CreationDate  string `json:"creation_date,omitempty"`
	CreatedBy     string `json:"created_by,omitempty"`
}

// FormatGeneration is the container generation a package belongs to.
//
// It carries what the generation is and how far support for it has been taken,
// but not a per-decoder table: what a generation costs this document is stated
// as availability entries on the fields it could not fill, which is the form a
// diff engine can act on. A generation note explains; an availability entry
// decides.
type FormatGeneration struct {
	// Label is the Exstream major.minor line, for example "16.06".
	Label string `json:"label"`
	// DesignManagerVersion is the value the package's own catalog carries.
	DesignManagerVersion string `json:"design_manager_version,omitempty"`
	// Support is how far this generation has been taken.
	Support string `json:"support"`
	// Note explains the support level in one sentence.
	Note string `json:"note,omitempty"`
}

// Coverage states which of the two structural projections a document populates.
//
// A source that can prove containment fills Nodes; one that can only prove
// membership fills Objects; one that can do both fills both. Saying so at the
// top means a consumer never has to read an empty collection as a claim that
// the design has no structure.
type Coverage string

const (
	CoverageHierarchy Coverage = "hierarchy"
	CoverageInventory Coverage = "inventory"
	CoverageBoth      Coverage = "hierarchy-and-inventory"
)

// Hierarchy reports whether the coverage includes ordered structure.
func (c Coverage) Hierarchy() bool { return c == CoverageHierarchy || c == CoverageBoth }

// Inventory reports whether the coverage includes the flat object list.
func (c Coverage) Inventory() bool { return c == CoverageInventory || c == CoverageBoth }

// Scope names the part of a design a document was restricted to.
//
// A document that carries no scope describes the subject's whole design. A
// document that carries one describes only the documents it names: their node
// subtrees, the wording those subtrees own, and the objects those nodes and
// their wording reference. Nothing else is stated, so in a scoped document an
// absent object or node means "outside this scope" rather than "not in the
// design" - the opposite of an unscoped document, where an absent object is
// real emptiness.
//
// That makes the scope the comparison boundary: two documents may be diffed
// only when both are unscoped, or when both name the same documents. A scoped
// document compared against an unscoped one would report every object outside
// the scope as removed, which is a fact about the export rather than the
// design.
//
// Scope is declared rather than inferred because the two readings of an absent
// object are both plausible from the bytes and only the producer knows which
// one applies. It is one member rather than an entry in the availability list
// because it qualifies every node and object at once, and availability names
// single paths.
type DocumentScope struct {
	// Documents is the set of documents the document was restricted to, in the
	// identity the nodes themselves use. It is ordered by Normalize, so the same
	// scope written twice is byte-identical.
	Documents []Ref `json:"documents"`
}

// Matches reports whether this scope names the same documents as another.
//
// It compares identity, not order: Normalize already orders Documents, and two
// producers that named the same documents in a different order describe the
// same part of the design.
func (s *DocumentScope) Matches(other *DocumentScope) bool {
	if s == nil || other == nil {
		return s == nil && other == nil
	}
	if len(s.Documents) != len(other.Documents) {
		return false
	}
	for index := range s.Documents {
		if s.Documents[index] != other.Documents[index] {
			return false
		}
	}
	return true
}

// Identity is how an object is named and paired.
//
// ObjectType and Name are always present. OI is the repository object id, and
// it is the primary pairing key when both sides carry it; a document that could
// not produce it declares the path unavailable rather than emitting zero as if
// it were an id. Version is hundredths, see VersionScale.
type Identity struct {
	ObjectType string `json:"object_type"`
	Name       string `json:"name"`
	OI         int64  `json:"oi,omitempty"`
	Version    int64  `json:"version,omitempty"`
}

// Ref names another object from inside a document.
//
// It is Identity without a version on purpose: a reference points at an object,
// not at one of its versions, and the version that applies is whichever the
// document carries for the referenced object.
type Ref struct {
	ObjectType string `json:"object_type,omitempty"`
	Name       string `json:"name,omitempty"`
	OI         int64  `json:"oi,omitempty"`
}

// Property is one named repository or catalog fact about an object, kept as a
// name-value pair because the set differs by object type and neither source
// enumerates it exhaustively.
type Property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// PathElement is one ancestor on the way to a node. Seq is the owning
// relation's sequence number, which is what distinguishes two uses of the same
// object under one parent.
type PathElement struct {
	ObjectType string `json:"object_type"`
	Name       string `json:"name"`
	OI         int64  `json:"oi,omitempty"`
	Version    int64  `json:"version,omitempty"`
	Seq        int64  `json:"seq,omitempty"`
}

// Node is one ordered position in the design hierarchy.
//
// The parent is the last element of Path, so there is no separate parent field
// to disagree with it. Order is the source's own traversal ordinal and is
// unique within a document; it is what makes a rendered hierarchy reproducible
// without re-deriving the traversal.
type Node struct {
	Order        int64               `json:"order"`
	Identity     Identity            `json:"identity"`
	Seq          int64               `json:"seq,omitempty"`
	Path         []PathElement       `json:"path"`
	Properties   []Property          `json:"properties,omitempty"`
	Availability []FieldAvailability `json:"availability,omitempty"`
}

// Containment is one ordered child of an object, by reference. It is how a
// source states child order for objects it can place but not fully traverse.
type Containment struct {
	Order int64 `json:"order"`
	Ref   Ref   `json:"ref"`
}

// Object is one design object with everything the contract knows how to carry
// about it.
//
// Every detail member is optional, and an absent one is only meaningful
// alongside Availability: absent and undeclared means the object genuinely has
// none, absent and declared means it could not be produced.
type Object struct {
	Identity Identity `json:"identity"`
	// Owner is the object that owns this one, which both sources carry: the
	// repository as a folder or parent relation, the package as the catalog
	// row's owner.
	Owner *Ref `json:"owner,omitempty"`
	// LastEdit is the ISO 8601 timestamp of the object's last edit.
	LastEdit   string     `json:"last_edit,omitempty"`
	Properties []Property `json:"properties,omitempty"`
	// Contains is this object's ordered children by reference, for sources that
	// prove child order without placing every child in the hierarchy.
	Contains         []Containment     `json:"contains,omitempty"`
	VariableSettings *VariableSettings `json:"variable_settings,omitempty"`
	DataFile         *DataFile         `json:"data_file,omitempty"`
	Code             *Code             `json:"code,omitempty"`
	// Text is the object's text boxes in report order. Populated at detailed
	// depth only.
	Text []TextBox `json:"text,omitempty"`
	// ComposedText is the composed stream of this object, in composition
	// order. Populated at detailed depth only.
	//
	// It is a different question from Text, not a wider answer to the same one.
	// Text is the wording this object itself authored. ComposedText is the
	// wording that is drawn when this object is composed, which includes the
	// wording of every reusable component placed on it - flattened into one
	// stream, because that is the form a package stores.
	//
	// The two separate because a compiled package flattens the design: a
	// library component has no class in a package at all, so a component's
	// wording arrives inside the drawing tree of the page that places it with
	// no edge naming the component it came from. On such an owner the package
	// can state the composed stream exactly and cannot state Text at all, and
	// saying so needs two members rather than one member with a caveat.
	//
	// Only an owner whose stored form is a composition carries it. A paragraph
	// is written as one drawing object and composes as itself, so its composed
	// stream would be a second copy of Text and is left absent rather than
	// duplicated.
	ComposedText []TextBox           `json:"composed_text,omitempty"`
	Availability []FieldAvailability `json:"availability,omitempty"`
}

// DesignState is the whole document.
type DesignState struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
	ToolVersion   string `json:"tool_version"`
	Depth         Depth  `json:"depth"`
	Source        Source `json:"source"`
	// Subject is what the document describes: the application for a repository
	// document, the package's own identity for a package document.
	Subject  Identity `json:"subject"`
	Coverage Coverage `json:"coverage"`
	// Scope is absent when the document describes the subject's whole design,
	// and names the documents it was restricted to when it does not. See DocumentScope.
	Scope   *DocumentScope `json:"scope,omitempty"`
	Nodes   []Node         `json:"nodes"`
	Objects []Object       `json:"objects"`
	// Availability declares, for the whole document, the contract paths this
	// producer could not fill and why. See availability.go.
	Availability []FieldAvailability `json:"availability,omitempty"`
	// ObjectTypeAvailability declares the object classes this document's source
	// cannot carry at all, which is the population's counterpart to Availability:
	// an object of a declared class in the other document of a comparison is
	// outside this source's boundary, not an object this document holds alone. See
	// availability.go.
	ObjectTypeAvailability []ObjectTypeAvailability `json:"object_type_availability,omitempty"`
}

// New returns a document with the members every producer must set to the same
// values, so a producer cannot forget the envelope.
func New(source Source, subject Identity, depth Depth, coverage Coverage, toolVersion string) DesignState {
	return DesignState{
		SchemaVersion: SchemaVersion,
		Kind:          Kind,
		ToolVersion:   toolVersion,
		Depth:         depth,
		Source:        source,
		Subject:       subject,
		Coverage:      coverage,
		Nodes:         []Node{},
		Objects:       []Object{},
	}
}

// VersionFromHundredths is the identity conversion, named so the caller says
// which representation it is handing over.
func VersionFromHundredths(hundredths int64) int64 { return hundredths }

// VersionFromDesignVersion converts a version as an operator writes it - 1.00,
// 2.05 - to the integer hundredths the contract carries.
//
// It rounds rather than truncating: the value reaches a package as a float and
// 2.05 is not exactly representable, so truncation would report version 204.
func VersionFromDesignVersion(version float64) int64 {
	if version < 0 {
		return -int64(-version*VersionScale + 0.5)
	}
	return int64(version*VersionScale + 0.5)
}

// FormatVersion renders a contract version the way an operator writes it.
func FormatVersion(hundredths int64) string {
	whole := hundredths / VersionScale
	fraction := hundredths % VersionScale
	sign := ""
	if fraction < 0 {
		fraction = -fraction
	}
	if hundredths < 0 && whole == 0 {
		sign = "-"
	}
	return sign + itoa(whole) + "." + pad2(fraction)
}
