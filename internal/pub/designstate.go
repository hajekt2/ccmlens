package pub

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// The package's projection onto the canonical design-state contract.
//
// It is built from PackageSnapshot rather than from the parsed model, which is
// the invariant this package already holds for the report and the diff: one
// public projection of a PackageObject, so a package and its own stored report
// can never describe different states. A stored report decoded with
// ParsePackageSnapshot yields the same design state as a fresh parse of the
// package it came from.
//
// What a package can say and what it cannot is not left to a reader to infer.
// Everything this build cannot fill is declared in the document's own
// availability list, at document scope where the limit is the reader's and at
// object scope where it varies per object - a Message's wording is projected
// from the same package where a Page's or Page Template's supported drawing
// text may be projected. See docs/design-state-contract.md
// for the three-valued absence rule those declarations implement.

// designStateObjectTypePackage is the subject type used when the container does
// not name the application it was built from, which is the case on the oldest
// generation, where the application record is not found.
const designStateObjectTypePackage = "package"

// designStateObjectTypeApplication is the subject type for a package whose
// overview names its application.
const designStateObjectTypeApplication = "application"

// The composed stream's two halves, as contract paths. The blocks half is the
// contract's own constant, because a repository declares it too; the runs half
// is spelled here because only a package can reach a composition's blocks and
// not its runs.
const (
	pathComposedTextBlocks = designstate.PathComposedTextBlocks
	pathComposedTextRuns   = designstate.PathComposedText + "[].runs"
)

// namedColorNotInPackageReason is why no package run names a colour object,
// on either the authored or the composed side.
const namedColorNotInPackageReason = "the run stores selector 50 and a one-based ordinal into the package's Named Colors record; this package's record did not hold the expected layout, or did not carry the ordinal the run names, so no entry name could be resolved"

// The two declarations a recovered logical-content wording carries once it is
// projected. The wording itself is real and complete as stored, so its path
// reads partial rather than an absence: what the record does not carry is the
// fidelity a formatted text box would state. The tree form keeps the wording
// whole but implicit about word boundaries; the composed presentation stores
// positioned glyphs that store no space characters, which is both the missing
// boundaries and the reason the characters are still exact.
const (
	logicalContentWordingPartialReason = "this object's wording is read from the composed form " +
		"the package stores, not from its text boxes; every character is reported, but word " +
		"boundaries may be missing"
	composedContentWordingPartialReason = "this object's wording is read from the composed form " +
		"the package stores, which keeps characters without the spaces between words; every " +
		"character is reported, but word boundaries are missing"
)

// logicalContentStructureUnavailableReason declares what the character-only
// recovery has not mapped. The composed-form record carries drawing lists and
// logical trees, so an unread presentation must not be described as absent from
// the source.
const logicalContentStructureUnavailableReason = "this object's wording comes from its " +
	"stored composed form, and this version does not read its text boxes, " +
	"paragraph formatting, font, or colour from that form"

const logicalContentOrderUnavailableReason = "the character-only recovery projects one " +
	"synthetic text box and no serialized edge establishes its authored box ordinal"

// pathRunColor is the contract path a run's colour sits under, covering all
// four colour leaves at once. The shared constants name the font paths and the
// named-colour leaf, but no whole-colour path, and the logical-content
// declaration has to reach all four the same way.
const pathRunColor = "text[].runs[].color"

// logicalWordingPartialReason maps one parser wording declaration onto the
// partial statement that replaces it in the shared document, reporting whether
// the entry is one of the two recovered-wording paths.
func logicalWordingPartialReason(entry PackageFieldAvailability) (string, bool) {
	switch {
	case entry.Reason == logicalContentWordingReason || entry.Reason == legacyLogicalContentWordingReason:
		return logicalContentWordingPartialReason, true
	case entry.Reason == composedPresentationWordingReason:
		return composedContentWordingPartialReason, true
	default:
		return "", false
	}
}

// carriesLogicalContentWording reports whether this object's wording comes
// from a type-71 record: TextContent populated by the recovery paths, which
// always declare the text path with one of the two wording reasons.
func carriesLogicalContentWording(object SnapshotObject) bool {
	if len(object.TextContent) == 0 {
		return false
	}
	for _, entry := range object.Availability {
		if entry.Path == designstate.PathText {
			if _, ok := logicalWordingPartialReason(entry); ok {
				return true
			}
		}
	}
	return false
}

// Object types whose wording sits behind the graphic wrapper. They are contract
// type names, so they are the normalized form of the report labels "Page" and
// "Page Template".
// NewDesignState projects a package snapshot onto the design-state contract.
//
// The depth is the snapshot's own: a standard report carries no code and no
// wording, and the envelope's depth is what says so, so those paths get no
// availability declaration at that depth.
func NewDesignState(snapshot PackageSnapshot) designstate.DesignState {
	depth := designstate.DepthStandard
	if snapshot.JSONMode.Detailed() {
		depth = designstate.DepthDetailed
	}
	subject, subjectAvailability := designStateSubject(snapshot)
	state := designstate.New(designStateSource(snapshot), subject, depth,
		designstate.CoverageInventory, snapshot.ToolVersion)
	state.Availability = append(designStateDocumentAvailability(snapshot, depth), subjectAvailability...)
	state.ObjectTypeAvailability = designStateObjectTypeAvailability()
	fontProperties := designStateFontProperties(snapshot)
	state.Objects = make([]designstate.Object, 0, len(snapshot.Objects))
	for _, object := range snapshot.Objects {
		// The contract identifies an object by its name, so a row whose name did
		// not resolve has no identity to publish. It is omitted and counted in
		// the population declaration rather than published under an empty name,
		// which a diff would read as an object called nothing.
		if object.Name == "" {
			continue
		}
		state.Objects = append(state.Objects, designStateObject(object, depth, fontProperties))
	}
	designstate.Normalize(&state)
	return state
}

