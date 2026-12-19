package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// metadataAppliedValueRows reads the OBJECT_X_METADATA rows that set a value for
// one declaration. bound caps the rows the read returns and reports whether it
// reached that cap, decided on the rows the statement returned before any owner
// was dropped or a duplicate folded.
func (s Store) metadataAppliedValueRows(ctx context.Context, metadataOI int64, mode string, bound int) ([]MetadataValueUse, []int64, bool, error) {
	if s.readModel == nil {
		return nil, nil, false, fmt.Errorf("metadata values require the shared read model")
	}
	spec := rowstore.MetadataValuesRead{MetadataOI: metadataOI, Approved: mode == "approved", OwnerTables: map[string]string{}, Limit: componentUseReadLimit(bound)}
	for _, column := range []string{"VALUE_TEXT", "VALUE_VARIABLE_OI"} {
		present, err := s.tableHasColumn(ctx, "OBJECT_X_METADATA", column)
		if err != nil {
			return nil, nil, false, err
		}
		if present {
			spec.Fields = append(spec.Fields, column)
		}
	}
	if spec.Approved {
		for tn, table := range designmodel.MetadataOwnerTables() {
			present, err := s.tableExists(ctx, table)
			if err != nil {
				return nil, nil, false, err
			}
			if present {
				spec.OwnerTables[tn] = table
			}
		}
	}
	rows, _, err := s.readModel.MetadataValueRows(ctx, spec)
	if err != nil {
		return nil, nil, false, err
	}
	rows, truncated := readWithinComponentUseBound(rows, bound)
	var result []MetadataValueUse
	var variables []int64
	seen := map[string]bool{}
	for _, row := range rows {
		oi, err := row.Integer("OWNER_OI")
		if err != nil {
			return nil, nil, false, err
		}
		version, err := row.Integer("OWNER_VERSION")
		if err != nil {
			return nil, nil, false, err
		}
		seq, err := row.Integer("SEQ_NUM")
		if err != nil {
			return nil, nil, false, err
		}
		tn := row.Text("OWNER_TN")
		kind := metadataOwnerKind(tn)
		key := fmt.Sprintf("%s:%d:%d:%d", tn, oi, version, seq)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, MetadataValueUse{Role: "metadata_value", OwnerTN: tn, OwnerKind: kind, OwnerDXFElement: objectRefDXFElement(kind), OwnerDXFReference: objectRefDXFReference(kind), OwnerOI: oi, OwnerVersion: version, OwnerDisplayVersion: displayVersion(version), Seq: seq, ValueText: row.Text("VALUE_TEXT")})
		variables = append(variables, parseInt(row.Text("VALUE_VARIABLE_OI")))
	}
	return result, variables, truncated, nil
}
