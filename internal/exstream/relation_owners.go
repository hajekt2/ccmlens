package exstream

import (
	"context"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// relationOwner is the identity a relation row names its owner by: the owner
// table number, plus the owner's object identity and version.
type relationOwner struct {
	TN      string
	OI      int64
	Version int64
}

func relationOwnerKey(owner relationOwner) string {
	return strings.TrimSpace(owner.TN) + ":" + objectVersionKey(owner.OI, owner.Version)
}

// ownerTables maps a relation's owner table numbers to repository tables and
// object kinds. Keep each relation's map separate: package object type numbers
// and display types are not evidence of the relation's stored owner domain.
type ownerTables struct {
	byTN map[string]string
	kind func(ownerTN string) string
}

func (t ownerTables) table(ownerTN string) string {
	return t.byTN[strings.TrimSpace(ownerTN)]
}

// OBJECT_X_METADATA stores the internal owner table number. In particular,
// 2 is OUTPUT_QUEUE and 206 is SECTION; MESSAGE owners (including paragraphs)
// use 21.
var metadataOwnerTables = ownerTablesForRelation("OBJECT_X_METADATA", metadataOwnerKind)
var pageComponentOwnerTables = ownerTablesForRelation("MESSAGE_X_COMPMETA", func(string) string { return "page" })
var componentOwnerTables = ownerTablesForRelation("COMPONENT", componentOwnerKind)

func ownerTablesForRelation(table string, kind func(string) string) ownerTables {
	domain, ok := designmodel.RelationOwnerDomainForTable(table)
	if !ok {
		panic("unregistered relation owner domain: " + table)
	}
	return ownerTables{byTN: domain.Tables(), kind: kind}
}

// relationOwnerRefs resolves the owners a batch of relation rows names, one
// query per owner table rather than one query per row inside the open cursor
// that produced them, and reports which of them the selected mode excludes.
//
// The second return holds the keys whose owner row was found at a version the
// selected mode does not publish, so an approved-mode read can drop those rows.
// An owner whose table number this relation does not map, or whose row is
// missing, is not in that set: there is no status to judge it by, and dropping
// it would be a claim the data does not support. In approved mode an owner with
// no approved version keeps its newest stored version, the fallback every
// reference read applies, so that one version stays published rather than
// excluded. An owner whose row is not there keeps the identity the relation
// row gave it.
func (s Store) relationOwnerRefs(ctx context.Context, owners []relationOwner, tables ownerTables, mode string) (map[string]ObjectRef, map[string]bool, error) {
	result := map[string]ObjectRef{}
	excluded := map[string]bool{}
	var unapproved []relationOwner
	byTable := map[string][]objectVersion{}
	for _, owner := range owners {
		kind := tables.kind(owner.TN)
		result[relationOwnerKey(owner)] = ObjectRef{
			Role:           kind,
			DXFElement:     objectRefDXFElement(kind),
			DXFReference:   objectRefDXFReference(kind),
			OI:             owner.OI,
			Version:        owner.Version,
			DisplayVersion: displayVersion(owner.Version),
		}
		if table := tables.table(owner.TN); table != "" {
			byTable[table] = append(byTable[table], objectVersion{OI: owner.OI, Version: owner.Version})
		}
	}
	names := make([]string, 0, len(byTable))
	for table := range byTable {
		names = append(names, table)
	}
	sort.Strings(names)
	for _, table := range names {
		exists, err := s.tableExists(ctx, table)
		if err != nil {
			return result, excluded, err
		}
		if !exists {
			continue
		}
		rows, err := s.rowsByObjectVersions(ctx, table, "OI, VERSION, NAME, VERSION_STATUS", byTable[table])
		if err != nil {
			return result, excluded, err
		}
		for _, owner := range owners {
			if tables.table(owner.TN) != table {
				continue
			}
			row, held := rows[objectVersionKey(owner.OI, owner.Version)]
			if !held {
				continue
			}
			key := relationOwnerKey(owner)
			item := result[key]
			item.OI = parseInt(row["OI"])
			item.Version = parseInt(row["VERSION"])
			item.Name = row["NAME"]
			item.DisplayVersion = displayVersion(item.Version)
			item.Status = parseInt(row["VERSION_STATUS"])
			item.StatusLabel = VersionStatusLabel(item.Status)
			result[key] = item
			if mode == "approved" && item.Status != 2 {
				excluded[key] = true
				unapproved = append(unapproved, owner)
			}
		}
	}
	return result, excluded, s.keepPublishedUnapprovedOwners(ctx, unapproved, tables, excluded)
}

// keepPublishedUnapprovedOwners drops the exclusion of an unapproved owner
// version that is the version the mode publishes: an owner with no approved
// version keeps its newest stored version. One read per owner table answers the
// published version, the same reader the other reference families use.
func (s Store) keepPublishedUnapprovedOwners(ctx context.Context, unapproved []relationOwner, tables ownerTables, excluded map[string]bool) error {
	byTable := map[string][]int64{}
	kindOf := map[string]string{}
	for _, owner := range unapproved {
		table := tables.table(owner.TN)
		byTable[table] = append(byTable[table], owner.OI)
		kindOf[table] = tables.kind(owner.TN)
	}
	tablesNamed := make([]string, 0, len(byTable))
	for table := range byTable {
		tablesNamed = append(tablesNamed, table)
	}
	sort.Strings(tablesNamed)
	for _, table := range tablesNamed {
		published, err := s.whereUsedOwnerRefs(ctx, kindOf[table], table, byTable[table])
		if err != nil {
			return err
		}
		for _, owner := range unapproved {
			if tables.table(owner.TN) != table {
				continue
			}
			if ref, held := published[owner.OI]; held && ref.Version == owner.Version {
				delete(excluded, relationOwnerKey(owner))
			}
		}
	}
	return nil
}