// EncodeDesignState renders a package's design state. Encode normalizes and
// validates before rendering, so a document that would not survive being read
// back is never written.
func EncodeDesignState(snapshot PackageSnapshot, compact bool) (string, error) {
	state := NewDesignState(snapshot)
	encoded, err := designstate.Encode(&state, compact)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// designStateSource describes the input. A package document carries the file,
// the digest of the exact bytes parsed, and the container generation, and none
// of the repository members: the either-or is what lets a consumer decide
// whether two documents may be compared at all.
func designStateSource(snapshot PackageSnapshot) designstate.Source {
	generation := designstate.FormatGeneration{
		Label:                snapshot.Format.Label,
		DesignManagerVersion: snapshot.Format.DesignManagerVersion,
		Support:              snapshot.Format.Support,
		Note:                 snapshot.Format.Note,
	}
	source := designstate.Source{
		Type: designstate.SourcePackage, File: snapshot.File, SHA256: snapshot.SHA256,
		FormatGeneration: &generation,
	}
	build := designstate.PackageBuild{
		ObjectVersion: overviewText(snapshot.Overview, "package_object_version"),
		AsOfDate:      overviewText(snapshot.Overview, "package_as_of_date"),
		CreationDate:  overviewText(snapshot.Overview, "creation_date"),
		CreatedBy:     overviewText(snapshot.Overview, "created_by"),
	}
	if build != (designstate.PackageBuild{}) {
		source.Build = &build
	}
	return source
}

// designStateSubject names what the document describes.
//
// A package is a built artifact of one application, and its overview states
// which application and at which version - the header stores that version as
// hundredths, the same integer the contract carries. The subject is therefore
// the application, which is also what makes a package document's subject
// comparable with a repository document's.
//
// The artifact itself is not lost by that choice: source.file and source.sha256
// identify it. A generation whose application record is not found falls back to
// naming the package file and says so, because the contract requires a subject.
func designStateSubject(snapshot PackageSnapshot) (designstate.Identity, []designstate.FieldAvailability) {
	name := overviewText(snapshot.Overview, "application")
	if name == "" {
		return designstate.Identity{
				ObjectType: designStateObjectTypePackage,
				Name:       filepath.Base(snapshot.File),
			}, []designstate.FieldAvailability{{
				Path: "subject", State: designstate.NotDecoded,
				Reason: "the package overview names no application on this generation, so the subject is the package file rather than the application it was built from",
			}}
	}
	subject := designstate.Identity{ObjectType: designStateObjectTypeApplication, Name: name}
	if version, ok := parseDesignVersion(overviewText(snapshot.Overview, "application_version")); ok {
		subject.Version = version
	}
	// The application's OI is the one identity member a package was thought not
	// to carry. It does: the header stores the local id it locates the
	// application record by, and a local id is the database OI. Publishing it is
	// what lets the two documents' subjects pair on the contract's primary key
	// rather than on a name.
	oi, err := strconv.ParseInt(overviewText(snapshot.Overview, "application_oi"), 10, 64)
	if err != nil || oi <= 0 {
		return subject, []designstate.FieldAvailability{{
			Path: "subject.oi", State: designstate.NotDecoded,
			Reason: "the package header names the application without the local id that would carry its object id, so the subject is named and not numbered",
		}}
	}
	subject.OI = oi
	return subject, nil
}

// designStateObjectTypeAvailability declares the object classes a package does
// not project.
//
// It is the population's counterpart to the field declarations below, and it is
// stated here rather than left to a reader because these classes are invisible in
// packages: the container flattens what a repository keeps as separate objects.
// The container carries no catalog row of type 87 (the Components class), 107
// (Search Key) or 218 (Flow Target), and carries a single type 142 Named Colors
// record rather than the repository's one object per colour.
//
// That is stated as a property of this document rather than as a law about the
// container: nothing in the stored format establishes that a package can never
// carry one of these rows. A package that does carry a declared class contradicts
// its own declaration, and the comparison ignores the declaration there instead
// of hiding the class.
//
// Type 148, Design Layer, shows the distinction: a package can hold that class
// and it is not declared here.
func designStateObjectTypeAvailability() []designstate.ObjectTypeAvailability {
	return []designstate.ObjectTypeAvailability{
		{
			ObjectType: designstate.ObjectTypeLibraryComponent, State: designstate.NotInSource,
			Reason: "a package flattens a design: a library component's wording and drawing arrive inside the page that places it, and the container keeps no class for the component itself",
		},
		{
			ObjectType: designstate.ObjectTypeSearchKey, State: designstate.NotInSource,
			Reason: "the package format carries no Search Key row, so the search keys a design's variables use are outside the inventories these packages carry",
		},
		{
			ObjectType: designstate.ObjectTypeFlowTarget, State: designstate.NotInSource,
			Reason: "the package format carries no Flow Target row, so a named flow the design's pages, sections and components name is outside the inventories these packages carry",
		},
		{
			ObjectType: designstate.ObjectTypeNamedColor, State: designstate.NotInSource,
			Reason: "a package carries one Named Colors palette record instead of one object per colour, so the repository's individual named colours have no class in it",
		},
	}
}

// designStateDocumentAvailability declares what no object in this document can
// carry, with the reason each limit exists.
func designStateDocumentAvailability(snapshot PackageSnapshot, depth designstate.Depth) []designstate.FieldAvailability {
	entries := []designstate.FieldAvailability{
		{
			Path: "nodes", State: designstate.NotInSource,
			Reason: "a package is a flat catalog: it states no traversal, no position, and no parent edge, so there is no hierarchy to project",
		},
		// The catalog owner string names the user who owns an object, not an object
		// the catalog holds. The counted twelve-byte-per-entry list on Document,
		// Message, Page and Section rows is the package's own index-item record,
		// holding effective date, expiry date and jurisdiction OI, so it is not a
		// containment edge. Each reason states what this version reports rather
		// than an absence the format guarantees.
		{
			Path: designstate.ObjectPath(designstate.PathObjectOwner), State: designstate.NotInSource,
			Reason: "the stored owner of each object is the user who owns it, not the object it belongs to",
		},
		{
			Path: designstate.ObjectPath(designstate.PathObjectContains), State: designstate.NotInSource,
			Reason: "this version does not report which objects a document, page, section, or message contains; no carrier for that containment is identified in the container",
		},
	}
	if snapshot.Format.DesignManagerVersion != strconv.FormatUint(uint64(variableProvenFieldsVersion), 10) {
		for _, path := range provenVariableFieldPaths {
			entries = append(entries, designstate.FieldAvailability{
				Path: designstate.ObjectPath(path), State: designstate.NotDecoded,
				Reason: variableFieldGenerationUnavailableReasonForState(snapshot),
			})
		}
	}
	if reason := designStatePopulationLimit(snapshot); reason != "" {
		entries = append(entries, designstate.FieldAvailability{
			Path: "objects", State: designstate.NotDecoded, Reason: reason,
		})
	}
	if state := snapshot.Format.Decoders.VariableSettings; state != DecoderSupported {
		entries = append(entries, designstate.FieldAvailability{
			Path: "objects[].variable_settings", State: designstate.NotDecoded,
			Reason: generationReason("the variable settings decoder", state, snapshot.Format),
		})
	}
	if state := snapshot.Format.Decoders.FileInfo; state != DecoderSupported {
		entries = append(entries, designstate.FieldAvailability{
			Path: "objects[].data_file", State: designstate.NotDecoded,
			Reason: generationReason("the data file decoder", state, snapshot.Format),
		})
	}
	if !depth.Detailed() {
		return entries
	}
	entries = append(entries, designstate.FieldAvailability{
		Path: designstate.ObjectPath("text[].order"), State: designstate.NotInSource,
		Reason: "a package attaches each distinct rendering to its owner and projects one flat text box, so it does not preserve the authored text-box boundaries or their ordinals",
	})
	// A decoded palette answers every selector-50 run, so a document whose runs
	// all named their entry declares nothing. The question is asked of the runs
	// and not of the palette object, because the palette object is filterable:
	// `--type Message` drops the Named Colors row from the snapshot long after
	// every run resolved through it, and declaring the paths on the strength of
	// the missing row would tell a diff to ignore names that are right there.
	if runsHaveUnresolvedNamedColor(snapshot, false) {
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.ObjectPath(designstate.PathRunNamedColor), State: designstate.NotInSource,
			Reason: namedColorNotInPackageReason,
		})
	}
	// The composed stream reads the same record through the same selector, so
	// the limit is the same one. It is declared at its own path rather than
	// inherited, because a path a document does not name is a path it claims to
	// have filled - and a composed run that named no colour object under an
	// undeclared path would read as a design with no named colours rather than
	// as a container that cannot name them.
	if runsHaveUnresolvedNamedColor(snapshot, true) {
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.ObjectPath(designstate.PathComposedRunNamedColor), State: designstate.NotInSource,
			Reason: namedColorNotInPackageReason,
		})
	}
	if state := snapshot.Format.Decoders.Code; state != DecoderSupported {
		entries = append(entries, designstate.FieldAvailability{
			Path: "objects[].code", State: designstate.NotDecoded,
			Reason: generationReason("the code decoder", state, snapshot.Format),
		})
	}
	if state := snapshot.Format.Decoders.TextBlocks; state != DecoderSupported {
		reason := generationReason("the formatted text decoder", state, snapshot.Format)
		entries = append(entries,
			designstate.FieldAvailability{
				Path: designstate.ObjectPath(designstate.PathText), State: designstate.NotDecoded,
				Reason: reason,
			},
			designstate.FieldAvailability{
				Path: designstate.ObjectPath(designstate.PathComposedText), State: designstate.NotDecoded,
				Reason: reason,
			})
	}
	return entries
}

