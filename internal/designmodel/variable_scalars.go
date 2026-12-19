package designmodel

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableScalars interprets an immutable stored row, complete or projected.
// Effective fields are read facts, not stored values.
type VariableScalars struct {
	stored                                  rowstore.Row
	ComputeTime, PostSort                   rowstore.Value
	IsArray, HasFormula, HasCompiledFormula bool
}

func InterpretVariable(row rowstore.Row) VariableScalars {
	scalar := VariableScalars{stored: cloneRow(row)}
	scalar.ComputeTime = variableComputeTime(row["COMPUTETIME"])
	scalar.PostSort = variableComputeTime(row["COMPTIME_POSTSORT"])
	scalar.IsArray = VariableReadBoolean(scalar.Text("MULTIVALUED")) == "1"
	scalar.HasFormula = strings.TrimSpace(scalar.Text("FORMULA_TEXT")) != ""
	scalar.HasCompiledFormula = strings.TrimSpace(scalar.Text("FORMULA")) != ""
	return scalar
}

// StoredFields returns a copy without read-time normalization. Projected rows
// remain partial.
func (scalar VariableScalars) StoredFields() rowstore.Row { return cloneRow(scalar.stored) }
func (scalar VariableScalars) Present(column string) bool { _, ok := scalar.stored[column]; return ok }

// Text is source presentation for projections only. NULL and empty text may
// render alike, while StoredFields retains their distinct typed values.
func (scalar VariableScalars) Text(column string) string {
	value, present := scalar.stored[column]
	if !present || value.IsNull() {
		return ""
	}
	if text, ok := value.Text(); ok {
		return text
	}
	if text, ok := value.Memo(); ok {
		return text
	}
	if blob, ok := value.Blob(); ok {
		return string(blob)
	}
	if text := value.ReadText(); text != "" {
		return text
	}
	if value.Kind() == catalog.TypeDateTime {
		stamp, ok := value.DateTime()
		if ok {
			return strings.Replace(stamp.String(), "T", " ", 1)
		}
	}
	if state, ok := value.Bool(); ok {
		if raw, ok := value.BoolStorageValue(); ok {
			return strconv.FormatInt(raw, 10)
		}
		if state == rowstore.BoolTrue {
			return "1"
		}
		return "0"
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
	return ""
}

// EnumCode keeps unread and unstated apart from an empty stored enumeration.
// Boolean identifies the format vocabulary, not the backend's physical type.
func (scalar VariableScalars) EnumCode(column string, boolean bool) (string, bool) {
	if !scalar.Present(column) {
		return "", false
	}
	code := strings.TrimSpace(scalar.Text(column))
	if code == "" {
		if scalar.ColumnUnstated(column) {
			return "", false
		}
		code = "0"
	}
	return VariableReadCode(column, code, boolean), true
}

// VariableReadCode returns the effective spelling of one stored code; the
// stored value is unchanged.
func VariableReadCode(column, code string, boolean bool) string {
	code = strings.TrimSpace(code)
	if column == "COMPUTETIME" || column == "COMPTIME_POSTSORT" {
		if number, err := strconv.ParseUint(code, 10, 32); err == nil {
			return strconv.FormatUint(uint64(uint32(VariableReadComputeTime(int32(number)))), 10)
		}
	}
	if boolean {
		return VariableReadBoolean(code)
	}
	return code
}

func VariableReadBoolean(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "false", "no", "0":
		return "0"
	case "true", "yes", "1", "-1":
		return "1"
	default:
		return strings.TrimSpace(code)
	}
}

func (scalar VariableScalars) Character(column string) string {
	code, err := strconv.ParseUint(strings.TrimSpace(scalar.Text(column)), 10, 16)
	if err != nil || code == 0 {
		return ""
	}
	return string(utf16.Decode([]uint16{uint16(code)}))
}

// VariableSeedLastEdited and the marker and column rules identify seeded rows.
// EDIT_EDITCOUNT is not a marker: seeded rows may store counts > 1.
const VariableSeedLastEdited = "2009-01-01 00:00:00"

