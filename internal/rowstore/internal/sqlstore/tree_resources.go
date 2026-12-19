package sqlstore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReadTreeResources uses the shared scalar scanner without schema probes or
// transactions. Bare catalog identifiers retain missing-column diagnostics;
// reverse predicates keep the quoted endpoint spelling.
func (store *Store) ReadTreeResources(ctx context.Context, spec rowstore.TreeResourceRead) ([]rowstore.Row, uint64, error) {
	table, err := store.table(spec.Table)
	if err != nil {
		return nil, 0, err
	}
	target := spec.TargetColumn
	if target == "" {
		target = "REF_OI"
	}
	fields := []string{"SEQ_NUM", target}
	texts := []string{}
	order := "OWNER_OI, OWNER_VERSION, SEQ_NUM, " + target
	where := target + " is not null and ("
	var args []any
	var clauses []string
	if spec.Direction == rowstore.TreeResourceColumns {
		allowed := map[string][]string{
			"LIBRARYCOMPONENT": {"STYLESHEET_OI", "RULE_OI"}, "EX_DATAFILE": {"KEYVARIABLE_OI", "XSL_FILE_VAR_OI", "RULE_OI"},
			"CAMPAIGN": {"RULE_OI"}, "OUTDEV": {"PDFOPENPWVAR_OI", "PDFEDITPWVAR_OI", "XSL_FILE_VAR_OI", "PASSTHRU_VAR_OI", "LDDATAFILE_OI"},
			"INSERT_DEVICE": {"WEIGHT_VAR_OI"}, "BANNER_PAGE": {"PAGE_OI", "CHANGEVAR_OI", "RULE_OI"},
			"PAGETEMPLATE": {"PAPERTYPE_OI", "PAPERTYPE_VAR_OI", "STYLESHEET_OI", "DEFSTYLESHEET_OI", "MESSAGETYPE_OI"},
			"E_TEMPLATE":   {"STYLESHEET_OI", "DEFSTYLESHEET_OI", "MESSAGETYPE_OI"}, "NAMED_COLOR": {"COLOR_FAMILY_OI"},
			// A barcode row keeps its own font and its HRI font in two scalar columns.
			// BarcodeDescription resolves both, and the font used-by walk names a barcode
			// through exactly these columns, so the tree reads them the same way.
			"E_BARCODE":    {"FONT_OI", "HRIFONT_OI"},
			"DESIGN_LAYER": {"RULE_OI"}, "E_VARIABLE": {"LOOKUPKEY_OI", "LOOKUPOUT_OI", "PDFPAGENUM_VAR_OI", "VALFUNC_OI"},
		}
		for _, column := range spec.Columns {
			if !slices.Contains(allowed[spec.Table], column) {
				return nil, 0, fmt.Errorf("unsupported tree column %s.%s", spec.Table, column)
			}
		}
		fields, texts, order, where = spec.Columns, spec.Columns, "", ""
	} else {
		// Layout descriptors have unknown endpoints. The tree selects
		// VARIABLE_OI without inventing an endpoint in the catalog.
		registered := (spec.Table == "DATAAREA" || spec.Table == "XMLAREA") && target == "VARIABLE_OI"
		// STYLE_USE.FONT_OI references FONT and STYLE_USE.COLOR references
		// NAMED_COLOR, the latter only for a named colour. BULLETFONT_OI is a
		// second font column on the same row, not a second reference to
		// FONT_OI: a style sheet can store a bullet font there without a
		// FONT_OI row of that style sheet naming it.
		registered = registered || spec.Table == "STYLE_USE" && (target == "FONT_OI" || target == "BULLETFONT_OI" || target == "COLOR")
		for _, relation := range catalog.RelationDescriptors() {
			if relation.Table == spec.Table && (relation.TargetColumn == target || relation.TargetColumn == "" && target == "REF_OI") {
				registered = true
			}
		}
		if !registered {
			return nil, 0, fmt.Errorf("unsupported tree relation %s.%s", spec.Table, target)
		}
	}
	switch spec.Direction {
	case rowstore.TreeResourceMetadata:
		if spec.Table != "OBJECT_X_METADATA" {
			return nil, 0, fmt.Errorf("invalid metadata resource table")
		}
		fields = []string{"REF_OI", "VALUE_VARIABLE_OI"}
		texts, order, where = fields, "OWNER_OI, OWNER_VERSION, SEQ_NUM, OWNER_TN, REF_OI", "(REF_OI is not null or VALUE_VARIABLE_OI is not null) and ("
	case rowstore.TreeResourceReverse:
		fields, order, where = []string{"OWNER_OI", "SEQ_NUM"}, "OWNER_OI, SEQ_NUM", "OWNER_OI is not null and "+store.config.QuoteIdentifier(target)+" in ("
	case rowstore.TreeResourceOwnerOI:
		if spec.Table != "CONTAINERLBL_X_CSS" {
			return nil, 0, fmt.Errorf("invalid versionless resource table")
		}
		fields, order, where = []string{"SEQ_NUM", "REF_OI"}, "OWNER_OI, SEQ_NUM, REF_OI", "REF_OI is not null and OWNER_OI in ("
	case rowstore.TreeResourceRelation, rowstore.TreeResourceColumns:
	default:
		return nil, 0, fmt.Errorf("invalid tree resource direction")
	}
	columns := append([]string(nil), fields...)
	for i, field := range fields {
		if _, ok := table.Column(field); !ok {
			return nil, 0, fmt.Errorf("invalid tree resource field %s", field)
		}
		if spec.Direction == rowstore.TreeResourceColumns {
			columns[i] += fmt.Sprintf(" as REF_%d", i)
		}
	}
	if len(columns) == 0 {
		return nil, 0, fmt.Errorf("tree resource read requires columns")
	}
	if spec.Direction == rowstore.TreeResourceReverse || spec.Direction == rowstore.TreeResourceOwnerOI {
		for _, oi := range spec.IDs {
			clauses = append(clauses, store.config.Parameter(len(args)+1))
			args = append(args, oi)
		}
		where += strings.Join(clauses, ", ") + ")"
	} else {
		key, version := "OWNER_OI", "OWNER_VERSION"
		if spec.Direction == rowstore.TreeResourceColumns {
			key, version = "OI", "VERSION"
		}
		for _, owner := range spec.Owners {
			clause := ""
			if spec.Direction == rowstore.TreeResourceMetadata {
				clause = "OWNER_TN = " + store.config.Parameter(len(args)+1) + " and "
				args = append(args, owner.TN)
			}
			clause += key + " = " + store.config.Parameter(len(args)+1) + " and " + version + " = " + store.config.Parameter(len(args)+2)
			args = append(args, owner.OI, owner.Version)
			clauses = append(clauses, "("+clause+")")
		}
		where += strings.Join(clauses, " or ")
		if spec.Direction != rowstore.TreeResourceColumns {
			where += ")"
		}
		if spec.Table == "STYLE_USE" && target == "COLOR" {
			// COLOR is a reference only when COLORTYPE is 50: it then stores a
			// NAMED_COLOR OI, and every other row stores the colour value
			// itself.
			where += " and COLORTYPE = 50"
		}
	}
	if len(args) == 0 {
		return nil, 0, nil
	}
	if store.config.MaxParameters > 0 && len(args) > store.config.MaxParameters {
		return nil, 0, fmt.Errorf("tree resource read exceeds parameter limit")
	}
	query := "select " + strings.Join(columns, ", ") + " from " + store.config.TableName(spec.Table) + " where " + where
	if order != "" {
		query += " order by " + order
	}
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: texts}, args...)
}
