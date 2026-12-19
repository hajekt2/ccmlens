package exstream

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// The variable settings half of the design-state projection.
//
// # Why it is one read for the whole population and not one read per variable
//
// A variable's settings are the richest thing the two sources both genuinely
// know, so they are the largest part of what a repository state and a compiled
// package can be compared on.
//
// Reading them per variable through `variable describe` would make `app state`
// a query per object: several hundred round trips against a repository, plus
// the defaults, lookup rows, dependency and where-used queries each describe
// makes. VariableSettingsByVersion reads the same columns for the whole
// population in one query per stride of variables, and this file turns them
// into contract members.
//
// # Labels only
//
// The repository stores an ordinal and the contract carries a label, and the
// ordinal is deliberately not published: the two sources compact their value
// sets differently - the import type has different ordinals in a repository and
// in a package stream - so the code is the one member guaranteed to disagree.
// The tables live once, in internal/payload, and reach here through
// internal/exstream's own column-to-label resolution, so a stored code produces
// the same word in `variable describe` and in a design state.
//
// A stored code outside the label table resolves to no label, so no value is
// emitted for it. The leaf is then declared not-decoded with the package side's
// reason, so an absent enumerated member is always either declared or stored
// empty. Nothing is dropped silently.

// DesignStateVariableVersions lists the variable rows this document will have to
// read settings for.
//
// It is the document's whole variable population, not the application's own
// list: every variable the closure reaches becomes an object here, and an object
// with unread settings would have to declare them. The version is carried with
// the OI because a setting belongs to a version - the repository holds every
// version of a row - and the settings published must be the ones of the version
// the identity claims.
func DesignStateVariableVersions(snapshot ApplicationSnapshot) []VariableVersion {
	var variables []VariableVersion
	for _, item := range snapshot.Inventories.Variables {
		if item.OI == 0 || item.Name == "" {
			continue
		}
		variables = append(variables, VariableVersion{OI: item.OI, Version: item.Version})
	}
	return variables
}

// addVariableSettings fills one variable's settings from the population read.
//
// A variable whose row was not among them keeps nil settings and declares them,
// which objectAvailability does: an object with no settings and no declaration
// would say the repository holds none for it, and that is a claim nobody made.
func (p *designStateProjection) addVariableSettings(object *designStateObject, item SnapshotInventoryItem) {
	if object.object.Identity.ObjectType != designstate.ObjectTypeVariable || object.settingsRead {
		return
	}
	stored, read := p.variableSettings[VariableVersion{OI: item.OI, Version: item.Version}]
	if !read {
		return
	}
	object.settingsRead = true
	object.settingsUnavailable = variableSettingsUnavailableColumns(stored.UnreadColumns())
	object.settingsUnavailable = append(object.settingsUnavailable,
		variableSettingsUnstatedColumns(stored.UnstatedColumns())...)
	object.settingsUnavailable = append(object.settingsUnavailable,
		variableSettingsUnlabelledColumns(stored.UnlabelledColumns())...)
	if !stored.DefaultsRead() {
		object.settingsUnavailable = append(object.settingsUnavailable, designstate.FieldAvailability{
			Path: designstate.PathVariableSettingsDefaults, State: designstate.NotInSource,
			Reason: "this repository schema has no E_DEFAULT_VALUE table or no column behind the value, so it stores no default value the collection could report",
		})
	}
	object.object.VariableSettings = p.designStateVariableSettings(stored)
}

