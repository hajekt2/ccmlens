package designmodel

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// DocumentScalars holds an immutable DOCUMENT row or read projection. Read
// spelling is not the stored value, and a read default is not a stored value.
type DocumentScalars struct{ stored rowstore.Row }

func InterpretDocument(row rowstore.Row) DocumentScalars {
	return DocumentScalars{stored: cloneRow(row)}
}
func (doc DocumentScalars) StoredFields() rowstore.Row          { return cloneRow(doc.stored) }
func (doc DocumentScalars) Present(column string) bool          { _, ok := doc.stored[column]; return ok }
func (doc DocumentScalars) Stored(column string) rowstore.Value { return doc.stored[column] }
func (doc DocumentScalars) Text(column string) string           { return scalarReadText(doc.Stored(column)) }
func (doc DocumentScalars) Integer(column string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(doc.Text(column)), 10, 64)
	return value
}

// DocumentPropertyColumns is the bounded description header, without child
// arrays. It selects the document-specific fields below, on top of the scoped
// and versioned stamps the catalog declares for DOCUMENT, so the header names
// every non-CONTENT DOCUMENT column exactly once.
func DocumentPropertyColumns() []string {
	return []string{"OI", "VERSION", "NAME", "DESCRIPTION", "VERSION_STATUS", "VERSION_DESCRIPT", "FOLDER_OI",
		"CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED", "VERSION_APPROVEDBY", "VERSION_APPROVED",
		"RULE_OI", "PAGES", "DOCTYPE", "RESTARTPAGECOUNT", "BACKPAGETYPE", "BACKPAGE_OI", "DATASECTIONUSE", "DATASECTIONNAME",
		"RESTARTDOCCOUNT", "DOCNUMTYPE", "PAGENUMTYPE", "SEPARATOR", "DUPLEXMODE", "FRAMEFILLTYPE", "JURISDICTIONUSE", "RULERUNTIME",
		"PTVAR_OI", "DUPLEXCONTROL", "MSGINCMODE", "MSGINCVAR_OI", "PARAINCMODE", "PARAINCVAR_OI", "DOC_COMBINE1", "DOC_COMBINE2",
		"PREFIX", "ID_VAR_OI", "EDITABLE_PROP_OI", "SEC_NAME_NODE_LOC",
		// Scoped and versioned stamps: owner, repository synchronization,
		// submit/quick-fix history, and the OI side of the edit/checkout names.
		"SYSTEM_OI", "EXPIRES", "EDIT_CREATEDBY", "EDIT_EDITCOUNT", "EDIT_EDITEDBY", "OLD_FOLDER_OI", "REPO_DB_OI",
		"REPO_SYNC_TYPE", "REPO_EDIT_COUNT", "VERS_SUBMITTEDBY", "VERS_SUBMITTED", "CHECKOUTDATE", "QUICKFIX_STATUS",
		"QUICKFIX_VERSION", "EDIT_CREATEDBYOI", "EDIT_EDITEDBYOI", "VERS_SUBMITTEDBYOI", "VERS_APPROVEDBYOI", "CHECKOUTUSEROI"}
}
