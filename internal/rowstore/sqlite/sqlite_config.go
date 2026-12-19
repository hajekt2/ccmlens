package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

func newProjectedStore(client *database.Client, schema *catalog.Catalog) (rowstore.ReadStore, error) {
	if client == nil || client.Driver() != "sqlite" || client.Dialect() != "sqlite" {
		return nil, fmt.Errorf("SQLite rowstore requires a SQLite database client")
	}
	if err := caseFoldErr; err != nil {
		return nil, fmt.Errorf("SQLite %s fold is unavailable: %w", caseFold, err)
	}
	dialect := client.SQLDialect()
	quoteIdentifier := dialect.QuoteIdent
	return sqlstore.New(client, schema, sqlstore.Config{
		Backend:               "sqlite",
		BatchPredicateCounts:  true,
		ListPhysicalTables:    client.Tables,
		InspectPhysicalSchema: inspectPhysicalSchema,
		LOBComparison:         true,
		Isolation:             rowstore.IsolationSerializable, ReadBatchSize: 500,
		// Keep T-spelled stored values; predicates also match space-spelled
		// stored dates.
		DateTimePredicateSpellings: true,
		QuoteIdentifier:            dialect.QuoteIdent, TableName: dialect.Table,
		SelectExtraColumn: func(column catalog.Column) string {
			switch column.Type.Kind {
			case catalog.TypeBlob, catalog.TypeText, catalog.TypeMemo:
				return "typeof(" + quoteIdentifier(column.Name) + ")"
			case catalog.TypeDateTime:
				name := quoteIdentifier(column.Name)
				switch column.Name {
				case "EDIT_CREATED", "EDIT_LASTEDITED", "CHECKOUTDATE":
					return "cast(" + name + " as text)"
				default:
					return sqliteDateTimeStorageText(name)
				}
			default:
				return ""
			}
		},
		CatalogRowGuard: sqlstore.SQLiteCatalogRowGuard(quoteIdentifier),
		Parameter:       dialect.Param,
		TextMatch:       sqlstore.ContainsMatch(caseFold, false, true),
		ExactMatch:      sqlstore.ExactMatch(caseFold),
		TopClause:       dialect.TopClause,
		LimitSuffix:     dialect.LimitSuffix,
		Begin: func(ctx context.Context, client *database.Client) (*database.Tx, error) {
			return client.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		},
		Encode: encode,
		Decode: decode,
		Literal: func(column catalog.Column, value rowstore.Value) (string, bool) {
			if column.Type.Kind == catalog.TypeBlob && !value.IsNull() {
				data, ok := value.Blob()
				if ok && len(data) == 0 {
					return "zeroblob(0)", true
				}
			}
			return "", false
		},
		Classify:      classifyError,
		AllowNullBool: false,
	})
}
