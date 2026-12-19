// Package catalog contains the generated Access design-repository schema used
// by the design model and row stores.
package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

const CatalogSchemaVersion = 1

// SourceRepositoryVersion is the EVERSION.CVERSION of the repository version
// that the schema catalog describes.
const SourceRepositoryVersion int32 = 1606070

const daoSourceSchemaVersion = 1

type TypeKind string

const (
	TypeUnknown  TypeKind = "unknown"
	TypeBool     TypeKind = "bool"
	TypeByte     TypeKind = "byte"
	TypeInt16    TypeKind = "int16"
	TypeInt32    TypeKind = "int32"
	TypeReal     TypeKind = "real"
	TypeDateTime TypeKind = "datetime"
	TypeText     TypeKind = "text"
	TypeMemo     TypeKind = "memo"
	TypeBlob     TypeKind = "blob"
)

type LogicalType struct {
	Kind   TypeKind `json:"kind"`
	Length int      `json:"length,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Column stores Access schema properties.
type Column struct {
	Name                  string      `json:"name"`
	Type                  LogicalType `json:"type"`
	AccessNullable        *bool       `json:"access_nullable"`
	AccessAllowZeroLength *bool       `json:"access_allow_zero_length,omitempty"`
	AccessDefaultValue    *string     `json:"access_default_value,omitempty"`
	SourceType            string      `json:"source_type"`
	DAOType               *int        `json:"dao_type,omitempty"`
	AccessSize            *int        `json:"access_size,omitempty"`
	Attributes            *int        `json:"attributes,omitempty"`
}

type Index struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

type Versioning string

const (
	Versioned         Versioning = "versioned"
	Versionless       Versioning = "versionless"
	VersioningUnknown Versioning = "unknown"
	NotAnObject       Versioning = "not_applicable"
)

type Table struct {
	Name        string     `json:"name"`
	Columns     []Column   `json:"columns"`
	PrimaryKey  []string   `json:"primary_key"`
	Indexes     []Index    `json:"indexes"`
	Versioning  Versioning `json:"versioning"`
	TableNumber *int       `json:"table_number"`
}

type Mapping struct {
	State  MappingState `json:"state"`
	Column string       `json:"column,omitempty"`
}

type MappingState string

const (
	MappingKnown   MappingState = "known"
	MappingUnknown MappingState = "unknown"
	MappingAbsent  MappingState = "absent"
)

type Relation struct {
	Kind                string  `json:"kind"`
	Table               string  `json:"table"`
	OwnerColumn         Mapping `json:"owner_column"`
	OwnerVersionColumn  Mapping `json:"owner_version_column"`
	RefColumn           Mapping `json:"ref_column"`
	OwnerTableNumberUse Mapping `json:"owner_table_number_use"`
}

type DatabaseRelationField struct {
	Name        string `json:"name"`
	ForeignName string `json:"foreign_name"`
}

type DatabaseRelation struct {
	Name         string                  `json:"name"`
	Table        string                  `json:"table"`
	ForeignTable string                  `json:"foreign_table"`
	Attributes   int                     `json:"attributes"`
	Fields       []DatabaseRelationField `json:"fields"`
}

type SourceInfo struct {
	Kind        string `json:"kind"`
	Profile     string `json:"profile,omitempty"`
	Tool        string `json:"tool,omitempty"`
	ToolVersion string `json:"tool_version,omitempty"`
	Backend     string `json:"backend,omitempty"`
}

// Current returns the embedded repository catalog. Its lookup methods return
// independent values, so callers cannot mutate the shared catalog.
func Current() *Catalog {
	currentOnce.Do(func() {
		parsed, err := ParseSource(sourceJSON)
		if err != nil {
			currentErr = fmt.Errorf("parse embedded schema catalog source: %w", err)
			return
		}
		if err := validateRepositoryCatalog(parsed); err != nil {
			currentErr = fmt.Errorf("validate embedded schema catalog source: %w", err)
			return
		}
		if parsed.Version() != generatedVersion {
			currentErr = fmt.Errorf("embedded schema catalog source is stale")
			return
		}
		currentCatalog = *parsed
	})
	if currentErr != nil {
		panic(currentErr)
	}
	return &currentCatalog
}

// Version returns the hash of the normalized catalog.
func (catalog *Catalog) Version() string { return catalog.catalogVersion }

// SchemaHash returns the hash of schema content. Callers compare it to detect
// schema changes.
func (catalog *Catalog) SchemaHash() string { return catalog.schemaHash }

// Tables returns independent copies of the catalog's tables.
func (catalog *Catalog) Tables() []Table {
	result := make([]Table, len(catalog.tables))
	for i, table := range catalog.tables {
		result[i] = cloneTable(table)
	}
	return result
}

// DatabaseRelations returns the Access referential-integrity declarations.
// They are separate from Relations, which records the repository's owner/ref semantics.
func (catalog *Catalog) DatabaseRelations() []DatabaseRelation {
	result := make([]DatabaseRelation, len(catalog.databaseRelations))
	for i, relation := range catalog.databaseRelations {
		result[i] = relation
		result[i].Fields = append([]DatabaseRelationField(nil), relation.Fields...)
	}
	return result
}

// Table returns an independent copy of the named table.
func (catalog *Catalog) Table(name string) (Table, bool) {
	index, ok := catalog.tableByName[name]
	if !ok {
		return Table{}, false
	}
	return cloneTable(catalog.tables[index]), true
}

// ColumnType returns the logical type the catalog declares for one column of a
// table, matched by the exact names the catalog stores. Unlike Table it reads
// the shared descriptor in place and copies only the type, so a caller that
// tests a column type per row does not pay for a deep copy of the table and its
// columns. The returned value is still a copy: callers cannot mutate the shared
// catalog through it. Use Table when the rest of the descriptor is needed.
func (catalog *Catalog) ColumnType(table, column string) (LogicalType, bool) {
	index, ok := catalog.tableByName[table]
	if !ok {
		return LogicalType{}, false
	}
	for _, stored := range catalog.tables[index].Columns {
		if stored.Name == column {
			return stored.Type, true
		}
	}
	return LogicalType{}, false
}

// Column returns an independent copy of the named column.
func (table *Table) Column(name string) (Column, bool) {
	if table == nil {
		return Column{}, false
	}
	for _, column := range table.Columns {
		if column.Name == name {
			return cloneColumn(column), true
		}
	}
	return Column{}, false
}

func cloneTable(table Table) Table {
	if table.TableNumber != nil {
		number := *table.TableNumber
		table.TableNumber = &number
	}
	table.PrimaryKey = append([]string(nil), table.PrimaryKey...)
	table.Columns = append([]Column(nil), table.Columns...)
	for i := range table.Columns {
		table.Columns[i] = cloneColumn(table.Columns[i])
	}
	table.Indexes = append([]Index(nil), table.Indexes...)
	for i := range table.Indexes {
		table.Indexes[i].Columns = append([]string(nil), table.Indexes[i].Columns...)
	}
	return table
}

func cloneColumn(column Column) Column {
	if column.AccessNullable != nil {
		nullable := *column.AccessNullable
		column.AccessNullable = &nullable
	}
	if column.AccessAllowZeroLength != nil {
		allowZeroLength := *column.AccessAllowZeroLength
		column.AccessAllowZeroLength = &allowZeroLength
	}
	if column.AccessDefaultValue != nil {
		defaultValue := *column.AccessDefaultValue
		column.AccessDefaultValue = &defaultValue
	}
	if column.DAOType != nil {
		value := *column.DAOType
		column.DAOType = &value
	}
	if column.AccessSize != nil {
		value := *column.AccessSize
		column.AccessSize = &value
	}
	if column.Attributes != nil {
		value := *column.Attributes
		column.Attributes = &value
	}
	return column
}

var (
	currentOnce    sync.Once
	currentCatalog Catalog
	currentErr     error
)

// ParseSource normalizes the catalog source JSON.
func ParseSource(data []byte) (*Catalog, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	result, err := parseDAOSource(data)
	if err != nil {
		return nil, err
	}
	if err := addCatalogRelations(result); err != nil {
		return nil, err
	}
	if err := validateCatalog(result); err != nil {
		return nil, err
	}
	if err := setCatalogVersion(result); err != nil {
		return nil, err
	}
	return result, nil
}

type daoTable struct {
	Name    string      `json:"name"`
	Columns []daoColumn `json:"columns"`
	Indexes []daoIndex  `json:"indexes"`
}

type daoColumn struct {
	Name            string          `json:"name"`
	Kind            string          `json:"kind"`
	DAOType         *int            `json:"dao_type"`
	Size            *int            `json:"size"`
	Required        *bool           `json:"required"`
	Attributes      *int            `json:"attributes"`
	AllowZeroLength json.RawMessage `json:"allow_zero_length"`
	DefaultValue    *string         `json:"default_value"`
}

type daoIndex struct {
	Name    string   `json:"name"`
	Primary bool     `json:"primary"`
	Unique  bool     `json:"unique"`
	Fields  []string `json:"fields"`
}

type daoRelation struct {
	Name         string             `json:"name"`
	Table        string             `json:"table"`
	ForeignTable string             `json:"foreign_table"`
	Attributes   int                `json:"attributes"`
	Fields       []daoRelationField `json:"fields"`
}

type daoRelationField struct {
	Name        string `json:"name"`
	ForeignName string `json:"foreign_name"`
}

func daoAllowZeroLength(raw json.RawMessage) (*bool, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("AllowZeroLength must be a boolean or null")
	}
	return &value, nil
}

func daoLogicalType(column daoColumn) (LogicalType, error) {
	var kind TypeKind
	switch column.Kind {
	case "bool":
		if *column.DAOType != 1 {
			return LogicalType{}, fmt.Errorf("kind %q disagrees with DAO type %d", column.Kind, *column.DAOType)
		}
		kind = TypeBool
	case "integer":
		switch *column.DAOType {
		case 2:
			kind = TypeByte
		case 3:
			kind = TypeInt16
		case 4:
			kind = TypeInt32
		case 5:
			return LogicalType{Kind: TypeUnknown, Reason: "DAO Currency (type 5) has no logical kind in the catalog"}, nil
		default:
			return LogicalType{Kind: TypeUnknown, Reason: fmt.Sprintf("unmapped DAO integer type %d", *column.DAOType)}, nil
		}
	case "real":
		if *column.DAOType != 6 && *column.DAOType != 7 {
			return LogicalType{}, fmt.Errorf("kind %q disagrees with DAO type %d", column.Kind, *column.DAOType)
		}
		kind = TypeReal
	case "calendar":
		if *column.DAOType != 8 {
			return LogicalType{}, fmt.Errorf("kind %q disagrees with DAO type %d", column.Kind, *column.DAOType)
		}
		kind = TypeDateTime
	case "binary":
		if *column.DAOType != 9 && *column.DAOType != 11 {
			return LogicalType{}, fmt.Errorf("kind %q disagrees with DAO type %d", column.Kind, *column.DAOType)
		}
		kind = TypeBlob
	case "text":
		if *column.DAOType == 12 {
			kind = TypeMemo
		} else if *column.DAOType == 10 {
			if *column.Size <= 0 {
				return LogicalType{Kind: TypeUnknown, Reason: fmt.Sprintf("DAO Text field has invalid size %d", *column.Size)}, nil
			}
			return LogicalType{Kind: TypeText, Length: *column.Size}, nil
		} else {
			return LogicalType{}, fmt.Errorf("kind %q has unsupported DAO type %d", column.Kind, *column.DAOType)
		}
	default:
		return LogicalType{Kind: TypeUnknown, Reason: fmt.Sprintf("unsupported DAO kind %q", column.Kind)}, nil
	}
	return LogicalType{Kind: kind}, nil
}

func finishCatalog(catalog *Catalog) (*Catalog, error) {
	sort.Slice(catalog.tables, func(i, j int) bool { return catalog.tables[i].Name < catalog.tables[j].Name })
	for i := range catalog.tables {
		table := &catalog.tables[i]
		if table.Columns == nil {
			table.Columns = []Column{}
		}
		if table.PrimaryKey == nil {
			table.PrimaryKey = []string{}
		}
		if table.Indexes == nil {
			table.Indexes = []Index{}
		}
		sort.Slice(table.Indexes, func(a, b int) bool { return table.Indexes[a].Name < table.Indexes[b].Name })
		table.Versioning = classifyVersioning(table.Name, table.PrimaryKey)
		if number, ok := tableNumbers[table.Name]; ok {
			value := number
			table.TableNumber = &value
		}
	}
	catalog.tableByName = make(map[string]int, len(catalog.tables))
	catalog.tableByNumber = make(map[int]int, len(tableNumbers))
	for i, table := range catalog.tables {
		catalog.tableByName[table.Name] = i
		if table.TableNumber != nil {
			catalog.tableByNumber[*table.TableNumber] = i
		}
		if number, ok := counterOnlyTables[table.Name]; ok {
			catalog.tableByNumber[number] = i
		}
	}
	sort.Slice(catalog.databaseRelations, func(i, j int) bool { return catalog.databaseRelations[i].Name < catalog.databaseRelations[j].Name })
	return catalog, nil
}

func classifyVersioning(table string, primaryKey []string) Versioning {
	if equalStrings(primaryKey, []string{"OI", "VERSION"}) {
		return Versioned
	}
	if equalStrings(primaryKey, []string{"OI"}) {
		if _, ok := versionlessTables[table]; ok {
			return Versionless
		}
		return VersioningUnknown
	}
	if contains(primaryKey, "OI") && contains(primaryKey, "VERSION") {
		return VersioningUnknown
	}
	return NotAnObject
}

func addCatalogRelations(catalog *Catalog) error {
	tables := make(map[string]Table, len(catalog.tables))
	for _, table := range catalog.tables {
		tables[table.Name] = table
	}
	for _, registered := range relationRegistry {
		table, ok := tables[registered.table]
		if !ok {
			continue
		}
		columns := make(map[string]struct{}, len(table.Columns))
		for _, column := range table.Columns {
			columns[column.Name] = struct{}{}
		}
		ownerColumn := mapColumn(columns, "OWNER_OI", false)
		if strings.HasPrefix(registered.table, "COMPONENT_X_") {
			// These derived indexes group on list OI, not nullable OWNER_OI.
			ownerColumn = Mapping{State: MappingUnknown}
		}
		catalog.relations = append(catalog.relations, Relation{
			Kind:                registered.kind,
			Table:               registered.table,
			OwnerColumn:         ownerColumn,
			OwnerVersionColumn:  mapColumn(columns, "OWNER_VERSION", true),
			RefColumn:           mapColumn(columns, "REF_OI", false),
			OwnerTableNumberUse: mapColumn(columns, "OWNER_TN", true),
		})
	}
	sort.Slice(catalog.relations, func(i, j int) bool { return catalog.relations[i].Table < catalog.relations[j].Table })
	return nil
}

func mapColumn(columns map[string]struct{}, name string, absenceIsKnown bool) Mapping {
	if _, ok := columns[name]; ok {
		return Mapping{State: MappingKnown, Column: name}
	}
	if absenceIsKnown {
		return Mapping{State: MappingAbsent}
	}
	return Mapping{State: MappingUnknown}
}

func validateCatalog(catalog *Catalog) error {
	tables := make(map[string]struct{}, len(catalog.tables))
	for _, table := range catalog.tables {
		if table.Name == "" {
			return fmt.Errorf("catalog contains a table with no name")
		}
		if _, exists := tables[table.Name]; exists {
			return fmt.Errorf("catalog contains duplicate table %q", table.Name)
		}
		tables[table.Name] = struct{}{}
		columns := make(map[string]struct{}, len(table.Columns))
		for _, column := range table.Columns {
			if column.Name == "" {
				return fmt.Errorf("%s contains a column with no name", table.Name)
			}
			if column.Type.Kind == TypeUnknown && column.Type.Reason == "" {
				return fmt.Errorf("%s.%s has an unknown type without a reason", table.Name, column.Name)
			}
			if _, exists := columns[column.Name]; exists {
				return fmt.Errorf("%s contains duplicate column %q", table.Name, column.Name)
			}
			columns[column.Name] = struct{}{}
		}
		for _, keyColumn := range table.PrimaryKey {
			if _, ok := columns[keyColumn]; !ok {
				return fmt.Errorf("%s primary key names missing column %q", table.Name, keyColumn)
			}
		}
	}
	for _, relation := range catalog.databaseRelations {
		if _, ok := tables[relation.Table]; !ok {
			return fmt.Errorf("database relation %q references missing table %q", relation.Name, relation.Table)
		}
		if _, ok := tables[relation.ForeignTable]; !ok {
			return fmt.Errorf("database relation %q references missing table %q", relation.Name, relation.ForeignTable)
		}
	}
	return nil
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func validateRepositoryCatalog(catalog *Catalog) error {
	if err := validateSourceMetadata(catalog); err != nil {
		return err
	}
	if got, want := len(catalog.tables), 264; got != want {
		return fmt.Errorf("catalog has %d tables, want the 264-table repository schema", got)
	}
	columnCount, relationCount := 0, len(catalog.databaseRelations)
	for _, table := range catalog.tables {
		columnCount += len(table.Columns)
	}
	if columnCount != 4972 {
		return fmt.Errorf("catalog has %d columns, want 4,972 columns", columnCount)
	}
	if relationCount != 233 {
		return fmt.Errorf("catalog has %d DAO relationships, want 233 relationships", relationCount)
	}
	tables := make(map[string]Table, len(catalog.tables))
	for _, table := range catalog.tables {
		tables[table.Name] = table
	}
	for _, relation := range relationRegistry {
		if _, ok := tables[relation.table]; !ok {
			return fmt.Errorf("catalog is missing registered relation table %s (%s)", relation.table, relation.kind)
		}
	}
	for table := range tableNumbers {
		if _, ok := tables[table]; !ok {
			return fmt.Errorf("catalog is missing TABLECONTROL-mapped table %s", table)
		}
	}
	for table := range versionlessTables {
		entry, ok := tables[table]
		if !ok {
			return fmt.Errorf("catalog is missing documented version-less table %s", table)
		}
		if entry.Versioning != Versionless {
			return fmt.Errorf("documented version-less table %s is classified %q", table, entry.Versioning)
		}
	}
	return nil
}
