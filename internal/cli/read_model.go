package cli

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/access"
	"github.com/hajekt2/ccmlens/internal/rowstore/sqlite"
	"github.com/hajekt2/ccmlens/internal/rowstore/sqlserver"
	"github.com/spf13/cobra"
)

// runReadModelCommand opens the database on a single connection and runs query
// through the design model. Commands that read through exstream.Store use
// runStoreCommand.
func runReadModelCommand[T any](cmd *cobra.Command, query func(context.Context, *designmodel.Model) (T, output.Table, error), write func(*App, T, output.Table) error) error {
	app, client, err := openConfiguredDatabaseWith(cmd, func(profile config.DatabaseProfile) (*database.Client, error) {
		return database.Open(singleConnectionAccessProfile(profile))
	})
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := commandContext(cmd, app)
	defer cancel()
	model, err := newReadModel(ctx, client)
	if err != nil {
		return err
	}
	value, table, err := query(ctx, model)
	if err != nil {
		return err
	}
	return write(app, value, table)
}

// newReadStore injects shared read primitives without moving the caller's
// remaining domain queries or changing its configured connection pool.
func newReadStore(ctx context.Context, client *database.Client, schema string) (exstream.Store, error) {
	model, err := newReadModel(ctx, client)
	if err != nil {
		return exstream.Store{}, err
	}
	return exstream.NewStore(client, schema).WithReadModel(model), nil
}

// newReadModel opens the read adapter for the client's dialect. SQL Server
// reads use the projected reader.
func newReadModel(ctx context.Context, client *database.Client) (*designmodel.Model, error) {
	schema := catalog.Current()
	var store rowstore.ReadStore
	var err error
	switch client.Dialect() {
	case "sqlite":
		store, err = sqlite.New(client, schema)
	case "access":
		store, err = access.NewProjectedReader(client, schema)
	case "sqlserver":
		store, err = sqlserver.NewProjectedReader(ctx, client, schema)
	default:
		return nil, fmt.Errorf("design model has no read adapter for dialect %q", client.Dialect())
	}
	if err != nil {
		return nil, err
	}
	return designmodel.New(store, schema)
}
