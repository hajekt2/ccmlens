package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/spf13/cobra"
)

func openConfiguredDatabaseWith(cmd *cobra.Command, open func(config.DatabaseProfile) (*database.Client, error)) (*App, *database.Client, error) {
	app, err := getApp(cmd)
	if err != nil {
		return nil, nil, err
	}
	profile, err := config.RequireDatabaseProfile(app.Config)
	if err != nil {
		return nil, nil, usageError(err)
	}
	client, err := open(profile)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := commandContext(cmd, app)
	defer cancel()
	store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
	if err != nil {
		warnRepositoryVersionFailure(cmd, app, err)
	} else {
		versionStatus, err := store.RepositoryVersionStatus(ctx)
		if err != nil {
			warnRepositoryVersionFailure(cmd, app, err)
		} else if versionStatus.Warning != "" {
			app.Logger.Warn(versionStatus.Warning)
		}
	}
	return app, client, nil
}
