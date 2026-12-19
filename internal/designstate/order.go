package designstate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/jsonstream"
)

// Ordering.
//
// A design state rendered twice from the same state must be byte-identical, or
// a diff between two renderings reports the encoder rather than the design.
// That is not automatic: the two producers build their collections by walking
// different structures - a SQL result set on one side, a catalog on the other -
// and neither walk order is a fact about the design.
//
// So every collection has one order imposed here, and every order is total.
// Nothing in the document is a Go map, which is the other way a JSON encoder
// becomes nondeterministic.
//
//	nodes         by order, which is the source's own traversal ordinal and is
//	              unique within a document
//	objects       by object type, then name, then OI
//	scope         documents by object type, then name, then OI
//	properties    by name, then value
//	contains      by order, then the reference's OI and name
//	availability  by path
//	object_type_availability  by object type
//	text boxes    by order, in text and in composed_text alike; blocks and runs
//	              keep body order and are not sorted, because their order is the
//	              content
//	mappings      keep stored order, which both sources preserve
//
// Objects sort by name before OI so that a document from a source that cannot
// yet produce OIs still has a stable, readable order rather than collapsing
// onto a single zero key.
//
// Normalize is idempotent: applying it to an already-normalized document
// changes nothing, which is what makes a round trip through Encode and Decode
// return the same bytes.

// Normalize imposes the contract's ordering on a document, in place.
func Normalize(state *DesignState) {
	if state == nil {
		return
	}
	sortAvailability(state.Availability)
	sort.SliceStable(state.ObjectTypeAvailability, func(i, j int) bool {
		return state.ObjectTypeAvailability[i].ObjectType < state.ObjectTypeAvailability[j].ObjectType
	})

	if state.Scope != nil {
		sort.SliceStable(state.Scope.Documents, func(i, j int) bool {
			return lessRef(state.Scope.Documents[i], state.Scope.Documents[j])
		})
	}

	sort.SliceStable(state.Nodes, func(i, j int) bool {
		return state.Nodes[i].Order < state.Nodes[j].Order
	})
	for index := range state.Nodes {
		node := &state.Nodes[index]
		sortProperties(node.Properties)
		sortAvailability(node.Availability)
	}

	sort.SliceStable(state.Objects, func(i, j int) bool {
		return lessIdentity(state.Objects[i].Identity, state.Objects[j].Identity)
	})
	for index := range state.Objects {
		object := &state.Objects[index]
		sortProperties(object.Properties)
		sortAvailability(object.Availability)
		sort.SliceStable(object.Contains, func(i, j int) bool {
			left, right := object.Contains[i], object.Contains[j]
			if left.Order != right.Order {
				return left.Order < right.Order
			}
			if left.Ref.OI != right.Ref.OI {
				return left.Ref.OI < right.Ref.OI
			}
			return left.Ref.Name < right.Ref.Name
		})
		sort.SliceStable(object.Text, func(i, j int) bool {
			return object.Text[i].Order < object.Text[j].Order
		})
		sort.SliceStable(object.ComposedText, func(i, j int) bool {
			return object.ComposedText[i].Order < object.ComposedText[j].Order
		})
	}
}

func lessIdentity(left, right Identity) bool {
	if left.ObjectType != right.ObjectType {
		return left.ObjectType < right.ObjectType
	}
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.OI < right.OI
}

func lessRef(left, right Ref) bool {
	if left.ObjectType != right.ObjectType {
		return left.ObjectType < right.ObjectType
	}
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.OI < right.OI
}

func sortProperties(properties []Property) {
	sort.SliceStable(properties, func(i, j int) bool {
		if properties[i].Name != properties[j].Name {
			return properties[i].Name < properties[j].Name
		}
		return properties[i].Value < properties[j].Value
	})
}

func sortAvailability(entries []FieldAvailability) {
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
}

