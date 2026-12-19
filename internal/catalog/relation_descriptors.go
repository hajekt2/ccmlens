package catalog

import (
	"fmt"
	"strings"
)

// RelationDescriptor adds reviewed storage endpoints to the catalog's column
// mappings. Empty endpoints mean unknown, not an inferred role or target family.
// Projection labels and owner policy do not belong here.
// These descriptors are not a new serialized catalog contract.
type RelationDescriptor struct {
	Relation
	OwnerTable, TargetTable, TargetColumn string
}

func init() {
	if err := validateRelationDefinitions(Current(), relationRegistry); err != nil {
		panic(err)
	}
}

// RelationDescriptors preserves the reader coverage order. The serialized
// Catalog.Relations ordering and schema fingerprint are unchanged.
func RelationDescriptors() []RelationDescriptor {
	result := make([]RelationDescriptor, 0, len(relationRegistry))
	for _, registered := range relationRegistry {
		result = append(result, relationDescriptor(registered))
	}
	return result
}

func RelationDescriptorForKind(kind string) (RelationDescriptor, bool) {
	for _, registered := range relationRegistry {
		if registered.kind == kind {
			return relationDescriptor(registered), true
		}
	}
	return RelationDescriptor{}, false
}

func relationDescriptor(registered relationDefinition) RelationDescriptor {
	result := RelationDescriptor{OwnerTable: registered.ownerTable, TargetTable: registered.targetTable, TargetColumn: registered.targetColumn}
	for _, relation := range Current().relations {
		if relation.Table == registered.table {
			result.Relation = relation
			return result
		}
	}
	panic("validated relation is absent: " + registered.table)
}

func validateRelationDefinitions(catalog *Catalog, definitions []relationDefinition) error {
	kinds, tables := map[string]bool{}, map[string]bool{}
	for _, item := range definitions {
		if item.kind == "" || strings.TrimSpace(item.kind) != item.kind || strings.ToLower(item.kind) != item.kind || item.table == "" || kinds[item.kind] || tables[item.table] {
			return fmt.Errorf("ambiguous relation registration %q (%s)", item.kind, item.table)
		}
		kinds[item.kind], tables[item.table] = true, true
		table, ok := catalog.Table(item.table)
		if !ok {
			return fmt.Errorf("relation %s has no catalog table %s", item.kind, item.table)
		}
		if item.ownerTable == "" && item.targetTable == "" && item.targetColumn == "" {
			continue
		}
		if item.ownerTable == "" || item.targetTable == "" || item.targetColumn == "" {
			return fmt.Errorf("relation %s has incomplete storage endpoints", item.kind)
		}
		for _, name := range []string{item.ownerTable, item.targetTable} {
			endpoint, ok := catalog.Table(name)
			if !ok {
				return fmt.Errorf("relation %s has no endpoint table %s", item.kind, name)
			}
			if _, ok := endpoint.Column("OI"); !ok {
				return fmt.Errorf("relation %s endpoint %s has no OI", item.kind, name)
			}
		}
		for _, column := range []string{"OWNER_OI", "OWNER_VERSION", item.targetColumn} {
			if _, ok := table.Column(column); !ok {
				return fmt.Errorf("relation %s has no storage column %s", item.kind, column)
			}
		}
	}
	return nil
}
