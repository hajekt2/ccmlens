package designmodel

import "context"

// RepositoryVersionRead preserves absence independently from version values.
// Values retain transport text, including converted malformed/NULL codes.
type RepositoryVersionRead struct {
	TableAvailable, HasRows, ColumnAvailable bool
	Values                                   []string
}

func (model *Model) ReadRepositoryVersion(ctx context.Context) (RepositoryVersionRead, LoadStats, error) {
	result := RepositoryVersionRead{}
	stats := LoadStats{}
	exists, statements, err := model.hasPhysicalTable(ctx, "EVERSION")
	stats.Statements, stats.PhysicalSchemaStatements = statements, statements
	if err != nil || !exists {
		return result, stats, err
	}
	result.TableAvailable = true
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return result, stats, err
	}
	defer tx.Rollback()
	rows, readErr := tx.ReadScalarColumns(ctx, "EVERSION", []string{"CVERSION"}, []string{"CVERSION"})
	stats.Batches++
	stats.Statements += tx.Counters().Statements
	stats.RowsRead = len(rows)
	if err := tx.Rollback(); err != nil {
		return result, stats, err
	}
	if readErr != nil {
		// Physical drift is advisory only when the selected column is actually
		// absent. Do not turn permission, timeout, or transport failures into it.
		columns, statements, err := model.physicalColumns(ctx, "EVERSION")
		stats.Statements += statements
		stats.PhysicalSchemaStatements += statements
		if err != nil || columns["CVERSION"] {
			return result, stats, readErr
		}
		tx, err := model.store.Begin(ctx)
		if err != nil {
			return result, stats, err
		}
		defer tx.Rollback()
		count, err := tx.CountWhere(ctx, "EVERSION", nil)
		stats.Batches++
		stats.Statements += tx.Counters().Statements
		stats.RowsRead++
		if err != nil {
			return result, stats, err
		}
		if err := tx.Rollback(); err != nil {
			return result, stats, err
		}
		result.HasRows = count != 0
		return result, stats, nil
	}
	result.ColumnAvailable = true
	result.HasRows = len(rows) != 0
	for _, row := range rows {
		result.Values = append(result.Values, row["CVERSION"].ReadText())
	}
	stats.RowsReturned = len(result.Values)
	return result, stats, nil
}
