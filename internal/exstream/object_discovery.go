package exstream

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ObjectDiscoverySpec is catalog-backed registry metadata for a user-facing family.
type ObjectDiscoverySpec struct {
	Kind, Table, NameColumn string
	HasVersion, HasStatus   bool
	Predicate, Exclude      rowstore.Predicate
	// AntiJoin names the stored rows that must not name the object, which is
	// how a caller asks for the rows nothing places or references.
	AntiJoin []rowstore.AntiJoin
	// Where belongs only to the metadata preview, not read discovery.
	Where string
}

const MaxObjectDiscoveryLimit = designmodel.MaxObjectDiscoveryLimit

// UnknownLifecycleLabel distinguishes an unrecorded code from zero or a family
// without that lifecycle column.
const UnknownLifecycleLabel = "unknown"

// ObjectSummary is the stable, lightweight discovery identity. Numeric lifecycle
// members are absent when the repository does not record a readable integer.
type ObjectSummary struct {
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	OI              int64  `json:"oi"`
	Version         *int64 `json:"-"`
	DisplayVersion  string `json:"-"`
	Status          *int64 `json:"-"`
	StatusLabel     string `json:"-"`
	DescribeCommand string `json:"describe_command"`
	HasVersion      bool   `json:"-"`
	// HasStatus says this entry states a lifecycle answer: the family stores the
	// code, or the folder link proves the row was deleted and no code exists.
	HasStatus bool `json:"-"`
}

func (item ObjectSummary) DiscoveryOrderLess(other ObjectSummary) bool {
	if item.Kind != other.Kind {
		return item.Kind < other.Kind
	}
	return item.OI < other.OI
}

// objectSummaryJSON is the published shape, shared by marshalling and schema
// generation. Labels are present exactly when the family has the column; numeric
// members are present exactly when the row records an integer.
type objectSummaryJSON struct {
	Kind            string  `json:"kind"`
	Name            string  `json:"name"`
	OI              int64   `json:"oi"`
	Version         *int64  `json:"version,omitempty"`
	DisplayVersion  *string `json:"display_version,omitempty"`
	Status          *int64  `json:"status,omitempty"`
	StatusLabel     *string `json:"status_label,omitempty"`
	DescribeCommand string  `json:"describe_command"`
}

func (item ObjectSummary) JSONSchemaShape() any { return objectSummaryJSON{} }

func (item ObjectSummary) MarshalJSON() ([]byte, error) {
	result := objectSummaryJSON{Kind: item.Kind, Name: item.Name, OI: item.OI, DescribeCommand: item.DescribeCommand}
	if item.HasVersion {
		result.Version = item.Version
		result.DisplayVersion = &item.DisplayVersion
	}
	if item.HasStatus {
		result.Status = item.Status
		result.StatusLabel = &item.StatusLabel
	}
	return json.Marshal(result)
}

// DiscoverObjects renders only model-projected identities; lifecycle labels and
// the published JSON are view concerns.
func DiscoverObjects(ctx context.Context, model *designmodel.Model, spec ObjectDiscoverySpec, term, mode string, limit int) ([]ObjectSummary, designmodel.LoadStats, error) {
	identities, stats, err := model.DiscoverObjects(ctx, spec.stored(), term, designmodel.VersionMode(mode), limit)
	if err != nil {
		return nil, stats, err
	}
	return objectSummaries(spec, identities), stats, nil
}

// DiscoverObjectsByExactName lists the objects whose name equals a caller's name,
// case-folded, which is how a describe request names one object without depending on
// how many other names contain it.
func DiscoverObjectsByExactName(ctx context.Context, model *designmodel.Model, spec ObjectDiscoverySpec, name, mode string, limit int) ([]ObjectSummary, designmodel.LoadStats, error) {
	identities, stats, err := model.DiscoverObjectsByExactName(ctx, spec.stored(), name, designmodel.VersionMode(mode), limit)
	if err != nil {
		return nil, stats, err
	}
	return objectSummaries(spec, identities), stats, nil
}

