package designmodel

// VersionMode is the command-facing latest/approved choice. Callers resolve it
// to a named ReadSelectionPolicy before selecting rows.
type VersionMode string

const (
	ModeLatest   VersionMode = "latest"
	ModeApproved VersionMode = "approved"
)
