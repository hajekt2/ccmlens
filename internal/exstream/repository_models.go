package exstream

type RepositoryInspection struct {
	Driver                     string              `json:"driver"`
	Schema                     string              `json:"schema,omitempty"`
	RepositoryVersion          string              `json:"repository_version,omitempty"`
	SupportedRepositoryVersion string              `json:"supported_repository_version"`
	VersionStatus              string              `json:"version_status"`
	VersionWarning             string              `json:"version_warning,omitempty"`
	CoreTables                 []TableProfile      `json:"core_tables"`
	Versions                   []RepositoryVersion `json:"versions,omitempty"`
	SystemRows                 int                 `json:"system_rows"`
	Findings                   []string            `json:"findings,omitempty"`
}

// RepositoryVersionStatus describes whether the repository reports the schema
// version the CLI currently targets. It is advisory: commands continue to run
// for other or unknown versions.
type RepositoryVersionStatus struct {
	RepositoryVersion          string `json:"repository_version,omitempty"`
	SupportedRepositoryVersion string `json:"supported_repository_version"`
	Status                     string `json:"status"`
	Warning                    string `json:"warning,omitempty"`
}

// RepositoryCompatibility reports observed schema differences against the
// repository version currently covered by the CLI. Differences are advisory
// when the observed version is not supported.
type RepositoryCompatibility struct {
	Driver                     string                       `json:"driver"`
	RepositoryVersion          string                       `json:"repository_version,omitempty"`
	SupportedRepositoryVersion string                       `json:"supported_repository_version"`
	VersionStatus              string                       `json:"version_status"`
	Assessment                 string                       `json:"assessment"`
	Advisory                   string                       `json:"advisory,omitempty"`
	MissingRegisteredTables    []CompatibilityTableFinding  `json:"missing_registered_tables,omitempty"`
	MissingRequiredColumns     []CompatibilityColumnFinding `json:"missing_required_columns,omitempty"`
	UnexpectedPopulatedTables  []SchemaRegistryTableProfile `json:"unexpected_populated_tables,omitempty"`
	ClassifiedBoundaries       []SchemaRegistryTableProfile `json:"classified_boundaries,omitempty"`
}

type CompatibilityTableFinding struct {
	Group string `json:"group"`
	Kind  string `json:"kind"`
	Table string `json:"table"`
}

type CompatibilityColumnFinding struct {
	Table  string `json:"table"`
	Column string `json:"column"`
}

type TableProfile struct {
	Name    string `json:"name"`
	Exists  bool   `json:"exists"`
	Rows    int64  `json:"rows"`
	Columns int    `json:"columns"`
}

type RepositoryCoverage struct {
	Driver         string                  `json:"driver"`
	ObjectTables   []CoverageTableProfile  `json:"object_tables"`
	RelationTables []CoverageTableProfile  `json:"relation_tables"`
	ComponentTypes []ComponentTypeCoverage `json:"component_types,omitempty"`
	Findings       []string                `json:"findings,omitempty"`
}

// SchemaRegistryReconciliation compares populated physical tables with the
// object and relation tables registered by Coverage.
type SchemaRegistryReconciliation struct {
	Driver                    string                       `json:"driver"`
	PopulatedTables           []SchemaRegistryTableProfile `json:"populated_tables"`
	RegisteredPopulatedTables int                          `json:"registered_populated_tables"`
	UnregisteredTables        []SchemaRegistryTableProfile `json:"unregistered_tables,omitempty"`
}

type SchemaRegistryTableProfile struct {
	Table          string `json:"table"`
	Rows           int64  `json:"rows"`
	Columns        int    `json:"columns"`
	RegistryGroup  string `json:"registry_group,omitempty"`
	RegistryKind   string `json:"registry_kind,omitempty"`
	Classification string `json:"classification"`
	Rationale      string `json:"rationale,omitempty"`
}

type ContentPayloadInventory struct {
	Driver string                  `json:"driver"`
	Tables []ContentPayloadProfile `json:"tables"`
}

type ContentPayloadProfile struct {
	Table            string `json:"table"`
	Exists           bool   `json:"exists"`
	Rows             int64  `json:"rows"`
	ContentRows      int64  `json:"content_rows"`
	EmptyContentRows int64  `json:"empty_content_rows,omitempty"`
	TotalBytes       int64  `json:"total_bytes,omitempty"`
	MaxBytes         int64  `json:"max_bytes,omitempty"`
}

type CoverageTableProfile struct {
	Kind       string                    `json:"kind"`
	Table      string                    `json:"table"`
	Exists     bool                      `json:"exists"`
	Rows       int64                     `json:"rows"`
	Columns    int                       `json:"columns"`
	Population string                    `json:"population"`
	Evidence   *RelationCoverageEvidence `json:"evidence,omitempty"`
}

type ComponentTypeCoverage struct {
	Code  string `json:"code"`
	Label string `json:"label,omitempty"`
	Rows  int64  `json:"rows"`
}

type RepositoryVersion struct {
	Columns map[string]string `json:"columns"`
}
