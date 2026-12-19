package exstream

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// SupportedRepositorySchemaVersion is the EVERSION.CVERSION value for the
// repository schema currently supported by the CLI.
const SupportedRepositorySchemaVersion = "1606070"

// Repository schema verdicts reported by RepositoryVersionStatus.
const (
	// RepositoryVersionSupported means EVERSION.CVERSION is the version the
	// CLI supports.
	RepositoryVersionSupported = "supported"
	// RepositoryVersionUnsupported means EVERSION.CVERSION was read and is a
	// different version. Commands still run; their output may contain
	// incompatibilities.
	RepositoryVersionUnsupported = "unsupported"
	// RepositoryVersionUnknown means EVERSION.CVERSION could not be read at
	// all, so no verdict is available.
	RepositoryVersionUnknown = "unknown"
)

type Store struct {
	client    storeClient
	dialect   Dialect
	cache     *storeCache
	readModel *designmodel.Model
	// mode is the version-selection mode reference resolution answers in.
	// Empty means latest, which is what a command that never states a mode
	// asks for.
	mode string
	// scanMemo bounds a closure walk to the owners it has not read yet. It is
	// nil outside that walk, so a caller that consumes one reader's references
	// directly is always answered.
	scanMemo *contentTreeScanMemo
	// decodeCache is the CONTENT rows this store has decoded, when a caller
	// shares one across several snapshots. Nil decodes each snapshot on its own.
	decodeCache *ContentDecodeCache
}

// contentTreeScanMemo records the owner histories a growing closure has already
// asked a batched reader for.
type contentTreeScanMemo struct {
	scans map[string]map[string]bool
}

// withContentTreeScanMemo gives the walk a memo, or keeps the one it holds.
//
// A walk that reads an owner set twice - because a pass reached owners the first
// read did not, and their relations are read by the same lookups - must not pay
// twice for the owners both reads carry. Keeping the memo makes the second read
// ask only about the owners the first one had not seen.
func (s Store) withContentTreeScanMemo() Store {
	if s.scanMemo == nil {
		s.scanMemo = &contentTreeScanMemo{scans: map[string]map[string]bool{}}
	}
	return s
}

// ModeApproved is the version-selection mode that admits approved versions
// only. It is the word the CLI's --mode flag uses, kept here because the store
// resolves references by it.
const ModeApproved = "approved"

// WithReadModel shares the catalog-backed read primitives with the views that
// keep their own domain queries.
func (s Store) WithReadModel(model *designmodel.Model) Store {
	s.readModel = model
	return s
}

// WithMode returns a copy resolving references in the given mode. The shared
// cache is keyed by mode, so a diff can read both modes without mixing them.
func (s Store) WithMode(mode string) Store {
	s.mode = strings.ToLower(strings.TrimSpace(mode))
	return s
}

// WithContentDecodeCache returns a copy whose snapshots decode through the given
// cache, so that two snapshots of one store decode each CONTENT row version once
// instead of once each. The cache is keyed by the row identity the content walk
// uses, version included, so it answers for any number of snapshots of this
// store; it must not be shared between two stores, whose object ids name
// different payloads.
func (s Store) WithContentDecodeCache(cache *ContentDecodeCache) Store {
	s.decodeCache = cache
	return s
}

// approvedOnly reports whether reference resolution must refuse a version that
// is not approved.
func (s Store) approvedOnly() bool { return s.mode == ModeApproved }

type storeCache struct {
	folders                       map[int64]FolderInfo
	foldersLoaded                 bool
	foldersErr                    error
	componentContentVariables     map[int64][]ComponentFinding
	componentContentFunctions     map[int64]map[int64][]ComponentFinding
	componentContentRules         map[int64]map[int64][]ComponentFinding
	componentContentFields        map[int64]map[int64][]ComponentFinding
	componentContentMessages      map[int64]map[int64][]ComponentFinding
	componentContentHyperlinks    map[int64]map[int64][]ComponentFinding
	componentContentInternalRoles map[int64]map[int64][]ComponentFinding
	componentVariableUses         map[int64]ComponentFinding
	componentRefs                 map[string][]ComponentRef
	latestComponentVersions       map[string]int64
	nameByOI                      map[string]string
	layoutFrames                  map[string][]LayoutFrame
	documentHeaders               map[string]DocumentVersion
	documentPagePlacements        map[string][]DocumentPage
	documentSectionPlacements     map[string][]sectionChildRef
	sectionTargets                map[string]documentSectionTarget
	pageTargets                   map[string]documentPageTarget
	paragraphTargets              map[string]sectionParagraphTarget
	sectionChildRefs              map[string][]sectionChildRef
	sectionParagraphs             map[string][]SectionParagraph
	latestVersions                map[string]int64
	componentLookupFindings       map[string]ComponentFinding
	libraryRules                  map[int64]libraryRuleLookup
	componentFindings             map[string][]ComponentFinding
	objectRefs                    map[string]ObjectRef
	*database.PhysicalSchema
	relationTableHasRows map[string]bool
	contentObjects       map[string]contentHierarchyObject
}

type libraryRuleLookup struct {
	item ComponentFinding
	text string
}

// storeClient keeps the Store's query path independent of whether it runs on
// a pooled client or a transaction. Schema metadata methods are needed by
// some readers.
type storeClient interface {
	QueryRows(context.Context, string, ...any) (*sql.Rows, error)
	Describe(context.Context, string) ([]database.ColumnInfo, error)
	Tables(context.Context) ([]database.TableInfo, error)
}

