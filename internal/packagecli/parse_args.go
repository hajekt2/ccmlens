package packagecli

import (
	"fmt"
	"io"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
)

func parseArgs(flagArgs, positional []string, stderr io.Writer) (options, error) {
	var opts options
	flags := newFlagSet(&opts, stderr)
	flags.StringVar(&opts.jsonMode, "json-mode", "standard", "JSON output mode: standard or detailed")
	flags.BoolVar(&opts.version, "version", false, "show version and build information")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: "+buildinfo.PackageTool+" [options] <package.pub>")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" diff [options] <left> <right>")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" inspect [options] <package.pub>")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" search [options] <term> <package.pub>")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" state [options] <package.pub>")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" capabilities [options]")
		fmt.Fprintln(stderr, "       "+buildinfo.PackageTool+" contract list|show <kind>")
		fmt.Fprintln(stderr, "\n"+buildinfo.PackageTool+" reads compiled OpenText Exstream .pub packages")
		fmt.Fprintln(stderr, "without a database connection or an Exstream installation. It reports the")
		fmt.Fprintln(stderr, "package overview and object inventory, variable settings, code and rule")
		fmt.Fprintln(stderr, "source, paragraph wording, search matches, and the package as a shared")
		fmt.Fprintln(stderr, "design state, and compares two packages or states.")
		fmt.Fprintln(stderr, "\nOptions:")
		flags.PrintDefaults()
		fmt.Fprintln(stderr, "\nRun '"+buildinfo.PackageTool+" diff --help' for the comparison options,")
		fmt.Fprintln(stderr, "'"+buildinfo.PackageTool+" inspect --help' to report on an unreadable package,")
		fmt.Fprintln(stderr, "or '"+buildinfo.PackageTool+" state --help' for the design-state document.")
	}
	if err := flags.Parse(flagArgs); err != nil {
		return opts, err
	}
	if opts.version {
		if len(positional) != 0 {
			return opts, fmt.Errorf("--version does not accept a package path")
		}
		return opts, nil
	}
	if len(positional) != 1 {
		flags.Usage()
		return opts, fmt.Errorf("expected exactly one .pub file, got %d", len(positional))
	}
	if opts.format != "text" && opts.format != "json" {
		return opts, fmt.Errorf("invalid --format %q (want text or json)", opts.format)
	}
	if opts.jsonMode != "standard" && opts.jsonMode != "detailed" {
		return opts, fmt.Errorf("invalid --json-mode %q (want standard or detailed)", opts.jsonMode)
	}
	opts.pubFile = positional[0]
	return opts, nil
}
