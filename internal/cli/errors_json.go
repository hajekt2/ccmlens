package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// The error categories, one per exit code.
const (
	ErrorCategoryInternal    = "internal"
	ErrorCategoryUsage       = "usage"
	ErrorCategoryOperational = "operational"
	ErrorCategoryTimeout     = "timeout"
	ErrorCategoryNotFound    = "not_found"
	// ErrorCategoryGate reports a --fail-on verdict rather than a failure. The
	// command's payload was written to standard output and is still valid.
	ErrorCategoryGate = "gate"
)

// wantsJSONError decides the failure's shape from what the caller asked for.
//
// The flags are read from the command rather than from configuration because a
// failure can happen before configuration is loaded - an unparseable config file
// is itself one of the errors this reports. A profile that sets `output: json`
// is honoured too when the run got far enough to load it.
//
// The raw arguments are consulted as well, because flag parsing stops at the
// first bad argument: `--not-a-flag --json` never reaches the --json that
// follows it. A caller passing bad arguments is usually another program, and
// that is exactly the caller that needs a machine-readable answer, so the
// request is honoured whether or not parsing got far enough to record it.
func wantsJSONError(executed *cobra.Command, rawArgs []string) bool {
	if executed != nil {
		if executed.Annotations["json_default"] == "true" {
			return true
		}
		flags := executed.Root().PersistentFlags()
		if asJSON, err := flags.GetBool("json"); err == nil && asJSON {
			return true
		}
		if format, err := flags.GetString("output"); err == nil && strings.EqualFold(strings.TrimSpace(format), "json") {
			return true
		}
		if app, err := getApp(executed); err == nil && strings.EqualFold(app.Config.Output, "json") {
			return true
		}
	}
	return rawArgsRequestJSON(executed, rawArgs)
}

// rawArgsRequestJSON reads --json and --output out of the argument list the way
// the flag parser would: only dash-prefixed tokens are flags, "--" ends them,
// and the last --output wins. --json is a boolean shortcut, so its presence
// anywhere before the terminator selects JSON.
func rawArgsRequestJSON(executed *cobra.Command, args []string) bool {
	asJSON := false
	format := ""
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch {
		case name == "json" && !hasValue:
			asJSON = true
		case name == "json":
			asJSON = strings.EqualFold(value, "true")
		case name == "output" && hasValue:
			format = value
		case name == "output":
			if index+1 < len(args) {
				index++
				format = args[index]
			}
		case commandFlagConsumesValue(executed, name, !strings.HasPrefix(arg, "--")) && !hasValue:
			// Its value is the next token, not a flag of its own.
			index++
		}
	}
	return asJSON || strings.EqualFold(strings.TrimSpace(format), "json")
}

func commandFlagConsumesValue(executed *cobra.Command, name string, shorthand bool) bool {
	if executed == nil {
		return false
	}
	flag := executed.Flag(name)
	if flag == nil && shorthand && len(name) == 1 {
		flag = executed.Flags().ShorthandLookup(name)
	}
	return flag != nil && flag.NoOptDefVal == ""
}

// commandPath is the invoked command without the binary name, so the value is
// the same however the binary was installed or renamed.
func commandPath(executed *cobra.Command) string {
	if executed == nil {
		return ""
	}
	path := strings.Fields(executed.CommandPath())
	if len(path) <= 1 {
		return ""
	}
	return strings.Join(path[1:], " ")
}
