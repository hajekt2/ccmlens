package designmodel

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ApplicationScalars is the immutable interpretation of an APPLICATION row.
// A projection may omit fields. StoredFields never fills omissions or applies
// presentation defaults and does not turn a projection into a stored value.
// The reads expose stored values without additional normalization.
type ApplicationScalars struct{ stored rowstore.Row }

func InterpretApplication(row rowstore.Row) ApplicationScalars {
	return ApplicationScalars{stored: cloneRow(row)}
}

func (app ApplicationScalars) StoredFields() rowstore.Row          { return cloneRow(app.stored) }
func (app ApplicationScalars) Present(column string) bool          { _, ok := app.stored[column]; return ok }
func (app ApplicationScalars) Stored(column string) rowstore.Value { return app.stored[column] }

// Text retains scalar transport spelling for presentation, including whitespace,
// NULL versus empty remains available through Stored. Text is a display form only.
func (app ApplicationScalars) Text(column string) string {
	return scalarReadText(app.Stored(column))
}

// StoredText reports the source spelling of one stored value for a read
// projection. It never supplies a default or a stored value, so an absent
// column stays absent text rather than a zero.
func StoredText(value rowstore.Value) string { return scalarReadText(value) }

// scalarReadText retains driver spelling for read projections. It never
// supplies a default or a stored value. Two value kinds are not
// spelled the way the driver hands them over. A stored date has no zone, so its
// calendar is rendered rather than the driver spelling: the same wall clock
// reaches a read as a UTC time from SQLite and as a local time from Access, and
// printing the driver's instant appends the reading host's offset. A catalog bit
// publishes its logical boolean, because a bit is a boolean and a read view does
// not depend on the backend that stored it.
func scalarReadText(value rowstore.Value) string {
	if value.IsNull() {
		return ""
	}
	if state, ok := value.Bool(); ok {
		return rowstore.BoolText(state)
	}
	if text, ok := value.Text(); ok {
		return text
	}
	if text, ok := value.Memo(); ok {
		return text
	}
	if stamp, ok := value.DateTime(); ok {
		return stamp.String()
	}
	if text, ok := value.DateTimeText(); ok {
		return text
	}
	if text := value.ReadText(); text != "" {
		return text
	}
	if number, ok := value.Int32(); ok {
		return strconv.FormatInt(int64(number), 10)
	}
	if number, ok := value.Int16(); ok {
		return strconv.FormatInt(int64(number), 10)
	}
	if number, ok := value.Byte(); ok {
		return strconv.FormatUint(uint64(number), 10)
	}
	if number, ok := value.Real(); ok {
		return strconv.FormatFloat(number, 'g', -1, 64)
	}
	return ""
}

// Integer is a read interpretation only. Optional NULL and unrecorded scalar
// codes read as zero. Stored keeps the stored value.
func (app ApplicationScalars) Integer(column string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(app.Text(column)), 10, 64)
	return value
}

func ApplicationHeaderColumns() []string {
	return []string{"OI", "VERSION", "NAME", "VERSION_STATUS", "FOLDER_OI", "CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED"}
}

func ApplicationPropertyColumns() []string {
	return []string{
		"OI", "VERSION", "NAME", "DESCRIPTION", "VERSION_STATUS", "VERSION_DESCRIPT",
		"FOLDER_OI", "CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED",
		"EDIT_CREATEDBY", "EDIT_EDITCOUNT", "EDIT_EDITEDBY", "VERS_SUBMITTEDBY", "VERS_SUBMITTED",
		"VERSION_APPROVEDBY", "VERSION_APPROVED", "LOCALE_OI", "DOCSOURCE", "LASTPUBLISHED",
		"LAST_PUB_PROFILEOI", "PUBLISHEDBY", "PUBLISHEDBYOI", "DEFAULT_PUB_FILE", "MAXPAGES",
		"MAXADDEDPAGES", "MAXWEIGHT_AMT", "MAXWEIGHT_UOM", "BREAKTYPE", "WEIGHTUNITS",
		"WEIGHTBREAK1", "WEIGHTBREAK2", "WEIGHTBREAK3", "WEIGHTBREAK4", "WEIGHTBREAK5",
		"CAMPAIGNSORT1", "CAMPAIGNSORT2", "CAMPAIGNSORT3", "CAMPAIGNASCEND1", "CAMPAIGNASCEND2", "CAMPAIGNASCEND3",
		"PAGECOUNTMETHOD", "ALLOWMUSTGO", "DOCFOOTNOTES", "FNFONTNAME", "TARGETFLOW", "DUPFOOTNOTES", "USEFIRSTQUEUE",
		"QUICKFIX_STATUS", "QUICKFIX_VERSION", "RESOURCE_PACK_OI", "CAS_TEMPLATE_ID", "BODYSIZE", "IDSIZE", "REFSIZE",
		"BODYBOLD", "IDBOLD", "REFBOLD", "BODYITALIC", "IDITALIC", "REFITALIC",
		"TAGGEDTEXT_OI", "LIVEIVDOC_OI", "DEFFORMFIELD_OI", "TC_PREVIEW_PNTR_OI",
		"CUSTVAR_OI", "CUSTKEYVAR_OI", "DOCINCVAR_OI", "DOCSORTVAR_OI", "APPTITLEVAR_OI",
		"CUSTOUTNAMEVAR_OI", "DOCOUTNAMEVAR_OI", "PAGEOUTNAMEVAR_OI", "JURISDICTVAR_OI",
		"BANNERCOUNTING", "LDPACKAGING", "EINSERTVARS", "BSIGONMENU", "BSIGHISTORY", "PACKAGE_ALL_CHARS", "END_TAGS_REVERT",
		// Catalog scalars read with the row and not reported: no DTO or public
		// flag reads them here.
		"SYSTEM_OI", "EXPIRES", "OLD_FOLDER_OI", "REPO_DB_OI", "REPO_SYNC_TYPE", "REPO_EDIT_COUNT",
		"CHECKOUTDATE", "CHECKOUTUSEROI", "EDIT_CREATEDBYOI", "EDIT_EDITEDBYOI",
		"VERS_SUBMITTEDBYOI", "VERS_APPROVEDBYOI", "AGGCUSTDATA",
	}
}
