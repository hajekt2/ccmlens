package sqlstore

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Filter owner histories before the 50-row cap and, for the versionless
// COMPONENT_X_FUNC relation, before max(COMPONENT.OWNER_VERSION). Missing
// owners and NULL status remain admitted.
//
// An owner row the mode does not approve is still admitted when it is the newest
// stored version of an owner that holds no approved version at all: approved
// mode keeps that version, the fallback every reference read applies.
//
// OWNER_TN is an integer column on every backend, so its values are written as
// integer literals: Access rejects a quoted literal against a Long Integer
// column with "Data type mismatch in criteria expression" (22018), where SQLite
// converts it by column affinity.
func (store *Store) ownerApprovalFilter(alias string, tables map[string]string, approved bool) (string, error) {
	if !approved {
		return "", nil
	}
	var tns []string
	for tn, table := range tables {
		definition, ok := store.catalog.Table(table)
		if !ok || definition.TableNumber == nil || fmt.Sprint(*definition.TableNumber) != tn {
			return "", fmt.Errorf("invalid owner table %s:%s", tn, table)
		}
		tns = append(tns, tn)
	}
	sort.Strings(tns)
	var mapped, clauses []string
	for _, tn := range tns {
		table := store.config.TableName(tables[tn])
		mapped = append(mapped, tn)
		clauses = append(clauses, fmt.Sprintf("(%[1]sOWNER_TN = %[2]s and not exists (select 1 from %[3]s as owner where owner.OI = %[1]sOWNER_OI and owner.VERSION = %[1]sOWNER_VERSION and owner.VERSION_STATUS <> %[4]d and %[5]s))", alias, tn, table, rowstore.ApprovedVersionStatus, unapprovedOwnerSuperseded("owner", table)))
	}
	if len(clauses) == 0 {
		return "", nil
	}
	clauses = append([]string{alias + "OWNER_TN not in (" + strings.Join(mapped, ", ") + ")"}, clauses...)
	return " and (" + strings.Join(clauses, " or ") + ")", nil
}

// unapprovedOwnerSuperseded reports that an unapproved owner row is not the
// version approved mode publishes: the owner stores a newer version, or it stores
// an approved version and this is not the newest stored version. Such a row stays
// out; the newest stored version of a never-approved owner is the fallback every
// reference read keeps.
//
// The newer-version comparison comes first because the (OI, VERSION) index answers it
// without reading the row, so only superseded rows reach the status scan behind
// it. The second branch repeats the newer comparison rather than reading one row once,
// because that repetition is what keeps the scan out of the common case.
func unapprovedOwnerSuperseded(owner, table string) string {
	newer := func(name string) string {
		return fmt.Sprintf("select 1 from %s as %s where %s.OI = %s.OI and %s.VERSION > %s.VERSION", table, name, name, owner, name, owner)
	}
	return fmt.Sprintf("(exists (%s) or (not exists (%s) and exists (select 1 from %s as approved where approved.OI = %s.OI and approved.VERSION_STATUS = %d)))",
		newer("newer"), newer("same"), table, owner, rowstore.ApprovedVersionStatus)
}
