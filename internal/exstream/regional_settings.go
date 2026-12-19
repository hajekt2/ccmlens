package exstream

import "context"

// RegionalSettingsDescription describes one stored locale.
//
// It reports only what REGIONAL_SETTINGS stores. A locale whose description or
// formatting column is NULL reports that column as absent; no operating-system
// locale, language default or effective formatting rule is filled in. Format
// and position columns are codes, so they stay raw.
func (s Store) RegionalSettingsDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	return s.WithMode(mode).SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "regional_settings",
		Table:           "REGIONAL_SETTINGS",
		TypeColumns:     []string{"LANGUAGE_OI"},
		PropertyColumns: regionalSettingsPropertyColumns,
	})
}

// regionalSettingsPropertyColumns names the stored locale columns a description
// reports beside the shared lifecycle header. The list is explicit rather than
// derived from the catalog: a new physical column is a deliberate public
// addition, not something a schema refresh widens silently.
var regionalSettingsPropertyColumns = []string{
	"LANGUAGE_OI",
	"DATETIMEFORMAT",
	"DECIMALSYMBOL",
	"NUMBERDIGITS",
	"LEADINGZERO",
	"CURRENCY_SYMBOL",
	"CURRENCY_POS_FORM",
	"CURRENCY_DIGITS",
	"CURRENCY_NEG_FORM",
	"CURRENCY_K_SYMBOL",
	"CURRENCY_D_SYMBOL",
	"CURRENCY_CONV_RATE",
	"THOUSANDSYMBOL",
	"CURRENCY_SETZERO",
	"CURRENCY_ZEROSTR",
	"FLOAT_SETZERO",
	"FLOAT_ZEROSTR",
	"FLOAT_NEG_FORM",
	"TEST_OS_STRING",
	"PROD_OS_STRING",
	"DELIMITER_STRING",
	"CONJ_STRING",
	"NOBREAK_FIRST",
	"NOBREAK_LAST",
	"NOBREAK_TYPE",
	"LOCALE_DBCS_MODE",
}