// Validate checks everything a consumer is entitled to assume.
//
// A design state outlives the run that produced it and is read back by a diff
// that has no other way to tell a well-formed document from a plausible one, so
// this refuses rather than repairs.
func Validate(state DesignState) error {
	if state.Kind != Kind {
		kind := state.Kind
		if kind == "" {
			kind = "none"
		}
		return fmt.Errorf("document kind is %s, want %s", kind, Kind)
	}
	if state.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schema_version %d, want %d; regenerate the document with this build",
			state.SchemaVersion, SchemaVersion)
	}
	if state.Depth != DepthStandard && state.Depth != DepthDetailed {
		return fmt.Errorf("depth %q, want %s or %s", state.Depth, DepthStandard, DepthDetailed)
	}
	if err := validateSource(state.Source); err != nil {
		return err
	}
	if state.Subject.ObjectType == "" || state.Subject.Name == "" {
		return fmt.Errorf("subject must carry an object_type and a name")
	}
	if err := validateCoverage(state); err != nil {
		return err
	}
	if err := validateScope(state); err != nil {
		return err
	}
	if err := validateAvailability(state.Availability, ScopeDocument, "document"); err != nil {
		return err
	}
	if err := validateObjectTypeAvailability(state.ObjectTypeAvailability); err != nil {
		return err
	}

	orders := make(map[int64]struct{}, len(state.Nodes))
	for _, node := range state.Nodes {
		if _, taken := orders[node.Order]; taken {
			return fmt.Errorf("node order %d is used twice; order is the document's traversal position", node.Order)
		}
		orders[node.Order] = struct{}{}
		if node.Identity.ObjectType == "" {
			return fmt.Errorf("node at order %d has no object_type", node.Order)
		}
		where := "node at order " + strconv.FormatInt(node.Order, 10)
		if err := validateAvailability(node.Availability, ScopeNode, where); err != nil {
			return err
		}
	}

	for _, object := range state.Objects {
		if object.Identity.ObjectType == "" {
			return fmt.Errorf("every object must carry an object_type")
		}
		// A name may be absent only where the object is identifiable without one
		// and says why it has none. The requirement exists so that an object can
		// still be paired across two unrelated repository lineages, where the OI
		// spaces collide and the name is all a consumer has; an object with an OI
		// that declares the path is not that case, and refusing it would mean a
		// class the source genuinely leaves unnamed could never be published at
		// all. Exstream's inline rules are that class: a class the source can leave
		// unnamed.
		if object.Identity.Name == "" {
			if object.Identity.OI == 0 {
				return fmt.Errorf("every object must carry a name or an oi")
			}
			if resolve(object.Availability, "identity.name").State.Comparable() {
				return fmt.Errorf("object %s oi %d has no name and does not declare identity.name",
					object.Identity.ObjectType, object.Identity.OI)
			}
		}
		where := "object " + object.Identity.ObjectType + " " + object.Identity.Name
		if err := validateAvailability(object.Availability, ScopeObject, where); err != nil {
			return err
		}
		if object.Code != nil && object.Code.Origin != CodeStoredSource && object.Code.Origin != CodeReconstructed {
			return fmt.Errorf("%s: code origin %q, want %s or %s",
				where, object.Code.Origin, CodeStoredSource, CodeReconstructed)
		}
	}
	return nil
}

// validateSource enforces the either-or. A document that carried both a profile
// and a package digest would be describing two things, and nothing downstream
// could decide which identity applied.
func validateSource(source Source) error {
	repositoryOnly := source.Profile != "" || source.Mode != "" || source.Dialect != ""
	packageOnly := source.File != "" || source.SHA256 != "" || source.FormatGeneration != nil || source.Build != nil
	switch source.Type {
	case SourceRepository:
		if packageOnly {
			return fmt.Errorf("source type %s carries package members (file, sha256, format_generation, or build)", source.Type)
		}
		if source.Profile == "" || source.Mode == "" {
			return fmt.Errorf("source type %s must carry a profile and a mode", source.Type)
		}
	case SourcePackage:
		if repositoryOnly {
			return fmt.Errorf("source type %s carries repository members (profile, mode, or dialect)", source.Type)
		}
		if source.File == "" || source.SHA256 == "" {
			return fmt.Errorf("source type %s must carry a file and a sha256", source.Type)
		}
	default:
		return fmt.Errorf("source type %q, want %s or %s", source.Type, SourceRepository, SourcePackage)
	}
	return nil
}

