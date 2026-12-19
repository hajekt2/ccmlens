package designstate

import "reflect"

// VariableCount preserves the package's unsigned 32-bit counts and
// the contract's signed 64-bit counts without duplicating their field lists.
type VariableCount interface{ ~uint32 | ~int64 }

type VariableFormatSettingsFields[N VariableCount] struct {
	FormatType            *string `json:"format_type,omitempty"`
	FormatString          *string `json:"format_string,omitempty"`
	Digits                *N      `json:"digits,omitempty"`
	LeadingZero           *string `json:"leading_zero,omitempty"`
	ThousandsSymbol       *string `json:"thousands_symbol,omitempty"`
	DecimalSymbol         *string `json:"decimal_symbol,omitempty"`
	ZeroFormat            *string `json:"zero_format,omitempty"`
	ZeroString            *string `json:"zero_string,omitempty"`
	NegativeFormat        *string `json:"negative_format,omitempty"`
	CurrencySymbol        *string `json:"currency_symbol,omitempty"`
	UseLocaleSymbol       *string `json:"use_locale_symbol,omitempty"`
	CurrencyAfterNumber   *string `json:"currency_after_number,omitempty"`
	CurrencyAfterNegative *string `json:"currency_after_negative,omitempty"`
	CurrencyInParentheses *string `json:"currency_in_parentheses,omitempty"`
	UseLegacyBehavior     *string `json:"use_legacy_behavior,omitempty"`
	ConvertYen            *string `json:"convert_yen,omitempty"`
}

type VariablePlaceholderSettingsFields[N VariableCount] struct {
	ImportType      *string `json:"import_type,omitempty"`
	ImportUnique    *string `json:"import_unique,omitempty"`
	ImportHasVars   *string `json:"import_has_vars,omitempty"`
	ImportKeep      *N      `json:"import_keep,omitempty"`
	DontConvertHTML *string `json:"dont_convert_html,omitempty"`
}

type VariableInteractiveSettingsFields[N VariableCount] struct {
	Interview            *string `json:"interview,omitempty"`
	LiveSelection        *string `json:"live_selection,omitempty"`
	MinSelectionsAllowed *N      `json:"min_selections_allowed,omitempty"`
	MaxSelectionsAllowed *N      `json:"max_selections_allowed,omitempty"`
	LiveCaption          *string `json:"live_caption,omitempty"`
	DefaultEntryMask     *string `json:"default_entry_mask,omitempty"`
	ExcludeDataSheet     *string `json:"exclude_data_sheet,omitempty"`
	CustomOptions        *N      `json:"custom_options,omitempty"`
}

// VariableTypeSettingsFields is the field list both published settings groups share.
type VariableTypeSettingsFields[N VariableCount] struct {
	LanguageDependent    *string `json:"language_dependent,omitempty"`
	CanSetSystemVariable *string `json:"can_set_system_variable,omitempty"`
	MultiValued          *string `json:"multi_valued,omitempty"`
	ArrayType            *string `json:"array_type,omitempty"`
	ArrayMax             *N      `json:"array_max,omitempty"`
	ArrayReset           *string `json:"array_reset,omitempty"`
	ResetName            *string `json:"reset_name,omitempty"`
	IsCASResource        *string `json:"is_cas_resource,omitempty"`
	ShowToUsers          *string `json:"show_to_users,omitempty"`
}

// VariableCalculationSettingsFields is the field list both published settings groups share.
type VariableCalculationSettingsFields struct {
	IsFormula                   *string `json:"is_formula,omitempty"`
	ComputeName                 *string `json:"compute_name,omitempty"`
	NoBreak                     *string `json:"no_break,omitempty"`
	ComposeLate                 *string `json:"late_compose,omitempty"`
	TraceLevel                  *string `json:"trace_level,omitempty"`
	WatchLevel                  *string `json:"watch_level,omitempty"`
	UsesChecksumSystemVariables *string `json:"uses_checksum_system_variables,omitempty"`
}

// SettingsGroup omits a settings group whose members are all unstated. Producers
// call it after applying their own text, count, and reference conversions.
//
// The zero check is reflective rather than a comparison because a settings group
// may hold a collection member, and a struct with a slice is not comparable.
// Reflect's IsZero reads a nil collection as unstated, which is what a producer
// that decoded no entry means; a non-nil empty collection is stated, and no
// producer builds one - they append to a nil slice - so an empty collection is
// absent rather than stated empty.
func SettingsGroup[T any](value T) *T {
	if reflect.ValueOf(value).IsZero() {
		return nil
	}
	return &value
}