func variableFieldGenerationUnavailableReasonForState(snapshot PackageSnapshot) string {
	version := snapshot.Format.DesignManagerVersion
	if version == "" {
		version = "unknown"
	}
	return "this reader reads the package variable field positions only for Design Manager " +
		strconv.FormatUint(uint64(variableProvenFieldsVersion), 10) +
		"; this package is Design Manager " + version
}

// designStatePopulationLimit reports why the object list is incomplete, or
// nothing when it is complete.
//
// Three things can shorten it: a row whose name did not resolve, which has no
// identity this contract can publish; a catalog class the format's report emits
// and this parser cannot reproduce, whose rows are omitted and counted; and a
// generation whose inventory decoder does not resolve every class. Either way
// the objects a diff does not find are missing from the reader, not from the
// design.
func designStatePopulationLimit(snapshot PackageSnapshot) string {
	var reasons []string
	if unnamed := unnamedObjectCounts(snapshot.Objects); len(unnamed) > 0 {
		reasons = append(reasons, "rows whose name did not resolve are omitted, because the contract identifies an object by its name: "+
			strings.Join(unnamed, ", "))
	}
	if len(snapshot.UnsupportedTypes) > 0 {
		var omitted []string
		for _, unknown := range snapshot.UnsupportedTypes {
			label := CatalogTypeName(unknown.TypeCode)
			if label == "" {
				label = "unnamed class"
			}
			omitted = append(omitted, strconv.Itoa(unknown.Count)+" "+label+" (type code "+
				strconv.FormatUint(uint64(unknown.TypeCode), 10)+")")
		}
		reasons = append(reasons, "the catalog holds rows this build does not reproduce and omits: "+
			strings.Join(omitted, ", "))
	}
	if state := snapshot.Format.Decoders.Inventory; state != DecoderSupported {
		reasons = append(reasons, generationReason("the inventory decoder", state, snapshot.Format))
	}
	return strings.Join(reasons, "; ")
}