// stored states the discovery identity the model reads. AntiJoin and Where are
// set only by the callers that need them, so one projection serves both a plain
// listing and the unused filter.
func (spec ObjectDiscoverySpec) stored() designmodel.ObjectDiscoverySpec {
	return designmodel.ObjectDiscoverySpec{Kind: spec.Kind, Table: spec.Table, NameColumn: spec.NameColumn, HasVersion: spec.HasVersion, HasStatus: spec.HasStatus, Predicate: spec.Predicate, Exclude: spec.Exclude, AntiJoin: spec.AntiJoin}
}

func objectSummaries(spec ObjectDiscoverySpec, identities []designmodel.ObjectIdentity) []ObjectSummary {
	items := make([]ObjectSummary, 0, len(identities))
	for _, identity := range identities {
		item := ObjectSummary{Kind: spec.Kind, Name: identity.Name, OI: identity.OI, Version: identity.Version, Status: identity.Status, HasVersion: spec.HasVersion, HasStatus: spec.HasStatus, DescribeCommand: fmt.Sprintf("object describe --kind %s %d", spec.Kind, identity.OI)}
		if spec.Kind == "language" && identity.OI == 0 {
			item.DescribeCommand = "object describe --kind language --oi 0"
		}
		if spec.HasVersion {
			item.DisplayVersion = UnknownLifecycleLabel
			if item.Version != nil {
				item.DisplayVersion = displayVersion(*item.Version)
			}
		}
		// A repository can hold a lifecycle code its family's label set does not name, and the
		// listing read that column because the repository proved it stores it. Such a row
		// answers from its code, under the same label any statused row publishes.
		if identity.Status != nil {
			item.HasStatus = true
		}
		if item.HasStatus {
			item.StatusLabel = UnknownLifecycleLabel
			if item.Status != nil {
				item.StatusLabel = VersionStatusLabel(*item.Status)
			}
		}
		// A table that stores no lifecycle code answers the Trashcan question from
		// the folder link the listing already read, through settledRowStatus. A row
		// in the Trashcan publishes the deleted label with no numeric code, the
		// shape a row with no stored code publishes; a row in an ordinary folder
		// states nothing.
		if identity.Folder != nil {
			if _, label, settled := settledRowStatus(spec.Table, map[string]string{"FOLDER_OI": strconv.FormatInt(*identity.Folder, 10)}); settled {
				item.HasStatus, item.StatusLabel = true, label
			}
		}
		items = append(items, item)
	}
	return items
}

// SearchVariables returns at most limit distinct variables and marks whether a
// further page exists. One identity beyond the page is read so has_more is
// observed rather than inferred from a full page, the rule object search and
// object list already follow, and the page is cut here rather than by a SQL
// OFFSET because Access has none.
func SearchVariables(ctx context.Context, model *designmodel.Model, queryText, mode string, limit int) (VariableSearchResult, designmodel.LoadStats, error) {
	// The adapter reserves the largest int as its unbounded row count, so the
	// identity beyond the page exists for every limit this read can answer.
	probe := limit
	if probe < math.MaxInt {
		probe++
	}
	identities, stats, err := model.SearchVariableIdentities(ctx, queryText, designmodel.VersionMode(mode), probe)
	if err != nil {
		return VariableSearchResult{}, stats, err
	}
	hasMore := len(identities) > limit
	if hasMore {
		identities = identities[:limit]
	}
	result := VariableSearchResult{Query: queryText, Mode: mode, HasMore: hasMore}
	for _, identity := range identities {
		result.Matches = append(result.Matches, ObjectRef{OI: identity.OI, Version: *identity.Version, Name: identity.Name, Role: "variable", Status: *identity.Status, StatusLabel: VersionStatusLabel(*identity.Status), DisplayVersion: displayVersion(*identity.Version)})
	}
	return result, stats, nil
}