// validateCoverage keeps the header honest: a populated collection the coverage
// does not claim would be read by a consumer that was told not to look.
func validateCoverage(state DesignState) error {
	switch state.Coverage {
	case CoverageHierarchy, CoverageInventory, CoverageBoth:
	default:
		return fmt.Errorf("coverage %q, want %s, %s, or %s",
			state.Coverage, CoverageHierarchy, CoverageInventory, CoverageBoth)
	}
	if !state.Coverage.Hierarchy() && len(state.Nodes) > 0 {
		return fmt.Errorf("coverage %s carries %d nodes", state.Coverage, len(state.Nodes))
	}
	if !state.Coverage.Inventory() && len(state.Objects) > 0 {
		return fmt.Errorf("coverage %s carries %d objects", state.Coverage, len(state.Objects))
	}
	return nil
}

// validateScope keeps a scoped document honest about what it is.
//
// The member exists because an absent object has two readings and only the
// producer knows which applies, so the enforcement is about the declaration
// matching the bytes: a scoped document names at least one document, it says
// nothing outside the hierarchy-and-inventory projection, a package document
// never carries one (a compiled package is one whole subject), and every node it
// publishes sits under a document it named. That last check is what makes the
// node list a subtree rather than a filter - a node from another document would
// be a leak a consumer could not see, because the scope would still read as
// valid.
func validateScope(state DesignState) error {
	if state.Scope == nil {
		return nil
	}
	if state.Source.Type == SourcePackage {
		return fmt.Errorf("scope: source type %s describes one compiled container as one whole subject and is never scoped",
			state.Source.Type)
	}
	if len(state.Scope.Documents) == 0 {
		return fmt.Errorf("scope: a scoped document must name at least one document")
	}
	seen := make(map[Ref]struct{}, len(state.Scope.Documents))
	for _, document := range state.Scope.Documents {
		if document.ObjectType != ObjectTypeDocument {
			return fmt.Errorf("scope: %q is not a document; a scope names documents", document.ObjectType)
		}
		if document.Name == "" && document.OI == 0 {
			return fmt.Errorf("scope: a scoped document must carry a name or an oi")
		}
		if _, taken := seen[document]; taken {
			return fmt.Errorf("scope: document %s oi %d is named twice", document.Name, document.OI)
		}
		seen[document] = struct{}{}
	}
	for _, node := range state.Nodes {
		if !underScope(node, state.Scope.Documents) {
			return fmt.Errorf("scope: node at order %d (%s %s) is not under any scoped document, so it is outside what this document declares",
				node.Order, node.Identity.ObjectType, node.Identity.Name)
		}
	}
	return nil
}

// underScope reports whether a node's own path reaches one of the scoped
// documents. The path includes the node itself, so a document node is under its
// own scope.
func underScope(node Node, documents []Ref) bool {
	for _, element := range node.Path {
		for _, document := range documents {
			if element.ObjectType != ObjectTypeDocument {
				continue
			}
			if document.OI != 0 && element.OI == document.OI {
				return true
			}
			if document.OI == 0 && document.Name != "" && element.Name == document.Name {
				return true
			}
		}
	}
	return false
}