func NewStore(client *database.Client, schema string) Store {
	return NewQueryStore(client, NewDialect(client.Driver(), client.Dialect(), schema))
}

// NewQueryStore creates a reader with a fresh cache over the supplied query connection.
// The caller owns the connection and its metadata-discovery policy.
func NewQueryStore(client QueryClient, dialect Dialect) Store {
	return Store{client: client, dialect: dialect, cache: &storeCache{PhysicalSchema: database.NewPhysicalSchema(client, dialect)}}
}

func (s Store) physicalSchema() *database.PhysicalSchema {
	if s.cache != nil && s.cache.PhysicalSchema != nil {
		return s.cache.PhysicalSchema
	}
	schema := database.NewPhysicalSchema(s.client, s.dialect)
	if s.cache != nil {
		s.cache.PhysicalSchema = schema
	}
	return schema
}

// QueryClient supplies row queries and read-only schema discovery.
type QueryClient = storeClient

// TableColumns returns the cached physical column names used by projections.
func (s Store) TableColumns(ctx context.Context, table string) (map[string]bool, error) {
	return s.tableColumnSet(ctx, table)
}

// DocumentPreviewFields reads the existing scalar metadata projection.
func (s Store) DocumentPreviewFields(ctx context.Context, fields []string, oi, version int64) (map[string]any, error) {
	return s.documentPreviewFields(ctx, fields, oi, version)
}

// OutputQueuePreviewFields reads the existing scalar metadata projection.
func (s Store) OutputQueuePreviewFields(ctx context.Context, fields []string, oi, version int64) (map[string]any, error) {
	return s.outputQueuePreviewFields(ctx, fields, oi, version)
}

type projectionDatabaseError struct{ cause error }

func (e projectionDatabaseError) Error() string { return e.cause.Error() }
func (e projectionDatabaseError) Unwrap() error { return e.cause }

// ProjectionDatabaseError retains a database failure across presentation layers.
func ProjectionDatabaseError(err error) error {
	if err == nil {
		return nil
	}
	return projectionDatabaseError{cause: err}
}

func int64FromValue(v any) (int64, error) { return database.LegacyIntegerValue(v) }

// RepositoryVersionStatus presents the model's EVERSION projection. The verdict
// remains advisory so reads from unsupported or unknown schemas continue.
func (s Store) RepositoryVersionStatus(ctx context.Context) (RepositoryVersionStatus, error) {
	result := RepositoryVersionStatus{SupportedRepositoryVersion: SupportedRepositorySchemaVersion, Status: RepositoryVersionUnknown}
	if s.readModel == nil {
		return result, fmt.Errorf("repository advisory requires the shared read model")
	}
	read, _, err := s.readModel.ReadRepositoryVersion(ctx)
	if err != nil {
		return result, err
	}
	var versions []RepositoryVersion
	for _, value := range read.Values {
		versions = append(versions, RepositoryVersion{Columns: map[string]string{"CVERSION": value}})
	}
	if read.HasRows && len(versions) == 0 {
		// Preserve row presence when CVERSION itself is physically absent.
		versions = append(versions, RepositoryVersion{})
	}
	return repositoryVersionStatus(read.TableAvailable, versions), nil
}

// repositoryVersionStatus is a CLI compatibility assessment, not a product
// refusal. Model-backed inventory and the shared advisory use the same view.
func repositoryVersionStatus(exists bool, versions []RepositoryVersion) RepositoryVersionStatus {
	result := RepositoryVersionStatus{SupportedRepositoryVersion: SupportedRepositorySchemaVersion, Status: RepositoryVersionUnknown}
	if !exists {
		result.Warning = "repository schema version could not be determined because EVERSION is unavailable; the repository may contain incompatibilities"
		return result
	}
	if len(versions) == 0 {
		result.Warning = "repository schema version could not be determined because EVERSION has no rows; the repository may contain incompatibilities"
		return result
	}
	result.RepositoryVersion = newestRepositorySchemaVersion(versions)
	if result.RepositoryVersion == "" {
		result.Warning = "repository schema version could not be determined because EVERSION.CVERSION is unavailable; the repository may contain incompatibilities"
		return result
	}
	if result.RepositoryVersion == SupportedRepositorySchemaVersion {
		result.Status = RepositoryVersionSupported
		return result
	}
	result.Status = RepositoryVersionUnsupported
	result.Warning = fmt.Sprintf("repository schema version %s is not the supported version %s; commands will continue, but the repository may contain incompatibilities", result.RepositoryVersion, SupportedRepositorySchemaVersion)
	return result
}

// newestRepositorySchemaVersion picks the CVERSION the verdict is taken
// against. CVERSION is the table's primary key, so a repository carrying upgrade
// history can hold several. Reading every row and taking the highest keeps the
// verdict deterministic instead of reporting whichever row the driver happened
// to return first, and names the newest schema the database has been brought
// to. A value that is not a number parses as zero and is separated from its
// ties lexically, so an unexpected column type still produces a stable answer
// rather than one that depends on map iteration order.
func newestRepositorySchemaVersion(versions []RepositoryVersion) string {
	values := make([]string, 0, len(versions))
	for _, version := range versions {
		for column, value := range version.Columns {
			if !strings.EqualFold(column, "CVERSION") {
				continue
			}
			if value = strings.TrimSpace(value); value != "" {
				values = append(values, value)
			}
			break
		}
	}
	if len(values) == 0 {
		return ""
	}
	sort.Slice(values, func(i, j int) bool {
		left, right := parseInt(values[i]), parseInt(values[j])
		if left != right {
			return left < right
		}
		return values[i] < values[j]
	})
	return values[len(values)-1]
}
