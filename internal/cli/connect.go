package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

// connectResult is the connect command's payload. It pairs the connection check
// with the repository schema verdict so one command answers both whether the
// CLI can reach the profile and whether the repository behind it is a version
// the CLI covers.
type connectResult struct {
	Profile    string                           `json:"profile"`
	Result     database.ConnectionStatus        `json:"result"`
	Repository exstream.RepositoryVersionStatus `json:"repository"`
}

func newConnectCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "connect",
		Short: "Test the active database profile and report its repository schema version",
		Long: `Test the active database profile.

The command pings the configured database and then reads EVERSION.CVERSION, the
repository's own schema version. The verdict is supported when that version is
the one this CLI covers, unsupported when the repository reports
a different version, and unknown when the version cannot be read at all.

An unsupported or unknown verdict is advisory rather than fatal: every command
still runs, but its output may contain incompatibilities.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()
			app.Logger.Debug("testing database connection", "profile", app.Config.Profile, "driver", app.Config.ActiveProfile.Driver, "dialect", client.Dialect())

			ctx, cancel := commandContext(cmd, app)
			defer cancel()

			status, err := client.Ping(ctx)
			if err != nil {
				return err
			}

			value := connectResult{
				Profile:    app.Config.Profile,
				Result:     status,
				Repository: connectRepositoryVersion(ctx, app, client),
			}
			table := output.Table{
				Columns: []string{"PROFILE", "DRIVER", "DIALECT", "STATUS", "LATENCY", "REPOSITORY_VERSION", "SUPPORTED_VERSION", "VERSION_STATUS"},
				Rows: [][]string{{
					value.Profile,
					value.Result.Driver,
					value.Result.Dialect,
					value.Result.Status,
					value.Result.Latency,
					value.Repository.RepositoryVersion,
					value.Repository.SupportedRepositoryVersion,
					value.Repository.Status,
				}},
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindConnect, value, table, app.Version)
		},
	}
}

// connectRepositoryVersion reads the repository schema verdict for connect.
// A probe that fails reports an unknown verdict naming the reason rather than
// failing the command: the ping already answered the connectivity half of the
// question, and a verdict that says why it is unknown beats no output at all.
// The failure is not warned about a second time here, because opening the
// profile already warned on stderr and the reason travels in the result.
func connectRepositoryVersion(ctx context.Context, app *App, client *database.Client) exstream.RepositoryVersionStatus {
	store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
	if err != nil {
		return connectRepositoryVersionFailure(app, err)
	}
	status, err := store.RepositoryVersionStatus(ctx)
	if err == nil {
		return status
	}
	return connectRepositoryVersionFailure(app, err)
}

func connectRepositoryVersionFailure(app *App, err error) exstream.RepositoryVersionStatus {
	message := redactConfiguredFailure(app.Config, err.Error())
	app.Logger.Debug("reading the repository schema version failed", "error", message)
	return exstream.RepositoryVersionStatus{
		SupportedRepositoryVersion: exstream.SupportedRepositorySchemaVersion,
		Status:                     exstream.RepositoryVersionUnknown,
		Warning:                    "repository schema version could not be read: " + message,
	}
}
