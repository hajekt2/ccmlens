package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SelectedVersionSpec is a read shape, not a capability or a key domain.
// Callers retain their strict/fallback policy and physical versionless shape.
type SelectedVersionSpec struct {
	Table                 string
	HasVersion, HasStatus bool
}
type SelectedVersion struct {
	OI      int64
	Version *int64
}

type selectedVersionCodec string

const (
	selectionInteger     selectedVersionCodec = "integer"
	selectionScalar      selectedVersionCodec = "scalar"
	selectionApplication selectedVersionCodec = "application_header"
	selectionMessage     selectedVersionCodec = "message_scalar"
	selectionQueue       selectedVersionCodec = "queue_header"
)

type selectedVersionPolicy struct {
	table              string
	longIDs            bool
	transport          rowstore.SelectionTransport
	codec              selectedVersionCodec
	excludeNullVersion bool
}

// Only exceptions to the generic 64-bit read are listed. Strict approved
// selection is supplied by the caller, never inferred from registry membership.
// VERSION-less reference reads retain their own shape.
var selectedVersionPolicies = []selectedVersionPolicy{
	{"APPLICATION", true, rowstore.SelectionScalarText, selectionApplication, true},
	{"DOCUMENT", true, rowstore.SelectionScalarText, selectionScalar, true},
	{"SECTION", true, rowstore.SelectionScalarText, selectionScalar, true},
	{"EFUNCTION", true, rowstore.SelectionCatalogNumeric, selectionInteger, false},
	{"MESSAGE", true, rowstore.SelectionScalarText, selectionMessage, false},
	{"LIBRARYRULE", true, rowstore.SelectionCatalogNumeric, selectionInteger, false},
	{"OUTPUT_QUEUE", true, rowstore.SelectionCatalogNumeric, selectionQueue, false},
}

func init() {
	if err := validateSelectedVersionPolicies(selectedVersionPolicies); err != nil {
		panic(err)
	}
}
func validateSelectedVersionPolicies(policies []selectedVersionPolicy) error {
	seen := map[string]bool{}
	for _, policy := range policies {
		if seen[policy.table] {
			return fmt.Errorf("duplicate selected-version table %s", policy.table)
		}
		seen[policy.table] = true
		table, ok := catalog.Current().Table(policy.table)
		if !ok {
			return fmt.Errorf("unknown selected-version table %s", policy.table)
		}
		if policy.table != table.Name {
			return fmt.Errorf("noncanonical selected-version table %s", policy.table)
		}
		for _, field := range []string{"OI", "VERSION", "VERSION_STATUS"} {
			if _, ok := table.Column(field); !ok {
				return fmt.Errorf("%s lacks selected-version field %s", table.Name, field)
			}
		}
		switch policy.transport {
		case rowstore.SelectionInteger64, rowstore.SelectionScalarText, rowstore.SelectionCatalogNumeric:
		default:
			return fmt.Errorf("invalid selected-version transport %q", policy.transport)
		}
		switch policy.codec {
		case selectionInteger:
			if policy.transport == rowstore.SelectionScalarText {
				return fmt.Errorf("integer selection cannot use scalar text")
			}
		case selectionScalar, selectionApplication, selectionMessage:
			if policy.transport != rowstore.SelectionScalarText {
				return fmt.Errorf("scalar selection requires scalar text")
			}
		case selectionQueue:
			if policy.transport != rowstore.SelectionCatalogNumeric {
				return fmt.Errorf("queue selection requires catalog numeric transport")
			}
		default:
			return fmt.Errorf("invalid selected-version codec %q", policy.codec)
		}
		if policy.excludeNullVersion && policy.codec != selectionApplication && policy.codec != selectionScalar {
			return fmt.Errorf("NULL-excluding selection requires a greatest-row scalar contract")
		}
	}
	return nil
}

func selectedVersionPolicyForTable(table string) selectedVersionPolicy {
	table = strings.ToUpper(table)
	for _, policy := range selectedVersionPolicies {
		if policy.table == table {
			return policy
		}
	}
	return selectedVersionPolicy{table: table, transport: rowstore.SelectionInteger64, codec: selectionInteger}
}

// SelectedVersions returns immutable selection results. It neither falls back
// after strict approved absence nor accepts exact-pair/selection policies.
// Generic approved fallback is a separate reference-header decision.
func (model *Model) SelectedVersions(ctx context.Context, spec SelectedVersionSpec, ois []int64, selection ReadSelectionPolicy) ([]SelectedVersion, LoadStats, error) {
	if len(ois) == 0 {
		return nil, LoadStats{}, nil
	}
	if selection != SelectLatest && selection != SelectApprovedStrict {
		return nil, LoadStats{}, fmt.Errorf("unsupported selected-version policy %q", selection)
	}
	policy := selectedVersionPolicyForTable(spec.Table)
	ids := make([]int64, 0, len(ois))
	for _, oi := range ois {
		if policy.longIDs && (oi < math.MinInt32 || oi > math.MaxInt32) {
			continue
		}
		ids = append(ids, oi)
	}
	var result []SelectedVersion
	var stats LoadStats
	stride := model.referenceBatchSize()
	for start := 0; start < len(ids); start += stride {
		end := min(start+stride, len(ids))
		rows, statements, err := model.store.ReadVersionSelection(ctx, rowstore.VersionSelectionRead{Table: spec.Table, OIs: ids[start:end], Predicate: selection.approvalPredicate(spec.Table, spec.HasVersion, spec.HasStatus), HasVersion: spec.HasVersion, ExcludeNullVersion: spec.HasVersion && policy.excludeNullVersion, Transport: policy.transport})
		stats.Batches++
		stats.Statements += statements
		stats.RowsRead += len(rows)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			if policy.codec == selectionQueue {
				if err := InterpretOutputQueue(row).ValidateIdentity(); err != nil {
					return nil, stats, err
				}
			}
			if policy.codec != selectionApplication && policy.codec != selectionScalar && (row["OI"].IsNull() || (spec.HasVersion && row["VERSION"].IsNull())) {
				continue
			}
			oi, err := selectedVersionInteger(row, "OI", policy.codec)
			if err != nil {
				return nil, stats, err
			}
			item := SelectedVersion{OI: oi}
			if spec.HasVersion {
				version, err := selectedVersionInteger(row, "VERSION", policy.codec)
				if err != nil {
					return nil, stats, err
				}
				item.Version = &version
			}
			result = append(result, item)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func selectedVersionInteger(row rowstore.Row, column string, codec selectedVersionCodec) (int64, error) {
	text := scalarReadText(row[column])
	if codec == selectionScalar {
		value, _ := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		return value, nil
	}
	if codec == selectionApplication && row[column].IsNull() {
		return 0, fmt.Errorf("application header requires a non-NULL %s", column)
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil && codec == selectionApplication {
		return 0, fmt.Errorf("application header %s: %w", column, err)
	}
	return value, err
}

func (model *Model) VersionNameCandidates(ctx context.Context, table string, names []string) ([]int64, LoadStats, error) {
	if len(names) == 0 {
		return nil, LoadStats{}, nil
	}
	result, statements, err := model.store.ReadVersionNameCandidates(ctx, table, names)
	return result, LoadStats{Batches: 1, RowsRead: len(result), RowsReturned: len(result), Statements: statements}, err
}
