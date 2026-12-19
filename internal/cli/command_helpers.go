package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func runStoreCommand[T any](cmd *cobra.Command, query func(context.Context, exstream.Store) (T, output.Table, error), write func(*App, T, output.Table) error) error {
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
	value, table, err := query(ctx, store)
	if err != nil {
		return err
	}
	return write(app, value, table)
}

func validatedMode(mode string) error {
	if !validVersionMode(mode) {
		return usageErrorf("unsupported mode %q; expected latest or approved", mode)
	}
	return nil
}

// applicationSnapshotAtMode reads the snapshot of the application version a
// command's --mode selects. It resolves an exact application history first, so
// 'app state', 'app report' and the exact '--left-version' of 'app diff' read one
// history through one path, and the mode the snapshot and the document built from
// it carry is that history's stored VERSION.
func applicationSnapshotAtMode(ctx context.Context, store exstream.Store,
	application, mode string) (exstream.ApplicationSnapshot, error) {
	mode, err := store.ResolveApplicationMode(ctx, application, mode)
	if err != nil {
		return exstream.ApplicationSnapshot{}, err
	}
	return store.ApplicationSnapshot(ctx, application, mode)
}

// validatedApplicationMode checks the --mode of a command whose subject is one
// application. Such a command can also read one exact application history, which
// --mode names the way the readers spell it: "version:<N>", N being a version
// this application stores. The number is resolved once the repository is open,
// by exstream.Store.ResolveApplicationMode, so the stored VERSION and the display
// version 'app versions' prints beside it both select one history.
//
// Only the application commands take this mode. A history is an APPLICATION
// history, so an object command's --mode keeps the two policy words: the number
// an object command names would have to mean a version of that object, and no
// read resolves it that way.
func validatedApplicationMode(mode string) error {
	if _, exact := designmodel.ApplicationHistoryVersion(mode); exact {
		return nil
	}
	if !validVersionMode(mode) {
		return usageErrorf("unsupported mode %q; expected latest, approved, or version:<N> for one version of this application", mode)
	}
	return nil
}
