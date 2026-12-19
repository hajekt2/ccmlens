package exstream

import (
	"context"
)

// existingTableProfile reuses presence supplied by a physical enumeration.
// It does not repeat the table-name lookup for an already listed relation.
func (s Store) existingTableProfile(ctx context.Context, table string) (TableProfile, error) {
	profile := TableProfile{Name: table, Exists: true}
	var err error
	profile.Rows, err = s.readModel.CountDiagnosticRows(ctx, table)
	if err != nil {
		return profile, err
	}
	profile.Columns, err = s.physicalSchema().CountColumns(ctx, table)
	return profile, err
}

func (s Store) tableExists(ctx context.Context, table string) (bool, error) {
	exists, _, err := s.physicalSchema().TableExists(ctx, table)
	return exists, err
}
