package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/statediff"
	"github.com/spf13/cobra"
)

// app diff --right-state: a repository application against a stored design
// state, whichever source wrote it.
//
// # Why there is no --right-package
//
// Parsing a .pub needs internal/pub, which internal/architecture declares as
// the package CLI's and forbids this binary from reaching: a design CLI that
// linked the package parser
// would be the end of the reason the two tools share a repository, and neither
// could be released alone. The shared vocabulary is the answer to that, not a
// casualty of it - a package reaches this command as the design_state document
// ccmlens-package state writes, which is the same document this command's
// --right-state already takes:
//
//	ccmlens-package state ExampleApp.pub --depth detailed --out pkg.json
//	ccmlens-design app diff ExampleApp --left-mode latest --right-state pkg.json \
//	    --lineage same-lineage --population intersecting-populations
//
// The same comparison also runs in one command on the other CLI, which can parse
// the package in place: ccmlens-package diff repo-state.json package.pub.
//
// # Why the JSON carries no command envelope
//
// For the reason app state carries none, and it is the same reason: the diff
// document declares its own schema_version and kind, and ccmlens-package
// emits the identical shape. Wrapping this side would mean a stored diff could
// only be read back by the CLI that produced it, which is the coupling the
// shared contract exists to remove.

// runStateDiff compares the repository application with a stored state.
func runStateDiff(cmd *cobra.Command, application string, opts stateDiffOptions) error {
	rightData, err := os.ReadFile(opts.rightState)
	if err != nil {
		return fmt.Errorf("read --right-state %s: %w", opts.rightState, err)
	}
	right, err := designstate.Decode(rightData, opts.rightState)
	if err != nil {
		return err
	}

	// The right document is read first because it fixes the ceiling: projecting
	// this repository at detailed depth to compare against a standard-depth
	// document would decode every payload row for a comparison that cannot use
	// one of them.
	depth := opts.depth.Weaker(right.Depth)

	// The two judgements are the last usage checks this command has to make,
	// and they need nothing the command line and the stored document do not
	// already say, so they are settled here rather than after the repository
	// answer is built: projecting this application costs tens of CPU seconds
	// and over a gigabyte on the largest designs, and none of that work can
	// change what a misspelled or unstated judgement reads. The left source
	// block is what the suggestion cites, and it comes from the loaded
	// configuration.
	configured, err := getApp(cmd)
	if err != nil {
		return err
	}
	options, err := stateDiffJudgements(opts, designStateSource(configured.Config), right.Source)
	if err != nil {
		return err
	}
	options.Depth = depth

	app, client, err := openConfiguredDatabase(cmd)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := commandContext(cmd, app)
	defer cancel()

	store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
	if err != nil {
		return err
	}
	snapshot, err := stateDiffSnapshot(ctx, store, application, opts)
	if err != nil {
		return err
	}
	left, err := repositoryDesignState(ctx, store, snapshot, designStateSource(app.Config),
		depth, app.Version.Complete().Version)
	if err != nil {
		return err
	}

	result, err := statediff.Compare(left, right, options)
	if err != nil {
		// Which documents to compare is the caller's choice, so a scoped
		// document against a different scope is a usage error rather than a
		// failed read: the stored file is well-formed, it describes another part
		// of the design.
		var mismatch statediff.ScopeMismatchError
		if errors.As(err, &mismatch) {
			return usageError(err)
		}
		return err
	}

	if err := writeStateDiff(cmd, app.Config.Output, result); err != nil {
		return err
	}
	// The gate is a verdict on a payload this command produced successfully, so
	// it is ExitGate rather than an error code.
	// What gates is the shared rule on the summary, so this CLI and the package
	// CLI answer the same question.
	if opts.failOnChange && result.Gates() {
		return gateErrorf("app diff: --fail-on-change matched: verdict %s", result.Summary.Verdict)
	}
	return nil
}

// repositoryDesignState builds one snapshot's design state and refuses to
// return one that would not survive being read back.
//
// The reads and the projection are both internal/exstream's - the same two
// calls the state command makes - so a comparison and a stored document
// describe the same repository. Validating here rather than when the document
// is written is what keeps a diff from comparing a document nobody could have
// stored.
func repositoryDesignState(ctx context.Context, store exstream.Store, snapshot exstream.ApplicationSnapshot,
	source designstate.Source, depth designstate.Depth, toolVersion string) (designstate.DesignState, error) {
	reads, err := exstream.ReadDesignState(ctx, store, snapshot, depth)
	if err != nil {
		return designstate.DesignState{}, err
	}
	state := exstream.NewDesignState(snapshot, reads, source, depth, toolVersion)
	if err := designstate.Validate(state); err != nil {
		return designstate.DesignState{}, err
	}
	return state, nil
}

func stateDiffSnapshot(ctx context.Context, store exstream.Store, application string,
	opts stateDiffOptions) (exstream.ApplicationSnapshot, error) {

	if opts.leftVersion > 0 {
		return store.ApplicationSnapshotVersion(ctx, application, opts.leftVersion)
	}
	return store.ApplicationSnapshot(ctx, application, opts.leftMode)
}

// stateDiffOptions are the flags this comparison reads. They are a separate type
// so that the repository-to-repository diff's own options stay untouched.
type stateDiffOptions struct {
	rightState             string
	leftMode               string
	leftVersion            int64
	depth                  designstate.Depth
	lineage                string
	population             string
	includeUnchanged       bool
	includeNotComparable   bool
	includeOutOfPopulation bool
	includeFullValues      bool
	failOnChange           bool
}

