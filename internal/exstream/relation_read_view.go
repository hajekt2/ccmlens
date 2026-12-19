package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) readRelationRows(ctx context.Context, spec designmodel.RelationRead) ([]rowstore.Row, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("relation reads require the shared read model")
	}
	if spec.Table == "SECTION_X_SECTION" || spec.Table == "SECTION_X_PARA" {
		rows, _, err := s.readModel.SectionRelationRows(ctx, spec)
		return rows, err
	}
	rows, _, err := s.readModel.RelationRows(ctx, spec)
	return rows, err
}
func relationOwners(owners []objectVersion) []designmodel.RelationOwner {
	owners = uniqueObjectVersions(owners)
	result := make([]designmodel.RelationOwner, len(owners))
	for i, owner := range owners {
		result[i] = designmodel.RelationOwner{OI: owner.OI, Version: owner.Version}
	}
	return result
}
func relationRefRows(rows []rowstore.Row) ([]relationRef, error) {
	var result []relationRef
	for _, row := range rows {
		var owner int64
		if value, ok := row["OWNER_OI"]; ok {
			var err error
			owner, err = designmodel.RelationLong(value)
			if err != nil {
				return nil, fmt.Errorf("relation owner: %w", err)
			}
		}
		seq, err := designmodel.RelationLong(row["SEQ_NUM"])
		if err != nil {
			return nil, fmt.Errorf("relation sequence: %w", err)
		}
		ref, err := designmodel.RelationLong(row["REF_OI"])
		if err != nil {
			return nil, fmt.Errorf("relation reference: %w", err)
		}
		if row["REF_OI"].IsNull() || ref == 0 {
			continue
		}
		if value, ok := row["OWNER_OI"]; ok && value.IsNull() {
			continue
		}
		result = append(result, relationRef{OwnerOI: owner, Seq: seq, RefOI: ref})
	}
	return result, nil
}
