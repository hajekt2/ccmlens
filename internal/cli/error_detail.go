package cli

// ErrorDetail is what a failed command reports to a caller that asked for JSON.
//
// The exit code is repeated inside the document on purpose. A caller reading a
// recorded stream, a log, or a queued message has the document and not the
// process, and the code is the part it branches on.
type ErrorDetail struct {
	// Category is the stable machine-readable classification. It is derived
	// from the exit code, so the two can never disagree.
	Category string `json:"category"`
	ExitCode int    `json:"exit_code"`
	// Command is the command path that failed, absent when the failure happened
	// before one was resolved.
	Command string `json:"command,omitempty"`
	Message string `json:"message"`
	// Detail is the original cause when message is a neutral sentence, absent
	// when message already states it.
	Detail string `json:"detail,omitempty"`
}
