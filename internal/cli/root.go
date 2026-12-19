package cli

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type appContextKey struct{}

type App struct {
	Config  config.Config
	Logger  *slog.Logger
	Version version.Info
}

// refuseUnknownSubcommands makes every command group refuse a subcommand it
// does not have. Cobra otherwise prints a group's help and succeeds whatever
// follows it, so a typo such as `app lst --json` would exit 0 with help on
// standard output. A bare group still prints its help, without a profile.
func refuseUnknownSubcommands(cmd *cobra.Command) {
	for _, child := range cmd.Commands() {
		refuseUnknownSubcommands(child)
	}
	if !cmd.HasParent() || cmd.Runnable() || !cmd.HasSubCommands() {
		return
	}
	cmd.Args = func(group *cobra.Command, args []string) error {
		if len(args) > 0 {
			return usageErrorf("unknown command %q for %q", args[0], group.CommandPath())
		}
		return nil
	}
	cmd.RunE = func(group *cobra.Command, _ []string) error { return group.Help() }
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[helpOnlyAnnotation] = "true"
}

const helpOnlyAnnotation = "help_only"

func effectiveOutput(opts rootOptions) string {
	if opts.json {
		return "json"
	}
	return strings.ToLower(opts.output)
}

func bindFlags(v *viper.Viper, root *cobra.Command) error {
	flags := root.PersistentFlags()
	for _, name := range []string{"profile", "json", "output", "timeout"} {
		if err := v.BindPFlag(name, flags.Lookup(name)); err != nil {
			return err
		}
	}
	if err := v.BindPFlag("log_level", flags.Lookup("log-level")); err != nil {
		return err
	}
	return nil
}

func getApp(cmd *cobra.Command) (*App, error) {
	app, ok := cmd.Context().Value(appContextKey{}).(*App)
	if !ok || app == nil {
		return nil, fmt.Errorf("application context is not initialized")
	}
	return app, nil
}

func commandContext(cmd *cobra.Command, app *App) (context.Context, context.CancelFunc) {
	return context.WithTimeout(cmd.Context(), app.Config.Timeout)
}

// rendersHTML reports whether a command has an HTML rendering of its own, which
// is app diff and app state. It is an annotation rather than a name test so
// that the command declares it beside its other formats.
func rendersHTML(cmd *cobra.Command) bool {
	return cmd.Annotations["renders_html"] == "true"
}

func skipsConfig(cmd *cobra.Command) bool {
	for current := cmd; current != nil; current = current.Parent() {
		if current.Annotations["skip_config"] == "true" {
			return true
		}
	}
	return false
}