// designStateVariableSettings regroups one row's settings into the contract's
// vocabulary.
//
// A group with nothing stated is left out rather than emitted empty, and so is
// the whole structure: every member is a pointer precisely so that a stated
// value and an unstated one are different documents, and an empty group would
// be a third thing that is neither.
func (p *designStateProjection) designStateVariableSettings(
	stored VariableSettings) *designstate.VariableSettings {

	settings := &designstate.VariableSettings{}

	typeSettings := designstate.VariableTypeSettings{
		DataType: settingText(stored.Type.ElementDataType),
		VariableTypeSettingsFields: designstate.VariableTypeSettingsFields[int64]{
			LanguageDependent:    settingText(stored.Type.LanguageDependent),
			CanSetSystemVariable: settingText(stored.Type.CanSetSystemVariable),
			MultiValued:          settingText(stored.MultiValued),
			ArrayType:            settingText(stored.Type.ArrayType),
			ArrayMax:             settingCount(stored.Type.ArrayMax),
			ArrayReset:           settingText(stored.Type.ArrayReset),
			ResetName:            settingText(stored.Type.ResetName),
			IsCASResource:        settingText(stored.Type.IsCASResource),
			ShowToUsers:          settingText(stored.ShowToUsers),
		},
	}
	settings.Type = designstate.SettingsGroup(typeSettings)

	format := designstate.VariableFormatSettings{
		FormatType:            settingText(stored.Format.FormatType),
		FormatString:          settingText(stored.Format.FormatString),
		Digits:                settingCount(stored.Format.Digits),
		ThousandsSymbol:       settingCharacter(stored.Format.ThousandsSymbol),
		DecimalSymbol:         settingCharacter(stored.Format.DecimalSymbol),
		ZeroFormat:            settingText(stored.Format.ZeroFormat),
		ZeroString:            settingText(stored.Format.ZeroString),
		NegativeFormat:        settingText(stored.Format.NegativeFormat),
		CurrencySymbol:        settingText(stored.Format.CurrencySymbol),
		UseLocaleSymbol:       settingText(stored.Format.UseLocaleSymbol),
		CurrencyAfterNumber:   settingText(stored.Format.CurrencyAfterNumber),
		CurrencyAfterNegative: settingText(stored.Format.CurrencyAfterNegative),
		CurrencyInParentheses: settingText(stored.Format.CurrencyInParentheses),
		UseLegacyBehavior:     settingText(stored.Format.UseLegacyBehavior),
		ConvertYen:            settingText(stored.Format.ConvertYen),
	}
	settings.Format = designstate.SettingsGroup(format)

	calculation := designstate.VariableCalculationSettings{
		Method: settingText(stored.Calculation.Method),
		// The one member here no column states directly. FormulaFlag is the
		// format's own derivation from the stored body, and it is empty rather
		// than false on a schema that did not return FORMULA_TEXT, so an unread
		// column stays declared instead of publishing a confident answer.
		VariableCalculationSettingsFields: designstate.VariableCalculationSettingsFields{
			IsFormula:   settingText(stored.FormulaFlag()),
			ComputeName: settingText(stored.Calculation.ComputeName),
			NoBreak:     settingText(stored.Calculation.NoBreak),
			ComposeLate: settingText(stored.Calculation.ComposeLate),
			TraceLevel:  settingText(stored.Calculation.TraceLevel),
			WatchLevel:  settingText(stored.Calculation.WatchLevel),
		},
		ComputeTime: settingText(stored.Calculation.ComputeTime),
		PostSort:    settingText(stored.Calculation.PostSort),
	}
	settings.Calculation = designstate.SettingsGroup(calculation)

	validation := designstate.VariableValidationSettings{
		Type:      settingText(stored.Validation.Type),
		Action:    settingText(stored.Validation.Action),
		Validate1: settingText(stored.Validation.Validate1),
		Validate2: settingText(stored.Validation.Validate2),
	}
	if oi := settingCount(stored.Validation.FunctionOI); oi != nil && *oi != 0 {
		validation.Function = refPointer(p.reference(designstate.ObjectTypeFunction, *oi, "",
			designstate.ObjectPath(designstate.PathVariableSettingsValidationFunctionName)))
	}
	settings.Validation = designstate.SettingsGroup(validation)

	lookup := designstate.VariableLookupSettings{
		AutoLookup: settingText(stored.Lookup.AutoLookup),
		Type:       settingText(stored.Lookup.Type),
		Action:     settingText(stored.Lookup.Action),
	}
	settings.Lookup = designstate.SettingsGroup(lookup)

	placeholder := designstate.VariablePlaceholderSettings{
		ImportType:    settingText(stored.Placeholder.ImportType),
		ImportUnique:  settingText(stored.Placeholder.ImportUnique),
		ImportHasVars: settingText(stored.Placeholder.ImportHasVars),
		// Import keep is a count in the stored declaration rather than an
		// enumeration, which is why internal/payload holds no table for it and
		// the contract carries it as a number on both sides.
		ImportKeep:      settingCount(stored.Placeholder.ImportKeepCode),
		DontConvertHTML: settingText(stored.Placeholder.DontConvertHTML),
	}
	settings.Placeholder = designstate.SettingsGroup(placeholder)

	interactive := designstate.VariableInteractiveSettings{
		Interview:            settingText(stored.Interactive.Interview),
		LiveSelection:        settingText(stored.Interactive.LiveSelection),
		MinSelectionsAllowed: settingCount(stored.Interactive.MinSelectionsAllowed),
		MaxSelectionsAllowed: settingCount(stored.Interactive.MaxSelectionsAllowed),
		LiveCaption:          settingText(stored.Interactive.LiveCaption),
		DefaultEntryMask:     settingText(stored.Interactive.DefaultEntryMask),
		ExcludeDataSheet:     settingText(stored.Interactive.ExcludeDataSheet),
	}
	settings.Interactive = designstate.SettingsGroup(interactive)

	privacy := designstate.VariablePrivacySettings{
		MaskChar: settingText(stored.Privacy.MaskChar),
		MaskAll:  settingText(stored.Privacy.MaskAll),
	}
	settings.Privacy = designstate.SettingsGroup(privacy)

	// A default entry is a row of its own, keyed by sequence and language, so
	// the collection is carried in stored order and nothing is inferred from
	// its length. REF_OI zero is the neutral entry: E_LANGUAGE's placeholder
	// row at OI zero exists for it, and the package stores the same zero for
	// the entry that applies to no language.
	for _, entry := range stored.Defaults {
		settings.Defaults = append(settings.Defaults, designstate.VariableDefaultValue{
			Sequence: entry.Seq, LanguageOI: entry.LanguageOI, Value: entry.Value,
		})
	}

	return designstate.SettingsGroup(*settings)
}

