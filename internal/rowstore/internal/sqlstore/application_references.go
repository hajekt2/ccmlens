package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReadApplicationReferences shares the component reader's database/sql scans
// and pooled cursor lifetime. Bare catalog-checked columns preserve missing-
// column diagnostics on SQLite. No schema probe or transaction is added.
func (store *Store) ReadApplicationReferences(ctx context.Context, spec rowstore.ApplicationReferenceRead) ([]rowstore.Row, uint64, error) {
	fields := []string{"SEQ_NUM", "REF_OI"}
	texts, raw := []string{}, []string{}
	order := "SEQ_NUM"
	switch spec.Table {
	case "APPL_X_VARIABLE", "APPL_X_DOCUMENT", "APPL_X_QUEUE", "APPL_X_DATAFILE", "APPL_X_STYLESHEET", "APPL_X_PAPERTYPE", "APPL_X_CAMPAIGN", "APPL_X_APPL":
		if spec.Graph {
			order += ", REF_OI"
		}
	case "APPL_SEARCHKEY":
		fields = strings.Fields("SEQ_NUM KEYNAME KEYTYPE KEYPLACEMENT VARIABLE_OI STATICVALUE KEYPDL KEYMETHOD KEYTIMING PAGE_OI WHICHPAGES LIBSEARCHKEY_OI NOTCREATEEMPTY INCLUDEBANNERS OUTPUTQUEUE_OI WHERE_INCLUDE")
		texts = fields[1:]
		raw = []string{"NOTCREATEEMPTY", "INCLUDEBANNERS"}
	case "APPL_X_EMPDESIGN", "APPL_X_COMDESPREV", "APPL_X_BCAPRE":
		fields = append(fields, "ISDEFAULT", "OUTPUT_OI")
		texts, raw = []string{"OUTPUT_OI"}, []string{"ISDEFAULT"}
		if spec.Table == "APPL_X_COMDESPREV" {
			fields = append(fields, "PREVIEW_TYPE")
			texts = append(texts, "PREVIEW_TYPE")
		}
	case "E_VARIABLE":
		fields = strings.Fields("OI VERSION NAME VERSION_STATUS FOLDER_OI VALCALCMETHOD COMPUTETIME COMPTIME_POSTSORT")
		raw = fields
		order = "OI, VERSION"
	default:
		return nil, 0, fmt.Errorf("unsupported application relation %s", spec.Table)
	}
	if spec.Graph && len(fields) != 2 || (len(spec.Pairs) > 0) != (spec.Table == "E_VARIABLE") {
		return nil, 0, fmt.Errorf("invalid application reference selection")
	}
	table, err := store.table(spec.Table)
	if err != nil {
		return nil, 0, err
	}
	columns := append([]string(nil), fields...)
	for i, field := range fields {
		if field == "OUTPUT_OI" && spec.Table == "APPL_X_EMPDESIGN" {
			columns[i] = "'' as OUTPUT_OI"
			continue
		}
		if _, ok := table.Column(field); !ok {
			return nil, 0, fmt.Errorf("invalid application reference field %s", field)
		}
	}
	where := "OWNER_OI = " + store.config.Parameter(1) + " and OWNER_VERSION = " + store.config.Parameter(2)
	args := []any{spec.OI, spec.Version}
	if spec.Table == "E_VARIABLE" {
		args = nil
		var clauses []string
		for _, pair := range spec.Pairs {
			clauses = append(clauses, "(OI = "+store.config.Parameter(len(args)+1)+" and VERSION = "+store.config.Parameter(len(args)+2)+")")
			args = append(args, pair[0], pair[1])
		}
		where = strings.Join(clauses, " or ")
	}
	if store.config.MaxParameters > 0 && len(args) > store.config.MaxParameters {
		return nil, 0, fmt.Errorf("application reference read exceeds parameter limit")
	}
	query := "select " + strings.Join(columns, ", ") + " from " + store.config.TableName(spec.Table) + " where " + where + " order by " + order
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: texts, raw: raw, required: true}, args...)
}
