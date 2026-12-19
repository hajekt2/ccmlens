package exstream

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// VariableVersion names the exact stored version selected by the snapshot.
type VariableVersion = designmodel.VariableVersion

// VariableSettings is the existing public settings projection. Entity read
// rules live in designmodel; enumeration labels remain shared format vocabulary.
type VariableSettings struct {
	Type        VariableType
	Format      VariableFormat
	Calculation VariableCalculation
	Validation  VariableValidation
	Lookup      VariableLookup
	Placeholder VariablePlaceholder
	Interactive VariableInteractive
	Privacy     VariablePrivacy
	// Defaults are the stored default values in stored order. They are read
	// beside the row rather than out of it: the collection lives in
	// E_DEFAULT_VALUE, one row per sequence and language.
	Defaults                                          []VariableDefaultSetting
	ShowToUsers, MultiValued                          string
	unreadColumns, unstatedColumns, unlabelledColumns []string
	formulaFlag                                       string
	// defaultsRead records that this schema was asked for the collection and
	// could answer. It is separate from Defaults being empty because a schema
	// without E_DEFAULT_VALUE has to declare the absence rather than publish a
	// variable that looks like it stores no default.
	defaultsRead bool
}

// VariableDefaultSetting is one stored default value of a variable.
type VariableDefaultSetting struct {
	Seq        int64
	LanguageOI int64
	Value      string
}

// DefaultsRead reports whether this schema states the default collection at
// all. A caller that asked for it and got false declares the path instead of
// reading the empty collection as "this variable stores no default".
func (s VariableSettings) DefaultsRead() bool { return s.defaultsRead }

func (s VariableSettings) FormulaFlag() string     { return s.formulaFlag }
func (s VariableSettings) UnreadColumns() []string { return append([]string(nil), s.unreadColumns...) }
func (s VariableSettings) UnstatedColumns() []string {
	return append([]string(nil), s.unstatedColumns...)
}

// UnlabelledColumns lists the enumerated columns that store a code no format
// table names. Their values are absent from the projection, and the caller
// declares each one rather than dropping it silently.
func (s VariableSettings) UnlabelledColumns() []string {
	return append([]string(nil), s.unlabelledColumns...)
}

// VariableSettingsByVersion formats the model's bounded exact-version batch.
// It does not perform SQL enrichment or reinterpret a map of display strings.
func VariableSettingsByVersion(ctx context.Context, model *designmodel.Model, variables []VariableVersion) (map[VariableVersion]VariableSettings, designmodel.LoadStats, error) {
	rows, stats, err := model.VariableSettingsByVersion(ctx, variables)
	if err != nil {
		return nil, stats, err
	}
	// The default values are one collection in one table, so they are one more
	// bounded batch rather than a query per variable. Reading them here rather
	// than at each caller keeps the whole population's settings one answer:
	// `app state` and a document scope both call this function.
	defaults, readable, defaultStats, err := model.VariableDefaultValuesByVersion(ctx, variables)
	if err != nil {
		return nil, defaultStats, err
	}
	stats.Statements += defaultStats.Statements
	stats.Batches += defaultStats.Batches
	stats.RowsRead += defaultStats.RowsRead
	stats.PhysicalSchemaStatements += defaultStats.PhysicalSchemaStatements
	result := make(map[VariableVersion]VariableSettings, len(rows))
	for key, scalar := range rows {
		settings := projectVariableSettings(scalar)
		settings.defaultsRead = readable
		for _, entry := range defaults[key] {
			settings.Defaults = append(settings.Defaults, VariableDefaultSetting{
				Seq: entry.Seq, LanguageOI: entry.LanguageOI, Value: entry.Value,
			})
		}
		result[key] = settings
	}
	return result, stats, nil
}

func variableScalarLabel(scalar designmodel.VariableScalars, column string) string {
	code, present := scalar.EnumCode(column, variableSharedEnumFields[column] == "boolean")
	if !present {
		return ""
	}
	return variableEnumLabel(column, code)
}