// unnamedObjectCounts counts the rows that resolve no name, by object type, in
// a stable order.
func unnamedObjectCounts(objects []SnapshotObject) []string {
	counts := map[string]int{}
	for _, object := range objects {
		if object.Name == "" {
			counts[object.ObjectType]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	types := make([]string, 0, len(counts))
	for objectType := range counts {
		types = append(types, objectType)
	}
	sort.Strings(types)
	described := make([]string, 0, len(types))
	for _, objectType := range types {
		described = append(described, strconv.Itoa(counts[objectType])+" "+objectType)
	}
	return described
}

// generationReason states what a generation costs one decoder, in the decoder's
// own support word. Anything short of supported is declared unavailable:
// unproven means no package of this generation has exercised the decoder, so an
// empty field there is not evidence of an empty design.
func generationReason(decoder, state string, generation FormatGeneration) string {
	version := generation.DesignManagerVersion
	if version == "" {
		version = "unknown"
	}
	return decoder + " is " + state + " on Exstream " + generation.Label +
		" (Design Manager " + version + "): " + generation.Note
}

// designStateObject projects one object, with the declarations that apply to it
// alone.
func designStateObject(object SnapshotObject, depth designstate.Depth, fonts map[uint32]*FontProperties) designstate.Object {
	objectType := contractObjectType(object.ObjectType)
	identity := designstate.Identity{ObjectType: objectType, Name: object.Name}
	if object.OI != nil {
		identity.OI = int64(*object.OI)
	}
	if object.Version != nil {
		identity.Version = designstate.VersionFromDesignVersion(*object.Version)
	}
	projected := designstate.Object{
		Identity:         identity,
		LastEdit:         object.LastEditISO,
		VariableSettings: designStateVariableSettings(object),
		DataFile:         designStateDataFile(object.FileInfo),
	}
	projected.Availability = packageFieldAvailability(object.Availability)
	if object.Owner != "" {
		// The owner is the user who holds the object, which is a
		// real catalog fact with no place among the contract's object edges. It
		// travels as a property so that naming it cannot be mistaken for a
		// parent edge.
		projected.Properties = []designstate.Property{{Name: "owner_user", Value: object.Owner}}
	}
	if depth.Detailed() {
		if object.Code != nil {
			projected.Code = &designstate.Code{
				Origin: object.CodeOrigin, Text: *object.Code, Arguments: object.Arguments,
			}
		}
		if objectType != designstate.ObjectTypePage && objectType != designstate.ObjectTypePageTemplate {
			if box, ok := designStateTextBox(object.TextBlocks, object.TextRuns, fonts); ok {
				projected.Text = []designstate.TextBox{box}
			}
		}
		// A wording a type-71 record carried projects as literal runs: the
		// recovery retains characters only. The composed-form record also carries
		// drawing lists and logical trees, but their box/style mapping is not
		// established; inventing a block or a font here would misstate the source.
		// The Pages and Page Templates these owners always are excluded from the
		// wrapper-sourced box above by a separate rule; this path is why they
		// still carry text.
		if carriesLogicalContentWording(object) {
			box := designstate.TextBox{Order: 1}
			for _, piece := range object.TextContent {
				box.Runs = append(box.Runs, designstate.TextRun{Kind: designstate.RunLiteral, Text: piece})
			}
			projected.Text = []designstate.TextBox{box}
		}
		if box, ok := designStateTextBox(object.ComposedTextBlocks, object.ComposedTextRuns, fonts); ok {
			projected.ComposedText = []designstate.TextBox{box}
		}
	}
	projected.Availability = append(projected.Availability,
		designStateObjectAvailability(object, objectType, depth, fonts)...)
	return projected
}

func packageFieldAvailability(entries []PackageFieldAvailability) []designstate.FieldAvailability {
	if len(entries) == 0 {
		return nil
	}
	projected := make([]designstate.FieldAvailability, 0, len(entries)+3)
	for _, entry := range entries {
		// A recovered logical-content wording is present in this document, so
		// the parser's blanket not-decoded statement - written for the report,
		if entry.Path == designstate.PathText && entry.State == string(designstate.NotDecoded) {
			if reason, worded := logicalWordingPartialReason(entry); worded {
				projected = append(projected,
					designstate.FieldAvailability{Path: designstate.PathText, State: designstate.Partial, Reason: reason},
					designstate.FieldAvailability{Path: designstate.PathTextOrder, State: designstate.NotInSource, Reason: logicalContentOrderUnavailableReason},
					designstate.FieldAvailability{Path: designstate.PathTextBlocks, State: designstate.NotDecoded, Reason: logicalContentStructureUnavailableReason},
					designstate.FieldAvailability{Path: designstate.PathRunFont, State: designstate.NotDecoded, Reason: logicalContentStructureUnavailableReason},
					designstate.FieldAvailability{Path: pathRunColor, State: designstate.NotDecoded, Reason: logicalContentStructureUnavailableReason},
				)
				continue
			}
		}
		projected = append(projected, designstate.FieldAvailability{
			Path: entry.Path, State: designstate.Availability(entry.State), Reason: entry.Reason,
		})
	}
	return projected
}

// designStateObjectAvailability declares the limits that vary per object.
//
// Per-object scope is what the contract's three scopes exist for: from one
// package a Message's wording is projected and a Page's or Page Template's
// supported drawing text may be projected, while a per-document statement
// would have to claim too much or too little.
func designStateObjectAvailability(object SnapshotObject, objectType string, depth designstate.Depth, fonts map[uint32]*FontProperties) []designstate.FieldAvailability {
	var entries []designstate.FieldAvailability
	if object.OI == nil {
		entries = append(entries, designstate.FieldAvailability{
			Path: "identity.oi", State: designstate.NotDecoded,
			Reason: "the catalog row carries no local id for this object",
		})
	}
	if object.Version == nil {
		entries = append(entries, designstate.FieldAvailability{
			Path: "identity.version", State: designstate.NotInSource,
			Reason: "the package report states no version for this object class, so the version the catalog row stores is not published",
		})
	}
	if !depth.Detailed() {
		return entries
	}
	if (objectType == designstate.ObjectTypePage || objectType == designstate.ObjectTypePageTemplate) &&
		!declaresPath(object.Availability, designstate.PathText) {
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathText, State: designstate.NotInSource,
			Reason: "a packaged graphic owner carries one flattened drawing stream and no author edge for each text box, so composed_text reports what is drawn while text cannot claim which wording this page authored",
		})
	}
	if len(object.Arguments) > 0 && object.Code == nil {
		entries = append(entries, designstate.FieldAvailability{
			Path: "code", State: designstate.NotDecoded,
			Reason: "the declared arguments decoded and the body did not; the contract carries arguments beside a body, so neither is reported",
		})
	}
	// A Page or Page Template owner declares nothing here. Its contents are the
	// graphic wrapper, and whether that wrapper's text boxes were reached is a
	// fact about the individual record rather than about the class: the parser
	// attaches the structure that stopped a walk to the owner it stopped on, and
	// that declaration arrives through object.Availability above.
	switch {
	case declaresPath(object.Availability, designstate.PathText):
		// The parser already declared this object's formatted text, with the
		// structure that stopped its Contents record named. That is the more
		// specific statement of the same fact, so it is not repeated here.
	case len(object.TextRuns) == 0 && len(object.TextBlocks) == 0 && len(object.TextContent) > 0:
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathText, State: designstate.NotDecoded,
			Reason: "the object stores wording whose text box did not project completely, and a partly reported box would misstate it, so the whole box is withheld",
		})
	case len(object.TextRuns) > 0 && len(object.TextBlocks) == 0:
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathTextBlocks, State: designstate.NotDecoded,
			Reason: "the object's styled runs projected and its paragraph formatting did not",
		})
	case len(object.TextBlocks) > 0 && len(object.TextRuns) == 0:
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathTextRuns, State: designstate.NotDecoded,
			Reason: "the object's paragraph formatting projected and its styled runs did not",
		})
	}
	// The composed stream is projected from the same records and can fail the
	// same halfway, so it carries the same two declarations under its own paths.
	// They are separate paths because the two questions have separate answers: a
	// page whose own text is not a fact the container carries still has a
	// composition, and a consumer must be able to tell which of the two it is
	// being told about.
	if !declaresPath(object.Availability, designstate.PathComposedText) {
		switch {
		case len(object.ComposedTextRuns) > 0 && len(object.ComposedTextBlocks) == 0:
			entries = append(entries, designstate.FieldAvailability{
				Path: pathComposedTextBlocks, State: designstate.NotDecoded,
				Reason: "the composed stream's styled runs projected and its paragraph formatting did not",
			})
		case len(object.ComposedTextBlocks) > 0 && len(object.ComposedTextRuns) == 0:
			entries = append(entries, designstate.FieldAvailability{
				Path: pathComposedTextRuns, State: designstate.NotDecoded,
				Reason: "the composed stream's paragraph formatting projected and its styled runs did not",
			})
		}
	}
	entries = appendUnresolvedFontAvailability(entries, object.TextRuns, fonts,
		designstate.PathRunFont, designstate.PathRunFontRef)
	entries = appendUnresolvedFontAvailability(entries, object.ComposedTextRuns, fonts,
		designstate.PathComposedRunFont, designstate.PathComposedRunFontRef)
	return entries
}

