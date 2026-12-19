// Package capability holds the vocabulary both CLIs use to say what a build
// can do, before a caller opens a repository or a package.
//
// Both binaries publish a discovery document: which JSON contracts they write,
// which operations they implement, and what those operations do and do not
// establish. The document's envelope differs - the design CLI writes its
// payload inside the standard envelope, the package CLI writes a self-
// identifying document - but the words inside are one vocabulary, and a
// connector that reads both must read them with one set of types.
//
// The operation names here belong to this toolkit. They name what the reader
// does with Exstream design data, not what any particular consumer calls the
// step it uses the reader for.
package capability

// Supported, Experimental, and Unsupported are the words an operation's Support
// may carry. A build either implements an operation, implements it
// experimentally, or does not implement it; a partial answer belongs in
// Coverage, where it can say what is missing.
const (
	Supported    = "supported"
	Experimental = "experimental"
	Unsupported  = "unsupported"
)

// The operations both CLIs publish. A reader that implements none of them is
// not one of these tools, and a consumer matches on these strings rather than
// on the commands, which differ by binary and change between releases.
const (
	// OperationDescribe reads one named subject and reports what it is.
	OperationDescribe = "design.describe"
	// OperationSearch finds subjects by name within one source.
	OperationSearch = "design.search"
	// OperationCompare reports the differences between two design states.
	OperationCompare = "design.compare"
	// OperationRows exports stored catalog rows from a design repository only.
	OperationRows = "design.rows"
)

// Build is the released build identity a consumer needs to identify which
// build answered. The design CLI reports a superset of these fields under the
// same names, so one decoder reads the `cli` member of either document.
type Build struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"built_at"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// Contract identifies one JSON document the running binary writes. SchemaFile
// is informational; a consumer that needs the exact schema for a build asks
// that build for it with `contract show`.
type Contract struct {
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schema_version"`
	SchemaFile    string `json:"schema_file"`
}

// Operation maps one published operation name onto the commands of this build
// that implement it.
//
// Bounds and Coverage are the build's own statements about what its result
// does and does not establish, written to be repeated rather than summarized.
// Every member is always emitted, including on an unsupported operation, so a
// consumer never has to distinguish an absent member from an empty one.
type Operation struct {
	Name        string   `json:"name"`
	Support     string   `json:"support"`
	Commands    []string `json:"commands"`
	OutputKinds []string `json:"output_kinds"`
	Bounds      []string `json:"bounds"`
	Coverage    []string `json:"coverage"`
}