// projectVariableSettings builds the description/state DTOs with their label
// and omission policies.
func projectVariableSettings(scalar designmodel.VariableScalars) VariableSettings {
	text := scalar.Text
	label := func(column string) string { return variableScalarLabel(scalar, column) }
	formula := ""
	if scalar.Present("FORMULA_TEXT") {
		code := uint32(0)
		if scalar.HasFormula {
			code = 1
		}
		formula = payload.VariableSettingLabel("boolean", code)
	}
	settings := VariableSettings{
		unreadColumns: scalar.UnreadColumns(), unstatedColumns: scalar.UnstatedColumns(),
		unlabelledColumns: unlabelledEnumColumns(scalar), formulaFlag: formula,
		Type: VariableType{
			ElementDataTypeCode: text("ELEMDATATYPE"), ElementDataType: label("ELEMDATATYPE"),
			IsArray: scalar.IsArray, MultivaluedCode: text("MULTIVALUED"),
			ArrayTypeCode: text("ARRAYTYPE"), ArrayType: label("ARRAYTYPE"), ArrayMax: text("ARRAYMAX"),
			ArrayResetCode: text("ARRAYRESET"), ArrayReset: label("ARRAYRESET"), ResetName: text("RESETNAME"),
			MinSelect: text("MINSELECT"), MaxSelect: text("MAXSELECT"),
			LanguageDependentCode: text("LANGUAGEDEPENDENT"), LanguageDependent: label("LANGUAGEDEPENDENT"),
			CanSetSystemVariableCode: text("CANSETSYSTEMVAR"), CanSetSystemVariable: label("CANSETSYSTEMVAR"),
			LanguageLayerOptions: text("LANG_LAYER_OPTIONS"), IsCASResourceCode: text("ISCASRESOURCE"), IsCASResource: label("ISCASRESOURCE"),
		},
		Format: VariableFormat{
			FormatTypeCode: text("FORMATTYPE"), FormatType: label("FORMATTYPE"), FormatString: text("FORMATSTRING"),
			DisplayString: text("DISPLAYSTRING"), Digits: text("FORMAT_DIGITS"),
			ThousandsSymbol: scalar.Character("FORMAT_K_SYMBOL"), DecimalSymbol: scalar.Character("FORMAT_D_SYMBOL"),
			ZeroFormatCode: text("FORMATZERO"), ZeroFormat: label("FORMATZERO"), ZeroString: text("ZEROSTRING"),
			NegativeFormatCode: text("FORMATNEG"), NegativeFormat: label("FORMATNEG"), CurrencySymbol: text("CURRENCY_SYMBOL"),
			CurrencyPositionCode: text("CURRENCY_POSITION"), UseLocaleSymbolCode: text("USE_LOCALE_SYMBOL"), UseLocaleSymbol: label("USE_LOCALE_SYMBOL"),
			CurrencyAfterNumberCode: text("CURRENCY_AFTER_NUM"), CurrencyAfterNumber: label("CURRENCY_AFTER_NUM"),
			CurrencyAfterNegativeCode: text("CURRENCY_AFTER_NEG"), CurrencyAfterNegative: label("CURRENCY_AFTER_NEG"),
			CurrencyInParenthesesCode: text("CURRENCY_IN_PAREN"), CurrencyInParentheses: label("CURRENCY_IN_PAREN"),
			ConvertYenCode: text("BCONVYEN"), ConvertYen: label("BCONVYEN"),
			UseLegacyBehaviorCode: text("USE_LEGACY_BEHAVIO"), UseLegacyBehavior: label("USE_LEGACY_BEHAVIO"),
		},
		Calculation: VariableCalculation{
			MethodCode: text("VALCALCMETHOD"), Method: label("VALCALCMETHOD"), HasFormula: scalar.HasFormula,
			FormulaText: text("FORMULA_TEXT"), HasCompiledFormula: scalar.HasCompiledFormula,
			ComputeTimeCode: text("COMPUTETIME"), ComputeTime: label("COMPUTETIME"),
			PostSortCode: text("COMPTIME_POSTSORT"), PostSort: label("COMPTIME_POSTSORT"), ComputeName: text("COMPUTENAME"),
			NoBreakCode: text("NOBREAK"), NoBreak: label("NOBREAK"), ComposeLateCode: text("LATECOMPOSE"), ComposeLate: label("LATECOMPOSE"),
			TraceLevelCode: text("TRACELEVEL"), TraceLevel: label("TRACELEVEL"), WatchLevelCode: text("WATCHLEVEL"), WatchLevel: label("WATCHLEVEL"),
			FunctionCalls: extractFunctionCalls(text("FORMULA_TEXT")),
		},
		Validation: VariableValidation{
			TypeCode: text("VALIDTYPE"), Type: label("VALIDTYPE"), ActionCode: text("VALIDACTION"), Action: label("VALIDACTION"),
			Validate1: text("VALIDATE1"), Validate2: text("VALIDATE2"), FunctionOI: text("VALFUNC_OI"),
		},
		Lookup: VariableLookup{
			AutoLookupCode: text("AUTOLOOKUP"), AutoLookup: label("AUTOLOOKUP"), TypeCode: text("LOOKUPTYPE"), Type: label("LOOKUPTYPE"),
			ActionCode: text("LOOKUPACTION"), Action: label("LOOKUPACTION"), KeyVariableOI: text("LOOKUPKEY_OI"), OutputVariableOI: text("LOOKUPOUT_OI"),
		},
		Placeholder: VariablePlaceholder{
			ImportTypeCode: text("IMPORTTYPE"), ImportType: label("IMPORTTYPE"), ImportUniqueCode: text("IMPORTUNIQUE"), ImportUnique: label("IMPORTUNIQUE"),
			ImportHasVarsCode: text("IMPORTHASVARS"), ImportHasVars: label("IMPORTHASVARS"), ImportKeepCode: text("IMPORTKEEP"),
			ImportKeep: variableEnumLabel("IMPORTKEEP", text("IMPORTKEEP")), ImportEncodingOI: text("IMPORT_ENCODING_OI"),
			PlaceholderFileOI: text("PLACEHOLDERFILE_OI"), PlaceholderProdOI: text("PLACEHOLDERPROD_OI"), PlaceholderLayoutFileOI: text("PH_LAYOUT_FILE_OI"),
			PlaceholderIOTimeCode: text("PH_IOTIME"), PDFPagesCode: text("PDF_PAGES"), PDFPageNumberVariableOI: text("PDFPAGENUM_VAR_OI"),
			WebViewPlaceholderTypeCode: text("WVPLACEHOLDERTYPE"), WebViewScopeCode: text("WVSCOPE"), DontConvertHTMLCode: text("DONT_CONVERT_HTML"), DontConvertHTML: label("DONT_CONVERT_HTML"),
		},
		Interactive: VariableInteractive{
			InterviewCode: text("BLIVEINTERVIEW"), Interview: label("BLIVEINTERVIEW"), LiveSelectionCode: text("ELIVESELECT"), LiveSelection: label("ELIVESELECT"),
			MinSelectionsAllowed: text("MINSELECT"), MaxSelectionsAllowed: text("MAXSELECT"), LiveCaption: text("DESIGNCAPTION"),
			DefaultEntryMask: text("FORMMASK"), ExcludeDataSheetCode: text("EXCLDATASHEET"), ExcludeDataSheet: label("EXCLDATASHEET"),
		},
		Privacy: VariablePrivacy{
			MaskCode: text("PRIV_MASK"), MaskCharCode: text("PRIV_MASK_CHAR"), MaskChar: scalar.Character("PRIV_MASK_CHAR"),
			MaskAllCode: text("PRIV_MASK_ALL"), MaskAll: label("PRIV_MASK_ALL"),
		},
		ShowToUsers: label("SHOWTOUSERS"), MultiValued: label("MULTIVALUED"),
	}
	settings.Placeholder.IsPlaceholderCandidate = hasAnyValue(settings.Placeholder.ImportTypeCode,
		settings.Placeholder.PlaceholderFileOI, settings.Placeholder.PlaceholderProdOI, settings.Placeholder.PlaceholderLayoutFileOI,
		settings.Placeholder.PDFPagesCode, settings.Placeholder.WebViewPlaceholderTypeCode)
	return settings
}