func appendUnresolvedFontAvailability(entries []designstate.FieldAvailability, runs []TextRun,
	fonts map[uint32]*FontProperties, fontPath, refPath string) []designstate.FieldAvailability {

	if !runsHaveUnresolvedFont(runs, fonts) {
		return entries
	}
	return append(entries,
		designstate.FieldAvailability{Path: fontPath, State: designstate.NotDecoded,
			Reason: "a run names a font whose catalog row properties were not present in this package report, so its family, size, style, and weight are unread"},
		designstate.FieldAvailability{Path: refPath, State: designstate.Available,
			Reason: "the run's style names the font object by the local id the catalog holds it under, so the reference is read even when the row properties are absent"})
}

// designStateTextBox folds one collection of blocks and runs into the contract's
// text box. The package attributes both to the owning object rather than to a
// distinguishable source box, so an owner reports one projected box at order 1;
// a repository can preserve additional authored box boundaries.
//
// It takes the two collections rather than the object because the object
// carries two of them - its own wording and the stream composed for it - and
// they project identically.
func designStateTextBox(sourceBlocks []ParagraphBlock, sourceRuns []TextRun,
	fonts map[uint32]*FontProperties) (designstate.TextBox, bool) {

	if len(sourceBlocks) == 0 && len(sourceRuns) == 0 {
		return designstate.TextBox{}, false
	}
	// The package projection collapses byte-identical records for one owner into
	// one text box. Its stable report order is therefore the first ordinal.
	box := designstate.TextBox{Order: 1}
	for _, block := range sourceBlocks {
		box.Blocks = append(box.Blocks, designstate.ParagraphBlock{
			Align: block.Align, StartIndent: block.StartIndent, EndIndent: block.EndIndent,
			TextIndent: block.TextIndent, SpaceBefore: block.SpaceBefore, SpaceAfter: block.SpaceAfter,
			SpaceBetween: block.SpaceBetween, LineHeight: block.LineHeight,
			LineSpacing: block.LineSpacing, ListType: block.ListType,
			Numbering: designStateNumbering(block.Numbering), Unit: block.Unit,
		})
	}
	for _, run := range wordingRuns(sourceRuns) {
		box.Runs = append(box.Runs, designStateRun(run, fonts))
	}
	return box, true
}

