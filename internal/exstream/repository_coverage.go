package exstream

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Inspect formats the model's physical repository evidence. Its assessment is
// advisory; unknown columns and sparse schemas remain visible, not refused.
func (s Store) Inspect(ctx context.Context, model *designmodel.Model) (RepositoryInspection, designmodel.RepositoryReadStats, error) {
	result := RepositoryInspection{Driver: s.dialect.Driver(), SupportedRepositoryVersion: SupportedRepositorySchemaVersion}
	inventory, stats, err := model.InspectRepository(ctx)
	if err != nil {
		return result, stats, err
	}
	versionStatus := repositoryVersionStatus(inventory.VersionTableExists, physicalRepositoryVersions(inventory.VersionRows))
	result.RepositoryVersion = versionStatus.RepositoryVersion
	result.VersionStatus = versionStatus.Status
	result.VersionWarning = versionStatus.Warning
	for _, table := range inventory.CoreTables {
		result.CoreTables = append(result.CoreTables, TableProfile{Name: table.Name, Exists: table.Exists, Rows: table.Rows, Columns: len(table.Columns)})
		if !table.Exists {
			result.Findings = append(result.Findings, "missing core table: "+table.Name)
		}
	}
	result.SystemRows = int(inventory.SystemRows)
	result.Versions = physicalRepositoryVersions(inventory.VersionSamples)
	return result, stats, nil
}

func physicalRepositoryVersions(rows []rowstore.PhysicalRow) []RepositoryVersion {
	var result []RepositoryVersion
	for _, row := range rows {
		version := RepositoryVersion{Columns: make(map[string]string, len(row))}
		for column, value := range row {
			version.Columns[column] = valueString(value)
		}
		result = append(result, version)
	}
	return result
}

// Compatibility compares the observed repository with the registered model.
// Column checks deliberately cover only columns required by the CLI's core
// extraction surfaces; they are not a reconstruction of the proprietary
// repository schema.
func (s Store) Compatibility(ctx context.Context) (RepositoryCompatibility, error) {
	version, err := s.RepositoryVersionStatus(ctx)
	if err != nil {
		return RepositoryCompatibility{}, err
	}
	result := RepositoryCompatibility{
		Driver:                     s.dialect.Driver(),
		RepositoryVersion:          version.RepositoryVersion,
		SupportedRepositoryVersion: version.SupportedRepositoryVersion,
		VersionStatus:              version.Status,
		Assessment:                 "compatible",
	}
	if version.Status != "supported" {
		result.Assessment = "advisory"
		result.Advisory = "schema differences are advisory because this repository version is not covered by the CLI"
	}

	coverage, err := s.Coverage(ctx)
	if err != nil {
		return result, err
	}
	for _, item := range coverage.ObjectTables {
		if !item.Exists {
			result.MissingRegisteredTables = append(result.MissingRegisteredTables, CompatibilityTableFinding{Group: "object", Kind: item.Kind, Table: item.Table})
		}
	}
	for _, item := range coverage.RelationTables {
		if !item.Exists {
			result.MissingRegisteredTables = append(result.MissingRegisteredTables, CompatibilityTableFinding{Group: "relation", Kind: item.Kind, Table: item.Table})
		}
	}
	tables := make([]string, 0, len(requiredCompatibilityColumns))
	for table := range requiredCompatibilityColumns {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		columns := requiredCompatibilityColumns[table]
		exists, err := s.tableExists(ctx, table)
		if err != nil {
			return result, err
		}
		if !exists {
			continue
		}
		for _, column := range columns {
			hasColumn, err := s.tableHasColumn(ctx, table, column)
			if err != nil {
				return result, err
			}
			if !hasColumn {
				result.MissingRequiredColumns = append(result.MissingRequiredColumns, CompatibilityColumnFinding{Table: table, Column: column})
			}
		}
	}

	reconciliation, err := s.ReconcileSchemaRegistry(ctx)
	if err != nil {
		return result, err
	}
	for _, item := range reconciliation.UnregisteredTables {
		if item.Classification == "unclassified" {
			result.UnexpectedPopulatedTables = append(result.UnexpectedPopulatedTables, item)
		} else {
			result.ClassifiedBoundaries = append(result.ClassifiedBoundaries, item)
		}
	}
	if version.Status == "supported" && (len(result.MissingRegisteredTables) > 0 || len(result.MissingRequiredColumns) > 0 || len(result.UnexpectedPopulatedTables) > 0) {
		result.Assessment = "differences-found"
	}
	return result, nil
}