// settingText states a value the row holds and nothing for a value it does not.
//
// The distinction between an unstated member and an empty one is not made here
// and does not need to be: the repository's own row reader drops a column that
// holds nothing, so an empty string at this point is a column with no value,
// which is the same fact as the member being unstated.
func settingText(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	copied := value
	return &copied
}

// settingCharacter preserves a whitespace character as a value. A thousands
// separator is allowed to be a space, so the general text helper's trim-based
// empty check would turn a stored separator into an absent member.
func settingCharacter(value string) *string {
	if value == "" {
		return nil
	}
	copied := value
	return &copied
}

// settingCount states a numeric member. A value the repository stores as
// something other than a number is reported as nothing rather than as zero:
// zero is a legitimate array maximum and a legitimate digit count, so coercing
// an unreadable value to it would publish a setting nobody stored.
func settingCount(value string) *int64 {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	count, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return nil
	}
	return &count
}

// variableSettingsUnavailable is what a repository still cannot say about a
// variable once its whole row has been read.
//
// Each is declared rather than left absent, because an absent member the
// document does not name is a claim that the variable genuinely has no such
// setting. They are narrow declarations inside an otherwise available group,
// which keeps the comparison honest about the members it can still answer.
//
// # Why these four are not-in-source, and why is_formula is not among them
//
// Four members have no column of their own in E_VARIABLE. Not-decoded says the
// source carries the field and this build does not read it, and a member with
// nothing behind it is not waiting on a reader, so these are not-in-source.
// Only a member the row can still answer belongs inside the comparison
// ceiling.
//
// is-a-formula varies with FORMULA_TEXT, so it is not one of these and is not
// declared here: the settings read returns that column and the projection
// publishes the flag derived from it. A schema that does not return the column
// still declares the member, through variableSettingsPaths, on the object it
// could not be read for.
func variableSettingsUnavailable() []designstate.FieldAvailability {
	const prefix = "objects[].variable_settings."
	return []designstate.FieldAvailability{
		{Path: prefix + "calculation.uses_checksum_system_variables", State: designstate.NotInSource,
			Reason: "no E_VARIABLE column carries a uses-checksum-system-variables flag - ENABLECHECKSUM is a MESSAGE and PAGETEMPLATE column, not a variable one"},
		{Path: prefix + "format.leading_zero", State: designstate.NotInSource,
			Reason: "E_VARIABLE has FORMATZERO for zero-format and no leading-zero column; the schema's one LEADINGZERO column belongs to REGIONAL_SETTINGS, which is a locale object rather than a variable setting"},
		{Path: prefix + "interactive.custom_options", State: designstate.NotInSource,
			Reason: "no E_VARIABLE column carries the live custom-options count"},
		{Path: prefix + "lookup.sorted", State: designstate.NotInSource,
			Reason: "E_VARIABLE has no lookups-sorted column - LOOKUPTYPE is the lookup-kind enumeration and E_VAR_X_LOOKUP holds the lookup rows themselves with no sort flag"},
	}
}