func designStateNumbering(numbering *ParagraphNumbering) *designstate.ParagraphNumbering {
	if numbering == nil {
		return nil
	}
	return &designstate.ParagraphNumbering{
		Type: numbering.Type, CountMode: numbering.CountMode, Value: numbering.Value,
		Counter: numbering.Counter, Level: numbering.Level,
	}
}

// designStateRun projects one styled run. The font travels as a reference to
// the font object the catalog names, with the four properties its catalog row
// carries. Decoration travels on the run itself, from the style entry's flags -
// the stored decoration word beside the style flags - so a run states underline
// and line-through even though the row cannot.
func designStateRun(run TextRun, fonts map[uint32]*FontProperties) designstate.TextRun {
	projected := designstate.TextRun{Kind: run.Kind, Text: run.Text, Color: designStateColor(run.Color)}
	if run.Font != "" {
		font := &designstate.Font{
			Ref: designstate.NewRef(designstate.ObjectTypeFont, run.Font, catalogOI(run.FontOI)),
		}
		if run.FontOI != nil {
			if properties, ok := fonts[*run.FontOI]; ok && properties != nil {
				font.Family = properties.Family
				font.PointSizePT = properties.PointSizePT
				font.Style = properties.Style
				font.Weight = properties.Weight
			}
		}
		font.Decoration = run.Decoration
		if font.Decoration == "" {
			font.Decoration = "none"
		}
		projected.Font = font
	}
	if run.Kind == designstate.RunVariable {
		projected.Variable = designstate.RefPointer(designstate.ObjectTypeVariable,
			run.Variable, catalogOI(run.VariableOI))
	}
	return projected
}

// runsHaveUnresolvedNamedColor reports whether any run of the requested stream
// selects a palette entry that answered nothing - the record did not decode, or
// its ordinals do not reach the one the run stores. That is the fact the
// named-colour declaration states, and it is read from the runs themselves so
// that narrowing the snapshot to a subset of object types cannot invent it.
func runsHaveUnresolvedNamedColor(snapshot PackageSnapshot, composed bool) bool {
	for _, object := range snapshot.Objects {
		runs := object.TextRuns
		if composed {
			runs = object.ComposedTextRuns
		}
		for _, run := range runs {
			if run.Color.Kind == designstate.ColorNamed && run.Color.Named == nil {
				return true
			}
		}
	}
	return false
}

func designStateFontProperties(snapshot PackageSnapshot) map[uint32]*FontProperties {
	fonts := map[uint32]*FontProperties{}
	for _, object := range snapshot.Objects {
		if object.ObjectType != "Font" || object.OI == nil || object.Font == nil {
			continue
		}
		fonts[*object.OI] = object.Font
	}
	return fonts
}

// runsHaveUnresolvedFont is scoped to one wording stream so the declaration
// lands on the same stream as the missing properties. Authored and composed
// wording can contain different runs and therefore resolve differently.
func runsHaveUnresolvedFont(runs []TextRun, fonts map[uint32]*FontProperties) bool {
	for _, run := range runs {
		if run.Font == "" {
			continue
		}
		if run.FontOI == nil {
			return true
		}
		if properties, ok := fonts[*run.FontOI]; !ok || properties == nil {
			return true
		}
	}
	return false
}

// designStateColor hands the package's flat channels to the contract's colour
// constructors, which is what makes the kind select exactly one member. A
// named colour resolves through the package's decoded Named Colors record: the
// reference carries the entry's name and no OI, because a palette ordinal is a
// position in one package's record and not a Design repository identity. A run
// whose ordinal answered nothing passes no reference, and the document declares
// why at the named-colour paths.
//
// A kind whose channels are absent produces no colour at all rather than a kind
// with nothing under it: the package reader refuses an unrepresentable colour
// upstream, and a colour that reached here without its channels is a reader
// defect rather than a fact about the package.
func designStateColor(color RunColor) *designstate.Color {
	switch color.Kind {
	case designstate.ColorRGB:
		if color.Red == nil || color.Green == nil || color.Blue == nil {
			return nil
		}
		return designstate.NewRGBColor(*color.Red, *color.Green, *color.Blue)
	case designstate.ColorCMYK:
		if color.Cyan == nil || color.Magenta == nil || color.Yellow == nil || color.Black == nil {
			return nil
		}
		return designstate.NewCMYKColor(*color.Cyan, *color.Magenta, *color.Yellow, *color.Black)
	case designstate.ColorNamed:
		if color.Named == nil {
			return designstate.NewNamedColor(nil)
		}
		return designstate.NewNamedColor(&designstate.Ref{
			ObjectType: designstate.ObjectTypeNamedColor,
			Name:       *color.Named,
		})
	default:
		return nil
	}
}