// requiredCompatibilityColumns is limited to the columns on which the core
// hierarchy and version checks depend. Broader registered-table presence is
// checked separately through Coverage.
var requiredCompatibilityColumns = map[string][]string{
	"EVERSION":        {"CVERSION"},
	"APPLICATION":     {"OI", "VERSION", "NAME"},
	"DOCUMENT":        {"OI", "VERSION", "NAME"},
	"MESSAGE":         {"OI", "VERSION", "NAME"},
	"SECTION":         {"OI", "VERSION", "NAME"},
	"COMPONENT":       {"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "COMPTYPE"},
	"EX_DATAFILE":     {"OI", "VERSION", "NAME"},
	"E_VARIABLE":      {"OI", "VERSION", "NAME"},
	"OUTPUT_QUEUE":    {"OI", "VERSION", "NAME"},
	"OUTDEV":          {"OI", "VERSION", "NAME"},
	"APPL_X_DOCUMENT": {"OWNER_OI", "OWNER_VERSION"},
	"APPL_X_QUEUE":    {"OWNER_OI", "OWNER_VERSION"},
	"APPL_X_DATAFILE": {"OWNER_OI", "OWNER_VERSION"},
	"APPL_X_VARIABLE": {"OWNER_OI", "OWNER_VERSION"},
}

// Reader coverage consumes catalog storage identities in their original order.
func registeredRelationTables() []struct{ kind, table string } {
	result := make([]struct{ kind, table string }, 0)
	for _, item := range catalog.RelationDescriptors() {
		result = append(result, struct{ kind, table string }{item.Kind, item.Table})
	}
	return result
}

func (s Store) Coverage(ctx context.Context) (RepositoryCoverage, error) {
	result, _, err := s.coverage(ctx)
	return result, err
}

func (s Store) coverage(ctx context.Context) (RepositoryCoverage, designmodel.RepositoryReadStats, error) {
	result := RepositoryCoverage{Driver: s.dialect.Driver()}
	if s.readModel == nil {
		return result, designmodel.RepositoryReadStats{}, fmt.Errorf("repository coverage requires a shared read model")
	}
	relations := registeredRelationTables()
	names := make([]string, 0, len(objectKindManifest)+len(relations))
	for _, item := range objectKindManifest {
		names = append(names, item.Table)
	}
	for _, item := range relations {
		names = append(names, item.table)
	}
	inventory, stats, err := s.readModel.ReadRepositoryCoverage(ctx, names)
	if err != nil {
		return result, stats, err
	}
	for index, item := range objectKindManifest {
		profile := coverageTableProfile(item.Kind, inventory.Tables[index])
		result.ObjectTables = append(result.ObjectTables, profile)
		if profile.Exists && profile.Rows == 0 {
			result.Findings = append(result.Findings, item.Kind+" table is empty: "+item.Table)
		}
	}
	manifest := RelationCoverageManifest()
	for index, item := range relations {
		profile := coverageTableProfile(item.kind, inventory.Tables[len(objectKindManifest)+index])
		if evidence, ok := manifest[item.kind]; ok {
			profile.Evidence = &evidence
		}
		result.RelationTables = append(result.RelationTables, profile)
		if profile.Exists && profile.Rows == 0 {
			result.Findings = append(result.Findings, item.kind+" relation table is empty: "+item.table)
		}
	}
	for _, group := range inventory.ComponentTypes {
		code := strings.TrimSpace(group.Value.ReadText())
		result.ComponentTypes = append(result.ComponentTypes, ComponentTypeCoverage{Code: code, Label: componentTypeLabel(code), Rows: group.Rows})
	}
	return result, stats, nil
}

type unregisteredTableClassification struct {
	classification string
	rationale      string
}

var unregisteredTableClassifications = map[string]unregisteredTableClassification{
	"ACTIVEUSERS":        {"administration", "active Design client session state"},
	"EVENT_LOG":          {"administration", "repository event/audit log"},
	"FOLDERACCESS":       {"administration", "folder access-control assignments"},
	"APPL_X_FOLDER":      {"authoring-support", "application-owned folder references"},
	"EAM_GROUP_X_FOLDER": {"administration", "repository-qualified group folder references"},
	"PKG_PROFILE":        {"authoring-support", "packaging profile and folder selection"},
	"PKG_PROF_OBJECTS":   {"authoring-support", "packaging object and folder selection"},
	"GROUPTBL":           {"administration", "user group definitions"},
	"GROUP_X_GROUP":      {"administration", "nested user group membership"},
	"GROUP_X_USER":       {"administration", "user group membership"},
	"USERTBL":            {"administration", "repository user accounts"},
	"EVERSION":           {"system", "repository version metadata"},
	"SYSTEMTBL":          {"system", "repository system metadata"},
	"TABLECONTROL":       {"system", "repository table/control metadata"},
	"BASE_ENCODE_ALIAS":  {"encoding-language", "base encoding aliases"},
	"FONTMAP":            {"encoding-language", "font mapping support"},
	"U_LANGUAGE_SCRIPT":  {"encoding-language", "language script definitions"},
	"ULSCRIPT_X_LSCRIPT": {"encoding-language", "user-language to script mapping"},
	"EMPOWER_SETTINGS":   {"authoring-state", "Empower authoring settings"},
	"EMSET_EVENT":        {"authoring-state", "Empower settings event state"},
	"EMSET_X_LDTHM":      {"authoring-state", "Empower layout/theme settings"},
	"EMSET_X_STYLESHT":   {"authoring-state", "Empower stylesheet settings"},
	"LIVE_STYLE":         {"authoring-state", "Live authoring style state"},
	"LIVE_THEME":         {"authoring-state", "Live authoring theme state"},
	"INDICATOR":          {"authoring-support", "Design authoring indicator definitions"},
	"OBJECTLIST":         {"authoring-support", "Design object-list state"},
	"INTERACTIVE_ROLE":   {"authoring-support", "internal-role component reader targets and folder references"},
	"ORIGINAL_IMAGE":     {"asset-payload", "original image payloads"},
	"LIBCOMP_THUMBNAIL":  {"asset-payload", "library component thumbnail payloads"},
}

// isRepositoryBaseTable accepts the physical-table type each backend reports.
//
// SQLite and Access answer "table", SQL Server's INFORMATION_SCHEMA answers
// "BASE TABLE". Comparing only against "table" would drop every table on SQL
// Server, so the reconciliation would report no populated tables at all - which
// would also remove the unregistered-table boundary check from `db
// compatibility`, because that check is built from this list. Views and system
// objects stay out.
func isRepositoryBaseTable(tableType string) bool {
	switch strings.ToUpper(strings.TrimSpace(tableType)) {
	case "TABLE", "BASE TABLE":
		return true
	default:
		return false
	}
}

// ReconcileSchemaRegistry inventories every populated physical table and
// identifies whether it is registered by Coverage. Unregistered tables must be
// explicitly classified so the relational-model boundary is auditable.
func (s Store) ReconcileSchemaRegistry(ctx context.Context) (SchemaRegistryReconciliation, error) {
	result := SchemaRegistryReconciliation{Driver: s.dialect.Driver()}
	coverage, err := s.Coverage(ctx)
	if err != nil {
		return result, err
	}
	registered := make(map[string]SchemaRegistryTableProfile, len(coverage.ObjectTables)+len(coverage.RelationTables))
	for _, item := range coverage.ObjectTables {
		registered[strings.ToUpper(item.Table)] = SchemaRegistryTableProfile{RegistryGroup: "object", RegistryKind: item.Kind}
	}
	for _, item := range coverage.RelationTables {
		registered[strings.ToUpper(item.Table)] = SchemaRegistryTableProfile{RegistryGroup: "relation", RegistryKind: item.Kind}
	}

	tables, err := s.client.Tables(ctx)
	if err != nil {
		return result, err
	}
	for _, table := range tables {
		if !isRepositoryBaseTable(table.Type) {
			continue
		}
		profile, err := s.existingTableProfile(ctx, table.Name)
		if err != nil {
			return result, err
		}
		if !profile.Exists || profile.Rows == 0 {
			continue
		}
		item := SchemaRegistryTableProfile{Table: profile.Name, Rows: profile.Rows, Columns: profile.Columns}
		if registration, found := registered[strings.ToUpper(profile.Name)]; found {
			item.RegistryGroup = registration.RegistryGroup
			item.RegistryKind = registration.RegistryKind
			item.Classification = "registered"
			result.RegisteredPopulatedTables++
		} else if classification, found := unregisteredTableClassifications[strings.ToUpper(profile.Name)]; found {
			item.Classification = classification.classification
			item.Rationale = classification.rationale
			result.UnregisteredTables = append(result.UnregisteredTables, item)
		} else {
			item.Classification = "unclassified"
			result.UnregisteredTables = append(result.UnregisteredTables, item)
		}
		result.PopulatedTables = append(result.PopulatedTables, item)
	}
	return result, nil
}

func (s Store) ContentPayloadInventory(ctx context.Context) (ContentPayloadInventory, error) {
	result := ContentPayloadInventory{
		Driver: s.dialect.Driver(),
	}
	for _, table := range []string{"COMPONENT", "MESSAGE", "SECTION", "LIBRARYCOMPONENT"} {
		profile, err := s.contentPayloadProfile(ctx, table)
		if err != nil {
			return result, err
		}
		result.Tables = append(result.Tables, profile)
	}
	return result, nil
}

func coverageTableProfile(kind string, table designmodel.RepositoryTable) CoverageTableProfile {
	population := "populated"
	if !table.Exists {
		population = "schema-absent"
	} else if table.Rows == 0 {
		population = "sample-needed"
	}
	return CoverageTableProfile{
		Kind:       kind,
		Table:      table.Name,
		Exists:     table.Exists,
		Rows:       table.Rows,
		Columns:    len(table.Columns),
		Population: population,
	}
}

func (s Store) contentPayloadProfile(ctx context.Context, table string) (ContentPayloadProfile, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return ContentPayloadProfile{Table: table, Exists: exists}, err
	}
	hasContent, err := s.tableHasColumn(ctx, table, "CONTENT")
	if err != nil || !hasContent {
		return ContentPayloadProfile{Table: table, Exists: true}, err
	}
	rows, err := s.readModel.PayloadProfile(ctx, table)
	if err != nil {
		return ContentPayloadProfile{}, err
	}
	profile := ContentPayloadProfile{Table: table, Exists: true}
	if len(rows) != 0 {
		row := rows[0]
		profile.Rows = parseInt(row.Text("rows"))
		profile.ContentRows = parseInt(row.Text("content_rows"))
		profile.EmptyContentRows = parseInt(row.Text("empty_content_rows"))
		profile.TotalBytes = parseInt(row.Text("total_bytes"))
		profile.MaxBytes = parseInt(row.Text("max_bytes"))
	}
	return profile, nil
}
