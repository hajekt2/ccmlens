package access

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

func newProjectedStore(client *database.Client, schema *catalog.Catalog) (rowstore.ReadStore, error) {
	if client == nil || client.Driver() != "odbc" || client.Dialect() != "access" {
		return nil, fmt.Errorf("Access rowstore requires an ODBC Access database client")
	}
	listTables := func(ctx context.Context) ([]database.TableInfo, error) { return readTableNames(ctx, client) }
	dialect := client.SQLDialect()
	return sqlstore.New(client, schema, sqlstore.Config{
		Backend:            "access",
		ListPhysicalTables: listTables,
		LOBComparison:      false,
		Isolation:          rowstore.IsolationDriverDefault,
		ReadBatchSize:      50,
		QuoteIdentifier:    dialect.QuoteIdent, TableName: dialect.Table,
		Parameter:   dialect.Param,
		TopClause:   dialect.TopClause,
		LimitSuffix: dialect.LimitSuffix,
		TextMatch:   sqlstore.ContainsMatch("UCase", true, false),
		ExactMatch:  sqlstore.ExactMatch("UCase"),
		Begin: func(ctx context.Context, client *database.Client) (*database.Tx, error) {
			return client.BeginTx(ctx, nil)
		},
		Encode:        encode,
		Decode:        decode,
		Classify:      classifyError,
		ValidateValue: validateValue,
		AllowNullBool: false,
	})
}
