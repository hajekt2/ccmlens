package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SelectApplication applies strict approved selection, numeric OI lookup, and
// exact version snapshots. It never loads CONTENT or relation rows.
func (model *Model) SelectApplication(ctx context.Context, name, mode string, properties bool) (*ApplicationScalars, LoadStats, error) {
	policy := SelectLatest
	if mode == "approved" {
		policy = SelectApprovedStrict
	}
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi > 0 {
		if oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	if text, ok := strings.CutPrefix(mode, "version:"); ok {
		if version, err := strconv.ParseInt(text, 10, 64); err == nil && version > 0 {
			policy = SelectExactVersion
			if version > math.MaxInt32 {
				return nil, LoadStats{}, nil
			}
			predicate = append(predicate, rowstore.Term{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(version))}})
		}
	}
	predicate = append(predicate, policy.approvalPredicate("APPLICATION", true, true)...)
	fields := ApplicationHeaderColumns()
	if properties {
		fields = ApplicationPropertyColumns()
	}
	rows, stats, err := model.readApplicationProjection(ctx, rowstore.Projection{Fields: fields, Predicate: predicate, Limit: 1, Order: []rowstore.OrderTerm{{Column: "VERSION", Descending: true}, {Column: "OI"}}})
	if err != nil || len(rows) == 0 {
		return nil, stats, err
	}
	return &rows[0], stats, nil
}

// ListApplications selects the newest eligible row per OI before ordering.
// Approved has no fallback, and inventories retain their uncapped contract.
func (model *Model) ListApplications(ctx context.Context, mode VersionMode) ([]ApplicationScalars, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported application mode %q", mode)
	}
	return model.readApplicationProjection(ctx, rowstore.Projection{Fields: ApplicationHeaderColumns(), Predicate: policy.approvalPredicate("APPLICATION", true, true), Greatest: policy.greatestPerOI("APPLICATION", true, true, false), Order: []rowstore.OrderTerm{{Column: "NAME"}, {Column: "OI"}}})
}

// ApplicationRows reads exact owner-version pairs already selected by a
// snapshot or relation. It never reselects the owner's current version.
func (model *Model) ApplicationRows(ctx context.Context, fields []string, pairs []ObjectVersion) ([]ApplicationScalars, LoadStats, error) {
	if len(pairs) == 0 {
		return nil, LoadStats{}, nil
	}
	projection := rowstore.Projection{Fields: fields, TextFields: append([]string(nil), fields...), Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}}
	predicates, err := SelectExactVersion.exactPairPredicates(pairs)
	if err != nil {
		return nil, LoadStats{}, err
	}
	projection.Any = predicates
	rows, stats, err := model.readApplicationFields(ctx, projection)
	if err != nil {
		return nil, stats, err
	}
	var result []ApplicationScalars
	for _, row := range rows {
		result = append(result, InterpretApplication(row))
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func (model *Model) readApplicationFields(ctx context.Context, projection rowstore.Projection) ([]rowstore.Row, LoadStats, error) {
	rows, statements, err := model.store.ReadApplicationProjection(ctx, projection)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), Statements: statements}, err
}

func (model *Model) readApplicationProjection(ctx context.Context, projection rowstore.Projection) ([]ApplicationScalars, LoadStats, error) {
	// Projected values keep the driver spelling: ODBC may return padded numeric
	// strings. Keep that spelling and the sql.NullInt64 shape below.
	projection.TextFields = append([]string(nil), projection.Fields...)
	rows, stats, err := model.readApplicationFields(ctx, projection)
	if err != nil {
		return nil, stats, err
	}
	var result []ApplicationScalars
	for _, row := range rows {
		if name, present := row["NAME"]; present && name.IsNull() {
			return nil, stats, fmt.Errorf("application header requires a non-NULL NAME")
		}
		for _, column := range []string{"OI", "VERSION", "VERSION_STATUS", "FOLDER_OI", "CHECKOUTSTATUS"} {
			value, present := row[column]
			if !present {
				continue
			}
			if value.IsNull() {
				if column == "OI" || column == "VERSION" {
					return nil, stats, fmt.Errorf("application header requires a non-NULL %s", column)
				}
				continue
			}
			text, _ := value.Text()
			if _, err := strconv.ParseInt(text, 10, 64); err != nil {
				return nil, stats, fmt.Errorf("application header %s: %w", column, err)
			}
		}
		result = append(result, InterpretApplication(row))
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}
