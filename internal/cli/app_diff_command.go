package cli

import (
	"fmt"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/statediff"
	"github.com/spf13/cobra"
)

func newAppDiffCommand() *cobra.Command {
	var leftMode, rightMode, rightProfile string
	var leftVersion, rightVersion int64
	var state stateDiffOptions
	var depth string
	cmd := &cobra.Command{
		Use:   "diff <application>",
		Short: "Compare two states of an Exstream application",
		// One of the two commands with an HTML rendering; see rendersHTML in
		// root.go.
		Annotations: map[string]string{"renders_html": "true"},
		Long: `Compare two states of an Exstream application.

Without --right-state this compares two states of the repository - two version
modes, two exact versions, or two configured profiles - as design-state
documents through the shared diff engine.

With --right-state <file.json> the right side is a stored design-state document
instead, from either CLI. That is the cross-source comparison: a repository
application against the compiled .pub built from it, once that file has
been exported with '` + buildinfo.PackageTool + ` state'. The result is the shared
design_state_diff document. Like 'app state', every app diff writes that
document without a command envelope: it carries its own schema_version and
kind, and ` + buildinfo.PackageTool + ` writes the identical shape.

There is no --right-package. Reading a .pub needs the .pub parser, which this
binary must not link; the compiled file reaches this command as a design-state
document. The same comparison also runs in one command on the other CLI, which
can parse the .pub in place:

  ` + buildinfo.PackageTool + ` diff repository-state.json site.pub \
      --lineage same-lineage --population intersecting-populations

--lineage and --population are required with --right-state and have no
defaults. Both change the answer, nothing in either document settles them, and a
default would be an assumption nobody reads.

--lineage is also accepted with --right-profile, where it defaults to
unrelated-lineage. Two configured profiles are usually two repositories, whose
object ids collide freely; where they are instead two dialect copies of one
repository - an Access, SQLite, or SQL Server copy of the same database - pass
--lineage same-lineage so that objects pair by id and a rename reads as a rename.
Two states of one profile are one lineage by construction and take no flag.

--depth applies to every comparison. It defaults to detailed, which additionally
reads each object's code body; --depth standard compares identity, structure, and
settings only and skips those reads.

The result leads with a verdict and with the fraction of the comparison that was
possible. Read them together: no-differences-among-comparable-fields is not the
same statement as no differences, and a repository-to-.pub run compares most
of the fields it names but not all of them.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if state.rightState != "" {
				if rightProfile != "" || cmd.Flags().Changed("right-mode") || rightVersion != 0 {
					return usageErrorf("--right-state selects the right side; --right-mode, --right-version, and --right-profile do not apply")
				}
				selectedDepth, err := designStateDepth(depth)
				if err != nil {
					return err
				}
				if !validVersionMode(leftMode) {
					return usageErrorf("unsupported left mode %q; expected latest or approved", leftMode)
				}
				if leftVersion < 0 {
					return usageErrorf("application versions must not be negative")
				}
				state.leftMode, state.leftVersion, state.depth = leftMode, leftVersion, selectedDepth
				return runStateDiff(cmd, args[0], state)
			}
			// The include options and the gate below read this path's own result, so
			// they are accepted here. --population is not: an accepted flag that no
			// reading uses is a default under another name.
			if cmd.Flags().Changed("population") {
				return usageErrorf("--population applies to --right-state only")
			}
			// The population is settled here - both sides are the named
			// application's closure - and so is the lineage of two states of one
			// profile. The lineage of two profiles is not: they are usually two
			// repositories, and sometimes two dialect copies of one, and no fact
			// this command can read tells the two apart.
			if cmd.Flags().Changed("lineage") && rightProfile == "" {
				return usageErrorf("--lineage applies to --right-state or --right-profile only: " +
					"two states of one profile are one repository lineage by construction")
			}
			selectedDepth, err := designStateDepth(depth)
			if err != nil {
				return err
			}
			if !validVersionMode(leftMode) {
				return usageErrorf("unsupported left mode %q; expected latest or approved", leftMode)
			}
			if !validVersionMode(rightMode) {
				return usageErrorf("unsupported right mode %q; expected latest or approved", rightMode)
			}
			if leftVersion < 0 || rightVersion < 0 {
				return usageErrorf("application versions must not be negative")
			}
			// The lineage override is parsed before anything is opened, so a
			// misspelled value costs a usage error rather than two database
			// connections and two application projections.
			lineageOverride := statediff.Lineage("")
			if cmd.Flags().Changed("lineage") {
				parsed, parseErr := statediff.ParseLineage(state.lineage)
				if parseErr != nil {
					return usageError(parseErr)
				}
				lineageOverride = parsed
			}
			configuredApp, err := getApp(cmd)
			if err != nil {
				return err
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				if rightProfile != "" {
					return fmt.Errorf("left profile %q: %w", configuredApp.Config.Profile, err)
				}
				return err
			}
			defer client.Close()
			ctx, cancel := commandContext(cmd, app)
			defer cancel()
			leftStore, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			// Both snapshots can reuse this store's bounded CONTENT decode cache.
			// A second profile needs its own cache because its object ids may name
			// different payloads.
			leftStore = leftStore.WithContentDecodeCache(exstream.NewContentDecodeCache())
			rightStore := leftStore
			rightConfig := app.Config
			rightLineage := statediff.SameLineage
			if rightProfile != "" {
				profile, profileErr := config.DatabaseProfileByName(app.Config, rightProfile)
				if profileErr != nil {
					return usageError(profileErr)
				}
				rightClient, openErr := database.Open(profile)
				if openErr != nil {
					return fmt.Errorf("right profile %q: %w", rightProfile, openErr)
				}
				defer rightClient.Close()
				rightStore, err = newReadStore(ctx, rightClient, profile.Schema)
				if err != nil {
					return fmt.Errorf("right profile %q: %w", rightProfile, err)
				}
				rightConfig.Profile = rightProfile
				rightConfig.ActiveProfile = profile
				// Two configured profiles are two repositories unless the operator
				// says otherwise, because that is the reading that is wrong in the
				// safe direction: pairing two unrelated OI spaces would compare a
				// variable with a page, while declining to pair costs only the
				// rename detection, which the finding still reports as one removal
				// and one addition.
				rightLineage = statediff.UnrelatedLineage
				if lineageOverride != "" {
					rightLineage = lineageOverride
				}
			}

			leftSnapshot, err := repositorySnapshotSelection(ctx, leftStore, args[0], leftMode, leftVersion)
			if err != nil {
				if rightProfile != "" {
					return fmt.Errorf("left profile %q: %w", app.Config.Profile, err)
				}
				return err
			}
			left, err := repositoryDesignState(ctx, leftStore, leftSnapshot,
				designStateSource(app.Config), selectedDepth, app.Version.Complete().Version)
			if err != nil {
				if rightProfile != "" {
					return fmt.Errorf("left profile %q: %w", app.Config.Profile, err)
				}
				return err
			}

			rightSnapshot, err := repositorySnapshotSelection(ctx, rightStore, args[0], rightMode, rightVersion)
			if err != nil {
				if rightProfile != "" {
					return fmt.Errorf("right profile %q: %w", rightProfile, err)
				}
				return err
			}
			right, err := repositoryDesignState(ctx, rightStore, rightSnapshot,
				designStateSource(rightConfig), selectedDepth, app.Version.Complete().Version)
			if err != nil {
				if rightProfile != "" {
					return fmt.Errorf("right profile %q: %w", rightProfile, err)
				}
				return err
			}

			// The population is settled by this repository-only command path: both
			// sides were selected as the named application's closure, whichever
			// profile they came from. The lineage is settled only for two states of
			// one profile; for two profiles it is the operator's, defaulted above.
			// The repository/package path keeps requiring both, because those
			// documents do not prove that the package was built from this
			// repository.
			result, err := statediff.Compare(left, right, statediff.Options{
				Lineage: rightLineage, Population: statediff.SamePopulation,
				Depth:                      selectedDepth,
				IncludeUnchanged:           state.includeUnchanged,
				IncludeNotComparableFields: state.includeNotComparable,
				IncludeOutOfPopulation:     state.includeOutOfPopulation,
				IncludeFullValues:          state.includeFullValues,
			})
			if err != nil {
				return err
			}
			if err := writeStateDiff(cmd, app.Config.Output, result); err != nil {
				return err
			}
			if state.failOnChange && result.Gates() {
				return gateErrorf("app diff: --fail-on-change matched: verdict %s", result.Summary.Verdict)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&leftMode, "left-mode", "approved", "left version selection mode: latest or approved")
	cmd.Flags().StringVar(&rightMode, "right-mode", "latest", "right version selection mode: latest or approved")
	cmd.Flags().Int64Var(&leftVersion, "left-version", 0, "exact left application version: the stored VERSION or its display version, as 'app versions' prints either (overrides --left-mode)")
	cmd.Flags().Int64Var(&rightVersion, "right-version", 0, "exact right application version: the stored VERSION or its display version, as 'app versions' prints either (overrides --right-mode)")
	cmd.Flags().StringVar(&rightProfile, "right-profile", "", "compare against a second configured database profile")
	cmd.Flags().StringVar(&state.rightState, "right-state", "",
		"compare against a stored design-state document written by either CLI")
	cmd.Flags().StringVar(&depth, "depth", string(designstate.DepthDetailed),
		"comparison depth: standard or detailed. It is a ceiling; a stored --right-state document may lower it")
	cmd.Flags().StringVar(&state.lineage, "lineage", "",
		"required with --right-state; with --right-profile it defaults to unrelated-lineage: "+statediff.LineageFlagUsage)
	cmd.Flags().StringVar(&state.population, "population", "",
		"required with --right-state: "+statediff.PopulationFlagUsage)
	cmd.Flags().BoolVar(&state.includeUnchanged, "include-unchanged", false,
		"emit a finding for every unchanged object")
	cmd.Flags().BoolVar(&state.includeNotComparable, "include-not-comparable-fields", false,
		"list, per finding, every field that could not be compared and which document declared it")
	cmd.Flags().BoolVar(&state.includeOutOfPopulation, "include-out-of-population", false,
		"list the objects only one side holds when the two populations only intersect")
	cmd.Flags().BoolVar(&state.includeFullValues, "include-full-values", false,
		"carry both sides' whole lists beside a delta change in the JSON; the delta itself is always present")
	cmd.Flags().BoolVar(&state.failOnChange, "fail-on-change", false,
		"exit "+strconv.Itoa(ExitGate)+" when object or subject differences are found, or nothing is comparable; a partial comparison with no difference does not gate")
	return cmd
}
