package cli

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newSchemaCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schema",
		Short: "Inspect tables and columns in the active database profile",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSchemaTables(cmd)
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "tables",
		Short: "List tables and views",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSchemaTables(cmd)
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "describe <table>",
		Short: "Describe columns for a table",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSchemaDescribe(cmd, args[0])
		},
	})

	return cmd
}

func openConfiguredDatabase(cmd *cobra.Command) (*App, *database.Client, error) {
	return openConfiguredDatabaseWith(cmd, database.Open)
}

func warnRepositoryVersionFailure(cmd *cobra.Command, app *App, err error) {
	app.Logger.Warn("could not verify repository schema version; commands will continue, but the repository may contain incompatibilities", "error", redactFailure(cmd, err.Error()))
}

func runSchemaTables(cmd *cobra.Command) error {
	app, client, err := openConfiguredDatabase(cmd)
	if err != nil {
		return err
	}
	defer client.Close()
	app.Logger.Debug("listing schema tables", "profile", app.Config.Profile)

	ctx, cancel := commandContext(cmd, app)
	defer cancel()

	tables, err := client.Tables(ctx)
	if err != nil {
		return err
	}
	return writePayload(cmd.OutOrStdout(), app.Config.Output, KindSchemaTables, tables, tablesTable(tables), app.Version)
}

func runSchemaDescribe(cmd *cobra.Command, tableName string) error {
	app, client, err := openConfiguredDatabase(cmd)
	if err != nil {
		return err
	}
	defer client.Close()
	app.Logger.Debug("describing schema table", "profile", app.Config.Profile, "table", tableName)

	ctx, cancel := commandContext(cmd, app)
	defer cancel()

	columns, err := client.Describe(ctx, tableName)
	if err != nil {
		return err
	}
	if len(columns) == 0 {
		return exstream.NotFoundError{Message: fmt.Sprintf("table %q not found", tableName)}
	}
	return writePayload(cmd.OutOrStdout(), app.Config.Output, KindSchemaDescribe, columns, columnsTable(columns), app.Version)
}

func tablesTable(items []database.TableInfo) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{item.Schema, item.Name, item.Type})
	}
	return output.Table{
		Columns: []string{"SCHEMA", "NAME", "TYPE"},
		Rows:    rows,
	}
}

func columnsTable(items []database.ColumnInfo) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{item.Name, item.Type, item.Nullable, item.Length})
	}
	return output.Table{
		Columns: []string{"NAME", "TYPE", "NULLABLE", "LENGTH"},
		Rows:    rows,
	}
}
