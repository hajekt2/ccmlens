package packagecli

import (
	"io"
)

func Run(args []string, stdout, stderr io.Writer) int {
	errorReport := newReporter(stderr, args)
	flagArgs, positional, err := splitArgs(args)
	if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if len(positional) > 0 && positional[0] == diffCommandName {
		return runDiff(flagArgs, positional[1:], stdout, stderr, errorReport)
	}
	if len(positional) > 0 && positional[0] == contractCommandName {
		return runContract(flagArgs, positional[1:], stdout, stderr, errorReport)
	}
	if len(positional) > 0 && positional[0] == capabilitiesCommandName {
		return runCapabilities(flagArgs, positional[1:], stdout, stderr, errorReport)
	}
	if len(positional) > 0 && positional[0] == inspectCommandName {
		return runInspect(flagArgs, positional[1:], stdout, stderr, errorReport)
	}
	if len(positional) > 0 && positional[0] == searchCommandName {
		return runSearch(flagArgs, positional[1:], stdout, stderr, errorReport)
	}
	if len(positional) > 0 && positional[0] == stateCommandName {
		// A design state is a JSON document and has no text shape to fall back
		// to, so its failures are the JSON error document whatever the arguments
		// said.
		return runState(flagArgs, positional[1:], stdout, stderr, newJSONReporter(stderr))
	}
	return runReport(flagArgs, positional, stdout, stderr, errorReport)
}
