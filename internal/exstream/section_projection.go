package exstream

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) sectionRows(ctx context.Context, fields []string, owners []objectVersion) ([]designmodel.SectionScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("section reads require the shared read model")
	}
	var pairs []designmodel.ObjectVersion
	for _, owner := range owners {
		if owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
			continue
		}
		pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
	}
	rows, _, err := s.readModel.SectionRows(ctx, fields, pairs)
	return rows, err
}

func (s Store) contentTreeSectionColumnRefs(ctx context.Context, owners []objectVersion, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	fields := make([]string, len(refs))
	for i, ref := range refs {
		fields[i] = ref.Column
	}
	sections, err := s.sectionRows(ctx, fields, owners)
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, section := range sections {
		for _, edge := range refs {
			oi := section.Integer(edge.Column)
			if oi == 0 {
				continue
			}
			ref, err := s.lookupObjectRef(ctx, edge.Kind, edge.TargetTable, edge.Role, oi)
			if err != nil {
				return result, err
			}
			result = append(result, ref)
		}
	}
	return result, nil
}

func (s Store) sectionTargets(ctx context.Context, ids []int64, fields []string, mode string, summary bool) ([]designmodel.SectionScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("section reads require the shared read model")
	}
	selection := designmodel.ModeLatest
	if mode == "approved" {
		selection = designmodel.ModeApproved
	}
	rows, _, err := s.readModel.SectionTargets(ctx, ids, fields, selection, summary)
	return rows, err
}