// stateDiffJudgements reads the two judgements the engine will not assume, and
// when one is missing says what the two documents look like without acting on
// it. A suggestion the tool applied would be a default wearing another name.
//
// It takes the two source blocks because that is all either judgement and all
// its suggestion reads, which is what lets the caller settle a missing flag
// before it reads the repository.
func stateDiffJudgements(opts stateDiffOptions, left, right designstate.Source) (statediff.Options, error) {
	lineage, lineageErr := statediff.ParseLineage(opts.lineage)
	population, populationErr := statediff.ParsePopulation(opts.population)
	for _, err := range []error{lineageErr, populationErr} {
		if err == nil {
			continue
		}
		if suggestion, ok := statediff.SuggestJudgements(left, right); ok {
			return statediff.Options{}, usageErrorf("%v; %s", err, statediff.DescribeSuggestion(suggestion))
		}
		return statediff.Options{}, usageError(err)
	}
	return statediff.Options{
		Lineage:                    lineage,
		Population:                 population,
		IncludeUnchanged:           opts.includeUnchanged,
		IncludeNotComparableFields: opts.includeNotComparable,
		IncludeOutOfPopulation:     opts.includeOutOfPopulation,
		IncludeFullValues:          opts.includeFullValues,
	}, nil
}

// writeStateDiff renders a diff in the requested format.
//
// markdown is the review rendering rather than this command's table as a
// Markdown table, because a diff is the one payload here that has a rendering of
// its own: it is the document somebody reads before approving a deployment, and
// a patch inside a table cell is not that. html is the same review as one
// self-contained file for a browser, and this is the one command that accepts
// it; every other command refuses the format in internal/output rather than
// printing a table under another name. Both are built from the same
// statediff.Summarize and statediff.DescribeChange the table and the text report
// use, so there is one rendering of a difference and not four.
func writeStateDiff(cmd *cobra.Command, format string, result statediff.Result) error {
	switch strings.ToLower(format) {
	case "json":
		encoded, err := statediff.Encode(result, false)
		if err != nil {
			return err
		}
		_, err = cmd.OutOrStdout().Write(encoded)
		return err
	case "markdown":
		_, err := io.WriteString(cmd.OutOrStdout(), statediff.FormatMarkdown(result))
		return err
	case "html":
		_, err := io.WriteString(cmd.OutOrStdout(), statediff.FormatHTML(result))
		return err
	default:
		return output.WriteTabular(cmd.OutOrStdout(), format, stateDiffTable(result))
	}
}

// stateDiffTable summarizes a diff for a human.
//
// The first four rows are the verdict, what it means, the coverage, and only
// then the change counts, in that order, from the one summary helper both CLIs
// use. A table that led with the change counts would invite exactly the
// misreading this whole comparison is shaped to prevent: on a real cross-source
// run most, but not all, of the possible field comparisons happen, so a count
// of nineteen differences is nineteen out of a comparison that was mostly, not
// entirely, possible.
func stateDiffTable(result statediff.Result) output.Table {
	rendered := statediff.Summarize(result)
	rows := [][]string{
		{"verdict", string(result.Summary.Verdict), rendered.Meaning},
		{"coverage", strconv.Itoa(result.Summary.Comparability.FieldCoveragePercent) + "%", rendered.Coverage},
		{"changes", strconv.Itoa(result.Summary.Added + result.Summary.Removed + result.Summary.Moved +
			result.Summary.ContentChanged + result.Summary.PropertyChanged), rendered.Changes},
		{"headline", "", rendered.Headline},
	}
	for _, row := range statediff.ChangedFields(result) {
		rows = append(rows, []string{"changed-field", row.Field,
			strconv.Itoa(row.Changed) + " of " + strconv.Itoa(row.Compared) + " comparisons differed"})
	}
	for _, limit := range result.Limits {
		rows = append(rows, []string{"limit", "", limit})
	}
	for _, change := range result.SubjectChanges {
		rows = append(rows, stateDiffChangeRows(statediff.DescribeChange(change))...)
	}
	for _, finding := range result.Findings {
		detail := fmt.Sprintf("%s; compared %d, not comparable %d",
			finding.ObjectType, finding.ComparedFields, finding.NotComparableFields)
		if finding.Reason != "" {
			detail += "; " + finding.Reason
		}
		rows = append(rows, []string{finding.Classification, finding.Name, detail})
		if placement := statediff.PlacementText(finding.Placements); placement != "" {
			rows = append(rows, []string{"placement", "", placement})
		}
		described := statediff.DescribeFinding(finding)
		for _, change := range described.Changes {
			rows = append(rows, stateDiffChangeRows(change)...)
		}
		if note := described.Note(); note != "" {
			rows = append(rows, []string{"change-detail", "", note})
		}
		for _, field := range finding.ChangedFields {
			rows = append(rows, []string{"change", field, "differs under every possible pairing"})
		}
		for _, entry := range finding.NotComparable {
			rows = append(rows, []string{"not-comparable-field", entry.Field,
				fmt.Sprintf("%s: %s/%s", entry.Side, entry.LeftState, entry.RightState)})
		}
	}
	return output.Table{Columns: []string{"SECTION", "NAME", "DETAIL"}, Rows: rows}
}

// stateDiffChangeRows renders one changed field as one row for the field and one
// row per line of the difference inside it.
//
// A row per line rather than one row carrying the whole difference is what
// keeps a table a table: a tabwriter column is destroyed by an embedded
// newline, and a five-line code body concatenated into one cell would break it.
// The values come from the shared renderer, which also keeps Go pointer
// addresses out of the output.
func stateDiffChangeRows(change statediff.ChangeDetail) [][]string {
	rows := [][]string{{"change", change.Field, change.Summary}}
	for _, line := range change.Lines {
		rows = append(rows, []string{"change-detail", "", line})
	}
	return rows
}