// variableSettingsUnstatedColumns declares the members whose columns store no
// value in this row.
//
// The column list comes from designmodel.VariableScalars.UnstatedColumns. What
// is decided here is only how the fact is published: as a per-object
// declaration, because it is a property of one row rather than of the
// repository, and as designstate.NotStated rather than as a value, because the
// column stores no value while a package carries the format default for the
// same member. Publishing an empty member instead would report a difference
// against every package on fields no designer is able to change.
func variableSettingsUnstatedColumns(columns []string) []designstate.FieldAvailability {
	entries := make([]designstate.FieldAvailability, 0, len(columns))
	for _, column := range columns {
		path, ok := variableSettingsPaths[column]
		if !ok {
			continue
		}
		entries = append(entries, designstate.FieldAvailability{
			Path: path, State: designstate.NotStated,
			Reason: "this column stores no value, so the member is unset; a package carries the format default",
		})
	}
	return entries
}

// variableSettingsUnlabelledColumns declares each enumerated member whose stored
// code the format table cannot name.
//
// The package CLI declares the same leaves with the same reason, because it reads
// the same ordinals and finds no label for them. Declaring the leaf rather than
// omitting it is what keeps the two documents in agreement: an omission would
// say the variable has no such setting, and a diff would then report a
// difference that is only a gap in the format's names.
func variableSettingsUnlabelledColumns(columns []string) []designstate.FieldAvailability {
	entries := make([]designstate.FieldAvailability, 0, len(columns))
	for _, column := range columns {
		path, ok := variableSettingsPaths[column]
		if !ok {
			continue
		}
		entries = append(entries, designstate.FieldAvailability{
			Path: path, State: designstate.NotDecoded, Reason: payload.UndecodedVariableLeafReason,
		})
	}
	return entries
}

// variableSettingsUnavailableColumns preserves the contract's absence rules when
// an older repository schema omits a column that this read knows how to use. A
// returned empty column is a source value and may resolve an enumeration's zero;
// only a column absent from the result is not-decoded.
func variableSettingsUnavailableColumns(columns []string) []designstate.FieldAvailability {
	entries := make([]designstate.FieldAvailability, 0, len(columns))
	for _, column := range columns {
		path, ok := variableSettingsPaths[column]
		if !ok {
			continue
		}
		entries = append(entries, designstate.FieldAvailability{
			Path: path, State: designstate.NotDecoded,
			Reason: "the E_VARIABLE schema did not return " + column + ", so this member was not read",
		})
	}
	return entries
}

