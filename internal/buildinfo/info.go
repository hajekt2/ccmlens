// Package buildinfo carries the release provenance the linker writes into a
// binary.
//
// Both CLIs link the same three symbols here, so a build needs one set of -X
// flags rather than one per tool. The design CLI presents them through
// internal/version, which adds the runtime and driver detail its JSON contract
// requires; the package CLI prints the one-line banner below.
package buildinfo

import "fmt"

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String renders the one-line version banner for the named tool.
func String(tool string) string {
	return fmt.Sprintf("%s %s (commit %s, built %s)", tool, Version, Commit, Date)
}