var variableMaterializedColumns = []string{
	"FORMAT_DIGITS", "FORMAT_K_SYMBOL", "FORMAT_D_SYMBOL", "CURRENCY_SYMBOL",
	"MINSELECT", "MAXSELECT", "IMPORTKEEP", "IMPORTUNIQUE", "PRIV_MASK_CHAR",
}

func (scalar VariableScalars) NeverWritten() bool {
	if strings.TrimSpace(scalar.Text("EDIT_LASTEDITED")) != VariableSeedLastEdited {
		return false
	}
	for _, column := range []string{"CHECKOUTSTATUS", "REPO_SYNC_TYPE", "REPO_EDIT_COUNT"} {
		if !scalar.Present(column) || strings.TrimSpace(scalar.Text(column)) != "" {
			return false
		}
	}
	return true
}

func (scalar VariableScalars) ColumnUnstated(column string) bool {
	for _, name := range variableMaterializedColumns {
		if name == column {
			return scalar.NeverWritten()
		}
	}
	return false
}

func (scalar VariableScalars) UnstatedColumns() []string {
	if !scalar.NeverWritten() {
		return nil
	}
	var result []string
	for _, column := range variableMaterializedColumns {
		if scalar.Present(column) && strings.TrimSpace(scalar.Text(column)) == "" {
			result = append(result, column)
		}
	}
	return result
}

func (scalar VariableScalars) UnreadColumns() []string {
	var result []string
	for _, column := range VariableSettingsColumns() {
		if !scalar.Present(column) {
			result = append(result, column)
		}
	}
	return result
}

// VariableSettingsColumns excludes compiled FORMULA, but includes FORMULA_TEXT
// for the format-derived is-formula fact. Markers are loaded in the same batch.
func VariableSettingsColumns() []string {
	return []string{
		"ELEMDATATYPE", "MULTIVALUED", "ARRAYTYPE", "ARRAYMAX", "ARRAYRESET", "RESETNAME",
		"LANGUAGEDEPENDENT", "CANSETSYSTEMVAR", "LANG_LAYER_OPTIONS", "ISCASRESOURCE", "SHOWTOUSERS",
		"FORMATTYPE", "FORMATSTRING", "DISPLAYSTRING", "FORMAT_DIGITS", "FORMAT_K_SYMBOL",
		"FORMAT_D_SYMBOL", "FORMATZERO", "ZEROSTRING", "FORMATNEG", "CURRENCY_SYMBOL",
		"USE_LOCALE_SYMBOL", "CURRENCY_AFTER_NUM", "CURRENCY_AFTER_NEG", "CURRENCY_IN_PAREN",
		"BCONVYEN", "USE_LEGACY_BEHAVIO",
		"VALCALCMETHOD", "COMPUTETIME", "COMPTIME_POSTSORT", "COMPUTENAME", "NOBREAK",
		"LATECOMPOSE", "TRACELEVEL", "WATCHLEVEL", "FORMULA_TEXT",
		"VALIDTYPE", "VALIDACTION", "VALIDATE1", "VALIDATE2", "VALFUNC_OI",
		"AUTOLOOKUP", "LOOKUPTYPE", "LOOKUPACTION", "LOOKUPKEY_OI", "LOOKUPOUT_OI",
		"IMPORTTYPE", "IMPORTUNIQUE", "IMPORTHASVARS", "IMPORTKEEP", "IMPORT_ENCODING_OI",
		"PLACEHOLDERFILE_OI", "PLACEHOLDERPROD_OI", "PH_LAYOUT_FILE_OI", "PH_IOTIME",
		"PDF_PAGES", "PDFPAGENUM_VAR_OI", "WVPLACEHOLDERTYPE", "WVSCOPE", "DONT_CONVERT_HTML",
		"BLIVEINTERVIEW", "ELIVESELECT", "MINSELECT", "MAXSELECT", "FORMMASK",
		"EXCLDATASHEET", "DESIGNCAPTION", "PRIV_MASK", "PRIV_MASK_CHAR", "PRIV_MASK_ALL",
	}
}
