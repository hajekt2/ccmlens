package designmodel

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

const trashcanFolderOI int32 = catalog.TrashcanFolderOI

// TrashcanFolderOI reports 2000000001, the FOLDER_OI of a row in the Trashcan,
// so a reader outside this package can recognise a Trashcan row without
// repeating the literal.
func TrashcanFolderOI() int32 { return trashcanFolderOI }

// trashcanFolderLinkTables lists the tables whose FOLDER_OI marks a Trashcan
// row: a STYLES, METADATA or FOLDER row whose FOLDER_OI is 2000000001 is in the
// Trashcan. No other table's folder link marks a Trashcan row, so a row of any
// other table keeps the lifecycle answer it otherwise has.
var trashcanFolderLinkTables = map[string]bool{"STYLES": true, "METADATA": true, "FOLDER": true}

// FolderLinkMarksTrashcan reports whether FOLDER_OI of one table marks a
// Trashcan row, so a reader reports a Trashcan row by folder only for those
// tables. Table names are matched as the catalog spells them.
func FolderLinkMarksTrashcan(table string) bool {
	_, recorded := trashcanFolderLinkTables[strings.ToUpper(strings.TrimSpace(table))]
	return recorded
}