// designStateDataFile projects a File's description and its ordered mappings.
// The variable a mapping fills travels as a reference carrying both the OI the
// record declares and the name the catalog resolves it to.
func designStateDataFile(info *FileInfo) *designstate.DataFile {
	if info == nil {
		return nil
	}
	datasource := textValue(info.Datasource)
	sourcePath := textValue(info.SourcePath)
	if sourcePath == "" {
		// No local override means the datasource is the effective source path.
		// The repository projection applies the same fallback when
		// EX_DATAFILE_AUX.LOCALFILE is empty.
		sourcePath = datasource
	}
	file := &designstate.DataFile{
		FileType: textValue(info.FileType), Format: textValue(info.Format), Datasource: datasource,
		SourcePath: sourcePath, DatamapPath: textValue(info.DatamapPath),
		RootPath: textValue(info.RootPath), Encoding: textValue(info.Encoding), Delimiter: textValue(info.Delimiter),
	}
	for _, mapping := range info.Mappings {
		projected := designstate.DataFileMapping{
			Path: mapping.Path, Attribute: mapping.Attribute,
			Layout: countPtr(mapping.Layout), Begin: countPtr(mapping.Begin), Length: countPtr(mapping.Length),
		}
		if mapping.Variable != nil || mapping.VariableOI != nil {
			projected.Variable = designstate.RefPointer(designstate.ObjectTypeVariable,
				textValue(mapping.Variable), catalogOI(mapping.VariableOI))
		}
		file.Mappings = append(file.Mappings, projected)
	}
	return file
}

// designStateVariableSettings regroups the package's settings into the shared
// vocabulary. The four settings the package report keeps flat on the object -
// data type, calculation method, compute time, and post sort - move into the
// type and calculation groups, which is where both CLIs already reported
// everything else.
func designStateVariableSettings(object SnapshotObject) *designstate.VariableSettings {
	settings := &designstate.VariableSettings{}
	source := object.VariableSettings
	if source == nil {
		source = &VariableSettings{}
	}

	typeSettings := designstate.VariableTypeSettings{DataType: settingLabel(object.DataType)}
	if group := source.Type; group != nil {
		typeSettings.LanguageDependent = copyText(group.LanguageDependent)
		typeSettings.CanSetSystemVariable = copyText(group.CanSetSystemVariable)
		typeSettings.MultiValued = copyText(group.MultiValued)
		typeSettings.ArrayType = copyText(group.ArrayType)
		typeSettings.ArrayMax = countPtr(group.ArrayMax)
		typeSettings.ArrayReset = copyText(group.ArrayReset)
		typeSettings.ResetName = copyText(group.ResetName)
		typeSettings.IsCASResource = copyText(group.IsCASResource)
		typeSettings.ShowToUsers = copyText(group.ShowToUsers)
	}
	settings.Type = designstate.SettingsGroup(typeSettings)

	calculation := designstate.VariableCalculationSettings{
		Method: settingLabel(object.CalcMethod), ComputeTime: settingLabel(object.ComputeTime),
		PostSort: settingLabel(object.PostSort),
	}
	if group := source.Calculation; group != nil {
		calculation.IsFormula = copyText(group.IsFormula)
		calculation.ComputeName = copyText(group.ComputeName)
		calculation.NoBreak = copyText(group.NoBreak)
		calculation.ComposeLate = copyText(group.ComposeLate)
		calculation.TraceLevel = copyText(group.TraceLevel)
		calculation.WatchLevel = copyText(group.WatchLevel)
		calculation.UsesChecksumSystemVariables = copyText(group.UsesChecksumSystemVariables)
	}
	settings.Calculation = designstate.SettingsGroup(calculation)

	if group := source.Format; group != nil {
		settings.Format = &designstate.VariableFormatSettings{
			FormatType: copyText(group.FormatType), FormatString: copyText(group.FormatString),
			Digits: countPtr(group.Digits), LeadingZero: copyText(group.LeadingZero),
			ThousandsSymbol: copyText(group.ThousandsSymbol), DecimalSymbol: copyText(group.DecimalSymbol),
			ZeroFormat: copyText(group.ZeroFormat), ZeroString: copyText(group.ZeroString),
			NegativeFormat: copyText(group.NegativeFormat), CurrencySymbol: copyText(group.CurrencySymbol),
			UseLocaleSymbol: copyText(group.UseLocaleSymbol), CurrencyAfterNumber: copyText(group.CurrencyAfterNumber),
			CurrencyAfterNegative: copyText(group.CurrencyAfterNegative),
			CurrencyInParentheses: copyText(group.CurrencyInParentheses),
			UseLegacyBehavior:     copyText(group.UseLegacyBehavior), ConvertYen: copyText(group.ConvertYen),
		}
	}
	if group := source.Validation; group != nil {
		settings.Validation = &designstate.VariableValidationSettings{
			Type: copyText(group.Type), Action: copyText(group.Action),
			Validate1: copyText(group.Validate1), Validate2: copyText(group.Validate2),
		}
		if group.Function != nil {
			reference := designstate.Ref{ObjectType: designstate.ObjectTypeFunction, Name: textValue(group.Function.Name)}
			if group.Function.OI != nil {
				reference.OI = int64(*group.Function.OI)
			}
			settings.Validation.Function = &reference
		}
	}
	if group := source.Lookup; group != nil {
		settings.Lookup = &designstate.VariableLookupSettings{
			AutoLookup: copyText(group.AutoLookup), Type: copyText(group.Type),
			Action: copyText(group.Action), Sorted: copyText(group.Sorted),
		}
	}
	if group := source.Placeholder; group != nil {
		settings.Placeholder = &designstate.VariablePlaceholderSettings{
			ImportType: copyText(group.ImportType), ImportUnique: copyText(group.ImportUnique),
			ImportHasVars: copyText(group.ImportHasVars), ImportKeep: countPtr(group.ImportKeep),
			DontConvertHTML: copyText(group.DontConvertHTML),
		}
	}
	if group := source.Interactive; group != nil {
		settings.Interactive = &designstate.VariableInteractiveSettings{
			Interview: copyText(group.Interview), LiveSelection: copyText(group.LiveSelection),
			MinSelectionsAllowed: countPtr(group.MinSelectionsAllowed),
			MaxSelectionsAllowed: countPtr(group.MaxSelectionsAllowed),
			LiveCaption:          copyText(group.LiveCaption), DefaultEntryMask: copyText(group.DefaultEntryMask),
			ExcludeDataSheet: copyText(group.ExcludeDataSheet), CustomOptions: countPtr(group.CustomOptions),
		}
	}
	if group := source.Privacy; group != nil {
		settings.Privacy = &designstate.VariablePrivacySettings{
			MaskChar: copyText(group.MaskChar), MaskAll: copyText(group.MaskAll),
		}
	}
	// A default entry is the one settings member both sources store as an
	// ordered collection rather than as a scalar, so it is carried verbatim and
	// in stored order: the sequence and language are the entry's identity, and
	// a reordering is a difference a consumer has to be able to see. An entry
	// the reader could not decode leaves the collection short, and the object
	// declares the path, so a partial collection never compares as a whole one.
	for _, entry := range source.Defaults {
		settings.Defaults = append(settings.Defaults, designstate.VariableDefaultValue{
			Sequence: int64(entry.Sequence), LanguageOI: int64(entry.LanguageOI), Value: entry.Value,
		})
	}
	return designstate.SettingsGroup(*settings)
}