// Encode normalizes a document and renders it.
//
// It takes a pointer because normalizing is the point: a caller that encoded a
// document and then read its own copy would otherwise see a different order
// from the one it just wrote.
//
// The bytes are whatever EncodeTo writes. Encode is the form for a caller that
// has somewhere to keep the whole document; EncodeTo is the form for one that
// has a stream to put it on, which is the difference between reading the
// largest application's state and running out of memory on the way.
func Encode(state *DesignState, compact bool) ([]byte, error) {
	var out bytes.Buffer
	if err := EncodeTo(&out, state, compact); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// EncodeTo normalizes a document and writes its bytes to w.
//
// It exists because a whole-document render needs memory beyond the heap that
// already holds the design it describes. encoding/json marshals a value into its
// own buffer before it writes a byte and, with SetIndent, then builds an indented
// copy of that buffer, so a large application state would need two further
// copies of the document to print it.
//
// The document's bulk is its two collections, and every entry in one of them is
// a complete value: one node, one object. So the header is written member by
// member and those collections one value at a time, through internal/jsonstream,
// which hands each entry to encoding/json with the prefix and indent that
// position in the document gives it. The bytes are the bytes the whole-document
// render writes, because encoding/json lays out a value from that value alone.
//
// This document is published with HTML escaping off, so that the format's stored
// wording reaches a consumer as it was stored and a repository document and a
// compiled-package document that describe the same wording state it in the same
// bytes. That is internal/jsonstream's KeepHTML, and it is a different setting
// from the one a command's envelope is written with.
//
// Members go out in the order the struct declares them, with the names and the
// omitempty behaviour its tags carry. A field added to DesignState has to be
// added here as well, because the encoder would otherwise render a member the
// JSON writer never wrote.
func EncodeTo(w io.Writer, state *DesignState, compact bool) error {
	if state == nil {
		return fmt.Errorf("encode design state: no document")
	}
	Normalize(state)
	if err := Validate(*state); err != nil {
		return fmt.Errorf("encode design state: %w", err)
	}
	prefix, indent := "", ""
	if !compact {
		prefix, indent = "", "  "
	}
	stream := jsonstream.NewWriter(w, prefix, indent, jsonstream.KeepHTML)
	if err := stream.Member("schema_version", state.SchemaVersion); err != nil {
		return err
	}
	if err := stream.Member("kind", state.Kind); err != nil {
		return err
	}
	if err := stream.Member("tool_version", state.ToolVersion); err != nil {
		return err
	}
	if err := stream.Member("depth", state.Depth); err != nil {
		return err
	}
	if err := stream.Member("source", state.Source); err != nil {
		return err
	}
	if err := stream.Member("subject", state.Subject); err != nil {
		return err
	}
	if err := stream.Member("coverage", state.Coverage); err != nil {
		return err
	}
	// scope carries omitempty and is a pointer, so the member exists exactly when the
	// document was restricted to named documents - which is when an object absent from
	// it means "outside the scope" rather than "not in the design". Its own documents
	// list is not optional inside the member, so it goes through Member, which renders
	// the value as the encoder would, rather than through the list helpers that decide
	// absence from length.
	if state.Scope != nil {
		if err := stream.Member("scope", state.Scope); err != nil {
			return err
		}
	}
	if err := jsonstream.WriteList(stream, "nodes", state.Nodes); err != nil {
		return err
	}
	if err := jsonstream.WriteList(stream, "objects", state.Objects); err != nil {
		return err
	}
	// availability carries omitempty, so a producer with nothing to declare
	// writes no member at all rather than an empty list.
	if err := jsonstream.WriteListIfAny(stream, "availability", state.Availability); err != nil {
		return err
	}
	// object_type_availability carries omitempty for the same reason, and is the
	// population's counterpart to it: the classes this source cannot carry.
	if err := jsonstream.WriteListIfAny(stream, "object_type_availability", state.ObjectTypeAvailability); err != nil {
		return err
	}
	if err := stream.End(); err != nil {
		return err
	}
	// The published document ends with a line break after its closing brace, and
	// the JSON writer, not internal/jsonstream, owns that break: a stored file that
	// loses it is a different file to diff and to a text editor.
	_, err := io.WriteString(w, "\n")
	return err
}

func Decode(data []byte, path string) (DesignState, error) {
	var state DesignState
	if err := json.Unmarshal(data, &state); err != nil {
		return DesignState{}, fmt.Errorf("read %s: not a design state: %w", path, err)
	}
	if err := Validate(state); err != nil {
		return DesignState{}, fmt.Errorf("read %s: %w", path, err)
	}
	if state.Nodes == nil {
		state.Nodes = []Node{}
	}
	if state.Objects == nil {
		state.Objects = []Object{}
	}
	Normalize(&state)
	return state, nil
}

func itoa(value int64) string { return strconv.FormatInt(value, 10) }

func pad2(value int64) string {
	if value < 10 {
		return "0" + strconv.FormatInt(value, 10)
	}
	return strconv.FormatInt(value, 10)
}
