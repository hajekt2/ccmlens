package pub

// ErrorCategory names an exit code.
//
// Only failing codes reach it. Exit 0 writes a report rather than an error
// document, and the diff's exit 3 is a gate verdict on a report that was
// written successfully, so neither is a failure to classify.
func ErrorCategory(exitCode int) string {
	if exitCode == 2 {
		return ErrorCategoryUsage
	}
	return ErrorCategoryOperational
}