// contractObjectType normalizes a package object type into the contract's
// vocabulary through the one conversion both producers share, so the types both
// sources carry - variable, rule, function, document, page, section, font,
// language, barcode, search_key - land on the same word from either side.
//
// # The one class the shared conversion cannot settle
//
// A Design repository keeps pages, paragraphs and the message class in
// one table and tells them apart by MSGPAGETYPE. A package keeps the same rows
// as catalog objects under two type codes, 24 for a page and 21 for everything
// else, and the package report labels those "Page" and "Message".
//
// The finer class distinguishes MSGPAGETYPE 8 as a paragraph and 0 as a message,
// with the rest pages. So the contract's word for a type 21 row is paragraph, and
// a repository document naming the same OI paragraph pairs with it. Left as
// "message" the class pairs with nothing, so objects that hold this design's
// wording were invisible to a comparison.
//
// This is a mapping, not an alias in designstate: ObjectTypeFromLabel must stay
// a no-op on the contract's own words, and message is one of them, because a
// repository does emit it for the message class.
//
// # What it cannot separate, and what that costs
//
// Catalog type 21 covers MSGPAGETYPE 0 as well as 8, and nothing in a package
// distinguishes them. Such an object is named paragraph here and message by a
// repository, so it does not pair. That is the stated cost of following the
// finer class, and it is deliberately an unpaired object rather than a silent
// merge.
func contractObjectType(name string) string {
	normalized := designstate.ObjectTypeFromLabel(name)
	if normalized == designstate.ObjectTypeMessage {
		return designstate.ObjectTypeParagraph
	}
	return normalized
}

// parseDesignVersion reads a version as the overview renders it - "5", "1.25" -
// back into the integer hundredths the contract carries. The overview renders it
// from a stored hundredths value, so this is exact rather than a float
// conversion.
func parseDesignVersion(value string) (int64, bool) {
	if value == "" {
		return 0, false
	}
	whole, fraction, hasFraction := strings.Cut(value, ".")
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	if !hasFraction {
		return units * designstate.VersionScale, true
	}
	if len(fraction) != 2 {
		return 0, false
	}
	hundredths, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, false
	}
	return units*designstate.VersionScale + hundredths, true
}

func overviewText(overview map[string]any, key string) string {
	value, ok := overview[key].(string)
	if !ok {
		return ""
	}
	return value
}

// label reports an enumerated setting the package resolved, and nothing for one
// it did not. An unresolved code is absent rather than zero, which is what keeps
// "the code is outside the format's table" from reading as a value.
func settingLabel(value string) *string {
	if value == "" {
		return nil
	}
	copied := value
	return &copied
}

// copyText carries a free-text setting into the design state, and reports an
// empty one as absent rather than as an empty string.
//
// The package parser holds a pointer to "" for a field region that stated
// nothing, which is faithful to the record and is what the package report
// publishes. The contract says the same thing differently: an absent value that
// carries no availability declaration is a value the source read and found
// empty. So "" and absent are one fact here, and a repository states it by
// omission.
//
// Emitting both spellings would make the two sources disagree about nothing: a
// diff of a package against the repository it was built from would report a
// variable as changed on every free-text member, none of which is a difference
// in the design.
func copyText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	copied := *value
	return &copied
}

func textValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func countPtr(value *uint32) *int64 {
	if value == nil {
		return nil
	}
	widened := int64(*value)
	return &widened
}

// catalogOI widens a catalog identifier for a contract reference. An absent one
// becomes zero, which is what the contract means by "the source stated no
// identifier": no design object is numbered zero, so the two readings cannot be
// confused.
func catalogOI(value *uint32) int64 {
	if value == nil {
		return 0
	}
	return int64(*value)
}

// declaresPath reports whether the parser already attached a declaration for
// this path, so a projection-level rule does not restate it less precisely.
func declaresPath(entries []PackageFieldAvailability, path string) bool {
	for _, entry := range entries {
		if entry.Path == path {
			return true
		}
	}
	return false
}
