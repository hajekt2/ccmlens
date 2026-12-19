package catalog

import "sort"

// VersionOwnedRelations identifies version-keyed child rows from the catalog's
// owner identity and the format's polymorphic OWNER_TN identity. A REF_OI
// foreign key is incoming usage, not ownership. The owning object's verified
// table number is required for polymorphic rows.
func (catalog *Catalog) VersionOwnedRelations(name string) []Relation {
	return catalog.VersionOwnedRelationsWithOwnerTN(name, false)
}

// VersionOwnedRelationsWithOwnerTN is VersionOwnedRelations for a parent whose
// TABLECONTROL number the catalog does not carry: ownerTNKnown adds the
// OWNER_TN-keyed arrays that a table number would have admitted.
func (catalog *Catalog) VersionOwnedRelationsWithOwnerTN(name string, ownerTNKnown bool) []Relation {
	parent, ok := catalog.Table(name)
	if !ok || parent.Versioning != Versioned {
		return nil
	}
	owned := make(map[string]Relation)
	for _, link := range catalog.DatabaseRelations() {
		if link.Table != parent.Name {
			continue
		}
		var oi, version string
		for _, field := range link.Fields {
			if field.Name == "OI" && field.ForeignName == "OWNER_OI" {
				oi = field.ForeignName
			}
			if field.Name == "VERSION" && field.ForeignName == "OWNER_VERSION" {
				version = field.ForeignName
			}
		}
		if oi != "" && version != "" {
			owned[link.ForeignTable] = Relation{Table: link.ForeignTable,
				OwnerColumn:         Mapping{State: MappingKnown, Column: oi},
				OwnerVersionColumn:  Mapping{State: MappingKnown, Column: version},
				OwnerTableNumberUse: Mapping{State: MappingAbsent}}
		}
	}
	// Input-file record and field rows store the EX_DATAFILE OI and VERSION in
	// OWNER_OI and OWNER_VERSION; the catalog relations name only the record
	// tables, not EX_DATAFILE.
	if parent.Name == "EX_DATAFILE" {
		for _, name := range []string{"DATAAREA", "XMLAREA", "PRINTAREA", "ODBC_AREA", "ODBC_COLUMN", "ODBC_VARIABLE"} {
			owned[name] = Relation{Table: name,
				OwnerColumn:         Mapping{State: MappingKnown, Column: "OWNER_OI"},
				OwnerVersionColumn:  Mapping{State: MappingKnown, Column: "OWNER_VERSION"},
				OwnerTableNumberUse: Mapping{State: MappingAbsent}}
		}
	}
	// OUTQ_X_INSERTER stores the OUTPUT_QUEUE OI and VERSION in OWNER_OI and
	// OWNER_VERSION. The catalog relations omit it.
	if parent.Name == "OUTPUT_QUEUE" {
		owned["OUTQ_X_INSERTER"] = Relation{Table: "OUTQ_X_INSERTER",
			OwnerColumn:         Mapping{State: MappingKnown, Column: "OWNER_OI"},
			OwnerVersionColumn:  Mapping{State: MappingKnown, Column: "OWNER_VERSION"},
			OwnerTableNumberUse: Mapping{State: MappingAbsent}}
	}
	// DESIGN_X_OUTDEV stores the DESIGN_LAYER OI and VERSION in OWNER_OI and
	// OWNER_VERSION. The catalog relations omit it; REF_OI is an OUTDEV use,
	// not ownership.
	if parent.Name == "DESIGN_LAYER" {
		owned["DESIGN_X_OUTDEV"] = Relation{Table: "DESIGN_X_OUTDEV",
			OwnerColumn:         Mapping{State: MappingKnown, Column: "OWNER_OI"},
			OwnerVersionColumn:  Mapping{State: MappingKnown, Column: "OWNER_VERSION"},
			OwnerTableNumberUse: Mapping{State: MappingAbsent}}
	}
	if parent.TableNumber != nil || ownerTNKnown {
		for _, child := range catalog.Tables() {
			_, oi := child.Column("OWNER_OI")
			_, version := child.Column("OWNER_VERSION")
			_, number := child.Column("OWNER_TN")
			if oi && version && number {
				owned[child.Name] = Relation{Table: child.Name,
					OwnerColumn:         Mapping{State: MappingKnown, Column: "OWNER_OI"},
					OwnerVersionColumn:  Mapping{State: MappingKnown, Column: "OWNER_VERSION"},
					OwnerTableNumberUse: Mapping{State: MappingKnown, Column: "OWNER_TN"}}
			}
		}
	}
	result := make([]Relation, 0, len(owned))
	for _, relation := range owned {
		result = append(result, relation)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Table < result[j].Table })
	return result
}
