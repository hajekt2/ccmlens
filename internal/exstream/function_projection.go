package exstream

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) functionDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("FUNCTION descriptions require the shared read model")
	}
	row, _, err := s.readModel.FunctionDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if row == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("function %q not found for mode %q", label, mode)
	}
	columns := map[string]string{}
	for column, value := range row {
		text, err := repositoryRowValue("EFUNCTION", column, value)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	return columns, nil
}

func functionValues(ois []int64) []rowstore.Value {
	var values []rowstore.Value
	for _, oi := range ois {
		if oi >= math.MinInt32 && oi <= math.MaxInt32 {
			values = append(values, rowstore.Int32Value(int32(oi)))
		}
	}
	return values
}
func (s Store) functionArgumentColumns(ctx context.Context) (map[string]bool, error) {
	exists, err := s.tableExists(ctx, "EFUNC_ARG")
	if err != nil || !exists {
		return nil, err
	}
	return s.tableColumnSet(ctx, "EFUNC_ARG")
}
func (s Store) functionRows(ctx context.Context, projection rowstore.Projection) ([]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("FUNCTION fields require the shared read model")
	}
	projection.TextFields = projection.Fields
	rows, _, err := s.readModel.FunctionRows(ctx, projection)
	if err != nil {
		return nil, err
	}
	var result []map[string]string
	for _, function := range rows {
		row := map[string]string{}
		for _, field := range projection.Fields {
			row[field] = function.Text(field)
		}
		result = append(result, row)
	}
	return result, nil
}

// Both source families bind exact stored OI and version pairs without reselecting versions.
func (s Store) projectedExactRows(ctx context.Context, selects string, owners []objectVersion, read func(context.Context, rowstore.Projection) ([]map[string]string, error)) (map[string]map[string]string, error) {
	fields := strings.Split(selects, ",")
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	projection := rowstore.Projection{Fields: fields, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}}
	for _, owner := range owners {
		if owner.OI == 0 || owner.Version == 0 {
			continue
		}
		oi, version := functionValues([]int64{owner.OI}), functionValues([]int64{owner.Version})
		if len(oi) == 0 || len(version) == 0 {
			continue
		}
		projection.Any = append(projection.Any, rowstore.Predicate{{Column: "OI", Values: oi}, {Column: "VERSION", Values: version}})
	}
	result := map[string]map[string]string{}
	if len(projection.Any) == 0 {
		return result, nil
	}
	rows, err := read(ctx, projection)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		key := objectVersionKey(parseInt(row["OI"]), parseInt(row["VERSION"]))
		if _, held := result[key]; !held {
			result[key] = row
		}
	}
	return result, nil
}
func (s Store) functionRelationRows(ctx context.Context, table string, projection rowstore.Projection) ([]designmodel.FunctionOwnedRow, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("FUNCTION relations require the shared read model")
	}
	projection.TextFields = projection.Fields
	rows, _, err := s.readModel.FunctionRelationRows(ctx, table, projection)
	return rows, err
}
func (s Store) functionResourceRelationRows(ctx context.Context, table, target string, owners []objectVersion) ([]messageResourceRef, error) {
	projection := rowstore.Projection{Fields: []string{"SEQ_NUM", target}, NonNull: []string{target}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}, {Column: target}}}
	for _, owner := range owners {
		if predicate := messageOwnerPredicate(owner.OI, owner.Version); len(predicate) > 0 {
			projection.Any = append(projection.Any, predicate)
		}
	}
	if len(projection.Any) == 0 {
		return nil, nil
	}
	rows, err := s.functionRelationRows(ctx, table, projection)
	if err != nil {
		return nil, err
	}
	var result []messageResourceRef
	for _, row := range rows {
		oi := parseInt(row.Text(target))
		if oi != 0 {
			result = append(result, messageResourceRef{seq: parseInt(row.Text("SEQ_NUM")), refOI: oi})
		}
	}
	return result, nil
}

// Description omission is a projection choice, not a stored-source rewrite.
func descriptionFunctionScalars(columns map[string]string) designmodel.FunctionScalars {
	fields := rowstore.Row{}
	for column, text := range columns {
		fields[column] = rowstore.TextValue(text)
	}
	return designmodel.InterpretFunction(fields)
}
