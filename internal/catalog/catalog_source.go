package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Catalog struct {
	schemaVersion       int
	sourceSchemaVersion int
	catalogVersion      string
	schemaHash          string
	source              SourceInfo
	tables              []Table
	relations           []Relation
	databaseRelations   []DatabaseRelation
	tableByName         map[string]int
	tableByNumber       map[int]int
}

type daoSource struct {
	SchemaVersion int           `json:"schema_version"`
	Tables        []daoTable    `json:"tables"`
	Relations     []daoRelation `json:"relations"`
}

func parseDAOSource(data []byte) (*Catalog, error) {
	var source daoSource
	if err := json.Unmarshal(data, &source); err != nil {
		return nil, fmt.Errorf("decode DAO catalog source: %w", err)
	}
	if source.SchemaVersion != daoSourceSchemaVersion {
		return nil, fmt.Errorf("unsupported DAO catalog source schema_version %d", source.SchemaVersion)
	}
	if len(source.Tables) == 0 {
		return nil, fmt.Errorf("DAO catalog source has no tables")
	}

	catalog := &Catalog{
		schemaVersion:       CatalogSchemaVersion,
		sourceSchemaVersion: source.SchemaVersion,
		source:              SourceInfo{Kind: "access-dao"},
		tables:              make([]Table, 0, len(source.Tables)),
		relations:           []Relation{},
		databaseRelations:   make([]DatabaseRelation, 0, len(source.Relations)),
	}
	for _, sourceTable := range source.Tables {
		table := Table{Name: sourceTable.Name, Columns: make([]Column, 0, len(sourceTable.Columns)), PrimaryKey: []string{}, Indexes: []Index{}}
		primaryIndexes := 0
		for _, sourceColumn := range sourceTable.Columns {
			if sourceColumn.DAOType == nil || sourceColumn.Size == nil || sourceColumn.Required == nil || sourceColumn.Attributes == nil {
				return nil, fmt.Errorf("%s.%s is missing a native DAO field property", sourceTable.Name, sourceColumn.Name)
			}
			typeInfo, err := daoLogicalType(sourceColumn)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", sourceTable.Name, sourceColumn.Name, err)
			}
			allowZeroLength, err := daoAllowZeroLength(sourceColumn.AllowZeroLength)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", sourceTable.Name, sourceColumn.Name, err)
			}
			if typeInfo.Kind == TypeText || typeInfo.Kind == TypeMemo {
				if len(sourceColumn.AllowZeroLength) == 0 {
					return nil, fmt.Errorf("%s.%s is missing AllowZeroLength", sourceTable.Name, sourceColumn.Name)
				}
				if allowZeroLength == nil {
					return nil, fmt.Errorf("%s.%s has null AllowZeroLength", sourceTable.Name, sourceColumn.Name)
				}
			}
			nullable := !*sourceColumn.Required
			if *sourceColumn.DAOType == 1 {
				// Access Yes/No columns cannot be NULL.
				nullable = false
			}
			table.Columns = append(table.Columns, Column{
				Name:                  sourceColumn.Name,
				Type:                  typeInfo,
				AccessNullable:        &nullable,
				AccessAllowZeroLength: allowZeroLength,
				AccessDefaultValue:    sourceColumn.DefaultValue,
				SourceType:            sourceColumn.Kind,
				DAOType:               sourceColumn.DAOType,
				AccessSize:            sourceColumn.Size,
				Attributes:            sourceColumn.Attributes,
			})
		}
		for _, sourceIndex := range sourceTable.Indexes {
			if sourceIndex.Primary {
				primaryIndexes++
				if !sourceIndex.Unique {
					return nil, fmt.Errorf("%s primary index %q is not unique", sourceTable.Name, sourceIndex.Name)
				}
				table.PrimaryKey = append([]string(nil), sourceIndex.Fields...)
				continue
			}
			table.Indexes = append(table.Indexes, Index{
				Name: sourceIndex.Name, Unique: sourceIndex.Unique, Columns: append([]string(nil), sourceIndex.Fields...),
			})
		}
		if primaryIndexes > 1 {
			return nil, fmt.Errorf("%s has more than one primary index", sourceTable.Name)
		}
		catalog.tables = append(catalog.tables, table)
	}
	for _, sourceRelation := range source.Relations {
		relation := DatabaseRelation{
			Name: sourceRelation.Name, Table: sourceRelation.Table,
			ForeignTable: sourceRelation.ForeignTable, Attributes: sourceRelation.Attributes,
			Fields: make([]DatabaseRelationField, 0, len(sourceRelation.Fields)),
		}
		for _, field := range sourceRelation.Fields {
			relation.Fields = append(relation.Fields, DatabaseRelationField{Name: field.Name, ForeignName: field.ForeignName})
		}
		catalog.databaseRelations = append(catalog.databaseRelations, relation)
	}
	return finishCatalog(catalog)
}

func setCatalogVersion(catalog *Catalog) error {
	schemaMaterial := struct {
		Tables            []Table            `json:"tables"`
		Relations         []Relation         `json:"relations"`
		DatabaseRelations []DatabaseRelation `json:"database_relations"`
	}{catalog.tables, catalog.relations, catalog.databaseRelations}
	schemaData, err := json.Marshal(schemaMaterial)
	if err != nil {
		return fmt.Errorf("normalize catalog schema hash: %w", err)
	}
	schemaSum := sha256.Sum256(schemaData)
	catalog.schemaHash = "sha256:" + hex.EncodeToString(schemaSum[:])

	material := struct {
		SchemaVersion       int                `json:"schema_version"`
		SourceSchemaVersion int                `json:"source_schema_version"`
		Source              SourceInfo         `json:"source"`
		Tables              []Table            `json:"tables"`
		Relations           []Relation         `json:"relations"`
		DatabaseRelations   []DatabaseRelation `json:"database_relations"`
	}{catalog.schemaVersion, catalog.sourceSchemaVersion, catalog.source, catalog.tables, catalog.relations, catalog.databaseRelations}
	data, err := json.Marshal(material)
	if err != nil {
		return fmt.Errorf("normalize catalog for version: %w", err)
	}
	sum := sha256.Sum256(data)
	catalog.catalogVersion = "sha256:" + hex.EncodeToString(sum[:])
	return nil
}