// variableSettingsPaths maps a settings column onto the contract member it
// fills. It is one map rather than one per caller because a column that gains a
// declaration for one reason must gain it for the other too: a member missing
// here is silently undeclarable, which is the one failure this whole mechanism
// exists to prevent.
var variableSettingsPaths = map[string]string{
	"ELEMDATATYPE":       "variable_settings.type.data_type",
	"LANGUAGEDEPENDENT":  "variable_settings.type.language_dependent",
	"CANSETSYSTEMVAR":    "variable_settings.type.can_set_system_variable",
	"MULTIVALUED":        "variable_settings.type.multi_valued",
	"ARRAYTYPE":          "variable_settings.type.array_type",
	"ARRAYMAX":           "variable_settings.type.array_max",
	"ARRAYRESET":         "variable_settings.type.array_reset",
	"RESETNAME":          "variable_settings.type.reset_name",
	"ISCASRESOURCE":      "variable_settings.type.is_cas_resource",
	"SHOWTOUSERS":        "variable_settings.type.show_to_users",
	"FORMATTYPE":         "variable_settings.format.format_type",
	"FORMATSTRING":       "variable_settings.format.format_string",
	"FORMAT_DIGITS":      "variable_settings.format.digits",
	"FORMAT_K_SYMBOL":    "variable_settings.format.thousands_symbol",
	"FORMAT_D_SYMBOL":    "variable_settings.format.decimal_symbol",
	"FORMATZERO":         "variable_settings.format.zero_format",
	"ZEROSTRING":         "variable_settings.format.zero_string",
	"FORMATNEG":          "variable_settings.format.negative_format",
	"CURRENCY_SYMBOL":    "variable_settings.format.currency_symbol",
	"USE_LOCALE_SYMBOL":  "variable_settings.format.use_locale_symbol",
	"CURRENCY_AFTER_NUM": "variable_settings.format.currency_after_number",
	"CURRENCY_AFTER_NEG": "variable_settings.format.currency_after_negative",
	"CURRENCY_IN_PAREN":  "variable_settings.format.currency_in_parentheses",
	"BCONVYEN":           "variable_settings.format.convert_yen",
	"USE_LEGACY_BEHAVIO": "variable_settings.format.use_legacy_behavior",
	"VALCALCMETHOD":      "variable_settings.calculation.method",
	"FORMULA_TEXT":       "variable_settings.calculation.is_formula",
	"COMPUTETIME":        "variable_settings.calculation.compute_time",
	"COMPTIME_POSTSORT":  "variable_settings.calculation.post_sort",
	"COMPUTENAME":        "variable_settings.calculation.compute_name",
	"NOBREAK":            "variable_settings.calculation.no_break",
	"LATECOMPOSE":        "variable_settings.calculation.late_compose",
	"TRACELEVEL":         "variable_settings.calculation.trace_level",
	"WATCHLEVEL":         "variable_settings.calculation.watch_level",
	"VALIDTYPE":          "variable_settings.validation.type",
	"VALIDACTION":        "variable_settings.validation.action",
	"VALIDATE1":          "variable_settings.validation.validate_1",
	"VALIDATE2":          "variable_settings.validation.validate_2",
	"VALFUNC_OI":         "variable_settings.validation.function",
	"AUTOLOOKUP":         "variable_settings.lookup.auto_lookup",
	"LOOKUPTYPE":         "variable_settings.lookup.type",
	"LOOKUPACTION":       "variable_settings.lookup.action",
	"IMPORTTYPE":         "variable_settings.placeholder.import_type",
	"IMPORTUNIQUE":       "variable_settings.placeholder.import_unique",
	"IMPORTHASVARS":      "variable_settings.placeholder.import_has_vars",
	"IMPORTKEEP":         "variable_settings.placeholder.import_keep",
	"DONT_CONVERT_HTML":  "variable_settings.placeholder.dont_convert_html",
	"BLIVEINTERVIEW":     "variable_settings.interactive.interview",
	"ELIVESELECT":        "variable_settings.interactive.live_selection",
	"MINSELECT":          "variable_settings.interactive.min_selections_allowed",
	"MAXSELECT":          "variable_settings.interactive.max_selections_allowed",
	"FORMMASK":           "variable_settings.interactive.default_entry_mask",
	"DESIGNCAPTION":      "variable_settings.interactive.live_caption",
	"EXCLDATASHEET":      "variable_settings.interactive.exclude_data_sheet",
	"PRIV_MASK_CHAR":     "variable_settings.privacy.mask_char",
	"PRIV_MASK_ALL":      "variable_settings.privacy.mask_all",
}
