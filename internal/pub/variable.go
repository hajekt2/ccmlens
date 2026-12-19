package pub

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// The variable record opens its plain field region with three enum codes, one
// word each, in this order:
//
//	u32 data_type     // enumDataType
//	u32 calc_method   // enumVariableCalcMethod
//	u32 compute_time  // enumComputeTime
//
// Each code is the ordinal of the matching value in the stored DTD
// enumeration, `ExstreamObjectAndContent.dtd`. The labels are not defined here:
// the design repository stores the same three enumerations in its own columns,
// so `payload` owns them for both readers and this file owns only where the
// codes sit in the record. See `internal/payload/varsettings.go` for which
// dialect the labels follow and why.
//
// Formula variables are exactly the variables that carry compiled code: calc
// method `formula` and a non-empty block 0x89 coincide.
//
// A code outside its table is reported as absent rather than guessed, so a
// package version this reader does not cover reports an absent value rather
// than a wrong one.
const (
	variableDataTypeOffset    = 0
	variableCalcMethodOffset  = 4
	variableComputeTimeOffset = 8
	// variableSettingsSize is the region the three codes occupy.
	variableSettingsSize = 12
)

// The post-sort compute time is the fourth setting, and it is not in that
// region. The stored layout places only the first three consecutively; the
// post-sort setting follows the counted page-range list.
//
// It sits roughly fifty fields after the first three, still ahead of the first
// block, behind several strings and counted arrays. Its distance from the start
// of the record therefore varies per variable, and no fixed forward offset can
// reach it.
//
// It follows the counted page-range list. The stored format has two
// archive-mode forms: ten or thirteen words before the first block. Walk the
// remainder forward to that list's end, then require the archive mode's exact
// tail length and its reserved zero words. The same archive flag selects the
// plain character width and these extra words. An unbounded remainder reports no
// post-sort setting.
const (
	// The archive-mode form adds conversion mask, convert yen, and import-user
	// encoding words at positions established for version 1606070.
	variableTailSize         = 40
	variableExtendedTailSize = 52
	// variableValidationFunctionBackOffset is the one plain word immediately
	// before block 0x7d. The block run proves both ends of this position.
	variableValidationFunctionBackOffset = 4
	// variableProvenFieldsVersion is the Design Manager generation whose
	// variable-field layout places the three fields below. Older packages may
	// have a compatible-looking record, but this reader does not read these
	// positions as the same fields there.
	variableProvenFieldsVersion uint32 = 1606070
)

// variableSettings combines the four top-level enum fields with the grouped
// settings read from the rest of the same record.
type variableSettings struct {
	dataType    string
	calcMethod  string
	computeTime string
	postSort    string
	details     *VariableSettings
}

func readVariableSettingsFor(data []byte, row catalogRow, wide bool,
	functionNames map[uint32]string, publishProvenFields bool, bound int) (variableSettings, bool) {
	plainStart, ok := variablePlainStart(data, row)
	if !ok || plainStart+variableSettingsSize > len(data) {
		return variableSettings{}, false
	}
	limit := plainStart + maxVariablePlainSpan
	if bound > plainStart && bound < limit {
		limit = bound
	}
	run, ok := findObjectRun(data, plainStart, limit, variableFirstBlock, variableVersion)
	if !ok {
		return variableSettings{}, false
	}
	settings := variableSettings{
		dataType:    payload.EnumOrdinalLabel(payload.VariableDataTypes, u32(data, plainStart+variableDataTypeOffset)),
		calcMethod:  payload.EnumOrdinalLabel(payload.VariableCalcMethods, u32(data, plainStart+variableCalcMethodOffset)),
		computeTime: payload.EnumOrdinalLabel(payload.VariableComputeTimes, u32(data, plainStart+variableComputeTimeOffset)),
	}
	settings.details, settings.postSort = readVariableDetails(data, plainStart, run, wide, functionNames, publishProvenFields)
	return settings, true
}

const (
	variableDataValueVersion    = 0x6A
	variableDataValueFirstBlock = 0x68
	variableDataValueLastBlock  = 0x69
	variableDefaultVersion      = 0x67
	maxVariableNestedItems      = 1 << 20
)

type variableCursor struct {
	data  []byte
	at    int
	limit int
	wide  bool
	ok    bool
}

func newVariableCursor(data []byte, at, limit int, wide bool) *variableCursor {
	return &variableCursor{data: data, at: at, limit: limit, wide: wide, ok: at >= 0 && at <= limit && limit <= len(data)}
}

func (cursor *variableCursor) word() uint32 {
	if !cursor.ok || cursor.at+4 > cursor.limit {
		cursor.ok = false
		return 0
	}
	value := u32(cursor.data, cursor.at)
	cursor.at += 4
	return value
}

func (cursor *variableCursor) byte() byte {
	if !cursor.ok || cursor.at+1 > cursor.limit {
		cursor.ok = false
		return 0
	}
	value := cursor.data[cursor.at]
	cursor.at++
	return value
}

func (cursor *variableCursor) skipBytes(count int) {
	if count < 0 || count > cursor.limit-cursor.at {
		cursor.ok = false
		return
	}
	cursor.at += count
}

func (cursor *variableCursor) skipCharacters(count uint32) {
	width := 1
	if cursor.wide {
		width = 2
	}
	if count > uint32((cursor.limit-cursor.at)/width) {
		cursor.ok = false
		return
	}
	cursor.at += int(count) * width
}

func (cursor *variableCursor) text() string {
	if !cursor.ok {
		return ""
	}
	value, next, ok := readEncodedString(cursor.data, cursor.at)
	if !ok || next > cursor.limit {
		cursor.ok = false
		return ""
	}
	cursor.at = next
	return value
}

func (cursor *variableCursor) character() string {
	width := 1
	if cursor.wide {
		width = 2
	}
	if !cursor.ok || cursor.at+width > cursor.limit {
		cursor.ok = false
		return ""
	}
	var value uint16
	if width == 1 {
		value = uint16(cursor.data[cursor.at])
	} else {
		value = binary.LittleEndian.Uint16(cursor.data[cursor.at:])
	}
	cursor.at += width
	return variableCharacter(value)
}

// skipDataValue walks the nested value object used for validation bounds and
// page ranges. Its own version and contiguous block run beginning at 0x68
// provide both anchors. Version 0x6a records occur with either 0x69 or 0x6a as
// their last stored block, so both stored forms are accepted and the first
// complete run at the current value is used. The type-specific bytes between
// the anchors are not decoded. Only the all-empty type is projected as a known
// empty string.
func (cursor *variableCursor) skipDataValue() *string {
	if !cursor.ok || cursor.at+5 > cursor.limit || u32(cursor.data, cursor.at) != variableDataValueVersion {
		cursor.ok = false
		return nil
	}
	start := cursor.at
	var run objectRun
	found := false
	for _, lastBlock := range [...]uint32{0x69, variableDataValueVersion} {
		candidate, ok := findObjectRun(cursor.data, start+5, cursor.limit, variableDataValueFirstBlock, lastBlock)
		if ok && (!found || candidate.first < run.first) {
			run = candidate
			found = true
		}
	}
	if !found {
		cursor.ok = false
		return nil
	}
	typeCode := cursor.data[start+4]
	cursor.at = run.end
	if typeCode == 9 && run.first == start+9 && u32(cursor.data, start+5) == 0 {
		return stringPtr("")
	}
	return nil
}

// skipVariableDefaultDataValue walks the typed data value embedded in one
// default value. The value writes its one-byte type discriminator, a
// type-specific value, then the fixed 0x68/0x69 block run. This is a positional
// walk of the declared shape; it does not search for a plausible block marker.
func (cursor *variableCursor) skipVariableDefaultDataValue(variableType uint32) {
	if !cursor.ok || cursor.word() != variableDataValueVersion || variableType > 8 {
		cursor.ok = false
		return
	}
	dataType := uint32(cursor.byte())
	if !cursor.ok || dataType != variableType {
		cursor.ok = false
		return
	}
	switch dataType {
	case 0: // string: counted characters in the package width
		count := cursor.word()
		if !cursor.ok || count > maxVariableNestedItems {
			cursor.ok = false
			return
		}
		cursor.skipCharacters(count)
	case 1, 2: // integer and boolean scalar representation
		cursor.word()
	case 5: // currency scalar representation
		cursor.skipBytes(8)
	case 3: // float: the record stores its formatted string
		cursor.text()
	case 4: // date: OLE date double
		cursor.skipBytes(8)
	default:
		cursor.ok = false
		return
	}
	if !cursor.ok {
		return
	}
	for level := uint32(variableDataValueFirstBlock); level <= variableDataValueLastBlock; level++ {
		if cursor.word() != level {
			cursor.ok = false
			return
		}
		length := cursor.word()
		if !cursor.ok || length > uint32(cursor.limit-cursor.at) {
			cursor.ok = false
			return
		}
		cursor.skipBytes(int(length))
	}
	if cursor.word() != objectTerminator {
		cursor.ok = false
	}
}

func readVariableDefaults(cursor *variableCursor, count uint32, variableType uint32) ([]VariableDefaultValue, uint32, bool) {
	if !cursor.ok || count > maxVariableNestedItems {
		return nil, count, false
	}
	if count == 0 {
		return nil, 0, true
	}
	defaults := make([]VariableDefaultValue, 0, count)
	for index := uint32(0); index < count; index++ {
		if cursor.word() != variableDefaultVersion {
			return defaults, count - index, false
		}
		// The default-value record stores a scalar here whose meaning is not
		// established. Consume it only to keep the declared layout.
		cursor.word()
		languageOI := cursor.word()
		cursor.skipVariableDefaultDataValue(variableType)
		sequence := cursor.word()
		value := cursor.text()
		if cursor.word() != objectTerminator || !cursor.ok || !variableTextValid(value) {
			return defaults, count - index, false
		}
		defaults = append(defaults, VariableDefaultValue{Sequence: sequence, LanguageOI: languageOI, Value: value})
	}
	return defaults, 0, cursor.ok
}

func (cursor *variableCursor) skipLookupStrings() {
	count := cursor.word()
	if !cursor.ok || count > maxVariableNestedItems {
		cursor.ok = false
		return
	}
	for range count {
		cursor.text()
		cursor.text()
		cursor.word()
	}
}

func (cursor *variableCursor) skipCodeBlob() {
	if cursor.word() == 0 || !cursor.ok {
		return
	}
	var found codeBlob
	matches := 0
	for _, wide := range [...]bool{false, true} {
		if blob, ok := walkCodeBlob(cursor.data, cursor.at, cursor.limit, wide); ok {
			found = blob
			matches++
		}
	}
	if matches != 1 {
		cursor.ok = false
		return
	}
	cursor.at = found.end
}

func variableLabel(field string, code uint32) *string {
	label := payload.VariableSettingLabel(field, code)
	if label == "" {
		return nil
	}
	return stringPtr(label)
}

func variableBool(code uint32) *string { return variableLabel("boolean", code) }

func variableZeroTestBool(code uint32) *string {
	if code == 0 {
		return stringPtr("false")
	}
	return stringPtr("true")
}

func variableCodeKnown(field string, code uint32) bool {
	return payload.VariableSettingLabel(field, code) != ""
}

func variableTextValid(value string) bool {
	return strings.IndexFunc(value, func(character rune) bool {
		return character < 0x20 && character != '\t' && character != '\n' && character != '\r'
	}) < 0
}

func variableCharacter(value uint16) string {
	if value == 0 {
		return ""
	}
	return string(utf16.Decode([]uint16{value}))
}

func variableBlockWord(data []byte, run objectRun, level uint32) (uint32, bool) {
	span, ok := run.blocks[level]
	if !ok || span.length != 4 || span.payload+4 > len(data) {
		return 0, false
	}
	return u32(data, span.payload), true
}

type variableRemainder struct {
	zeroFormat, negativeFormat                 uint32
	zeroString                                 string
	importType, importUnique, importHasVars    uint32
	importKeep, lookupType, lookupAction       uint32
	computeName                                string
	watchLevel, traceLevel                     uint32
	usesChecksumSystemVariables, lookupsSorted uint32
	postSort, convertYen, showToUsers          uint32
	minSelect, maxSelect, excludeDataSheet     uint32
}

// readVariableRemainder walks through the page-range value and counted local-id
// list, then validates the archive-mode tail against the first block boundary.
func readVariableRemainder(data []byte, at, firstBlock int, isFormula uint32, wide, extendedTailProven bool) (variableRemainder, bool) {
	cursor := newVariableCursor(data, at, firstBlock, wide)
	if isFormula != 0 {
		cursor.skipCodeBlob()
	}
	result := variableRemainder{}
	result.zeroFormat = cursor.word()
	result.zeroString = cursor.text()
	result.negativeFormat = cursor.word()
	result.importType = cursor.word()
	result.importUnique = cursor.word()
	result.importHasVars = cursor.word()
	result.importKeep = cursor.word()
	cursor.word() // lookup key local id, intentionally not published
	cursor.word() // lookup output local id, intentionally not published
	result.lookupType = cursor.word()
	result.lookupAction = cursor.word()
	result.computeName = cursor.text()
	result.watchLevel = cursor.word()
	result.traceLevel = cursor.word()
	result.usesChecksumSystemVariables = cursor.word()
	cursor.word() // placeholder file local id, intentionally not published
	cursor.word() // placeholder test connector local id, intentionally not published
	result.lookupsSorted = cursor.word()
	pageRangeValuePresent := cursor.word()
	cursor.skipDataValue()
	pageRangeCount := cursor.word()
	if !cursor.ok || pageRangeCount > maxVariableNestedItems {
		return variableRemainder{}, false
	}
	for range pageRangeCount {
		cursor.word()
	}
	if !cursor.ok || !variableTextValid(result.zeroString) || !variableTextValid(result.computeName) ||
		!variableCodeKnown("boolean", pageRangeValuePresent) {
		return variableRemainder{}, false
	}
	tailSize := variableTailSize
	if wide {
		if !extendedTailProven {
			return variableRemainder{}, false
		}
		tailSize = variableExtendedTailSize
	}
	if firstBlock-cursor.at != tailSize {
		return variableRemainder{}, false
	}
	result.postSort = cursor.word()
	if cursor.word() != 0 { // reserved conversion-mask slot
		return variableRemainder{}, false
	}
	if tailSize == variableExtendedTailSize {
		cursor.word() // conversion mask, intentionally not published
		result.convertYen = cursor.word()
	}
	if cursor.word() != 0 { // reserved layout-file slot
		return variableRemainder{}, false
	}
	if tailSize == variableExtendedTailSize {
		cursor.word() // import-user encoding local id, intentionally not published
	}
	cursor.word() // placeholder layout-file local id, intentionally not published
	cursor.word() // placeholder I/O time, intentionally not published
	result.showToUsers = cursor.word()
	result.minSelect = cursor.word()
	result.maxSelect = cursor.word()
	result.excludeDataSheet = cursor.word()
	cursor.word() // validation Function reference, resolved separately below
	return result, cursor.ok && cursor.at == firstBlock
}

// readVariableDetails follows the variable record's accepted-version write
// order. The forward walk must consume one exact archive-mode tail before the
// already validated first block. That end-to-end agreement rejects a misplaced
// nested object or a layout from another version.
func readVariableDetails(data []byte, plainStart int, run objectRun, wide bool,
	functionNames map[uint32]string, publishProvenFields bool) (*VariableSettings, string) {
	if run.first-variableTailSize < plainStart+variableSettingsSize {
		return nil, ""
	}
	tailSize := variableTailSize
	if wide && publishProvenFields {
		tailSize = variableExtendedTailSize
	}
	cursor := newVariableCursor(data, plainStart, run.first-tailSize, wide)

	cursor.word() // data type, already projected at the top level
	cursor.word() // calculation method, already projected at the top level
	cursor.word() // compute time, already projected at the top level
	languageDependent := cursor.word()
	noBreak := cursor.word()
	isFormula := cursor.word()
	canSetSystemVariable := cursor.word()
	// The word at this position is not decoded. It is crossed unnamed rather
	// than published under a label the stored values do not support.
	cursor.word()
	// The full name, which every variable fills with its own name. It is the same
	// fact the report already carries as `name`.
	cursor.text()
	// The variable record writes the scalar immediately after the full-name
	// string. It is the late-compose flag; zero is false and every nonzero word
	// is true.
	lateCompose := cursor.word()
	multiValued := cursor.word()
	arrayType := cursor.word()
	arrayMax := cursor.word()
	arrayReset := cursor.word()
	resetName := cursor.text()
	validationType := cursor.word()
	validationAction := cursor.word()
	validate1 := cursor.skipDataValue()
	validate2 := cursor.skipDataValue()
	formatType := cursor.word()
	formatString := cursor.text()
	digits := cursor.word()
	leadingZero := cursor.word()
	thousands := cursor.character()
	decimal := cursor.character()

	// The auto-lookup scalar sits after the decimal character and before the
	// lookup-string collection. A zero check makes zero false and every nonzero
	// word true.
	autoLookup := cursor.word()
	cursor.skipLookupStrings()
	// How many variables reference this one. Zero in stored data, so a
	// non-zero value's meaning is not established.
	cursor.word()
	defaultValueCount := cursor.word()
	if !cursor.ok || defaultValueCount > maxVariableNestedItems {
		return nil, ""
	}
	defaults, defaultsUnavailable, ok := readVariableDefaults(cursor, defaultValueCount, u32(data, plainStart))
	defaultCount := uint32Ptr(defaultValueCount)
	partialDefaults := func() *VariableSettings {
		settings := &VariableSettings{Defaults: defaults, DefaultsDeclared: defaultCount}
		if defaultsUnavailable != 0 {
			settings.DefaultsUnavailable = uint32Ptr(defaultsUnavailable)
		}
		return settings
	}
	if !ok {
		return partialDefaults(), ""
	}
	remainder, ok := readVariableRemainder(data, cursor.at, run.first, isFormula, wide, publishProvenFields)
	if !ok {
		// The default collection is independently framed and proven even on a
		// package generation whose later plain fields this build cannot walk.
		// Preserve those proven entries as a partial settings object instead of
		// discarding them with the unrelated remainder fields.
		return partialDefaults(), ""
	}
	postSort := payload.EnumOrdinalLabel(payload.VariableComputeTimes, remainder.postSort)

	liveSelection, liveSelectionOK := variableBlockWord(data, run, 0x7D)
	liveCustomOptions, liveCustomOptionsOK := variableBlockWord(data, run, 0x7E)
	liveInterview, liveInterviewOK := variableBlockWord(data, run, 0x7F)
	formMask, _, formMaskOK := run.blockString(data, 0x80)
	liveCaption, _, liveCaptionOK := run.blockString(data, 0x82)
	useLegacyBehavior, useLegacyBehaviorOK := variableBlockWord(data, run, 0x84)
	dontConvertHTML, dontConvertHTMLOK := variableBlockWord(data, run, 0x8B)
	isCASResource, isCASResourceOK := variableBlockWord(data, run, 0x8D)
	if !liveSelectionOK || !liveCustomOptionsOK || !liveInterviewOK || !formMaskOK || !liveCaptionOK ||
		!useLegacyBehaviorOK || !dontConvertHTMLOK || !isCASResourceOK {
		return nil, postSort
	}
	validationFunctionAt := run.first - variableValidationFunctionBackOffset
	if validationFunctionAt < plainStart || validationFunctionAt+4 > len(data) {
		return nil, postSort
	}
	validationFunction := u32(data, validationFunctionAt)

	currency, ok := readVariableCurrencySettings(data, run)
	if !ok {
		return nil, postSort
	}
	privacy, ok := readVariablePrivacySettings(data, run, cursor.wide)
	if !ok {
		return nil, postSort
	}

	settings := &VariableSettings{
		Type: &VariableTypeSettings{
			LanguageDependent: variableBool(languageDependent), CanSetSystemVariable: variableBool(canSetSystemVariable),
			MultiValued: variableBool(multiValued),
			ArrayType:   variableLabel("array_type", arrayType), ArrayMax: uint32Ptr(arrayMax),
			ArrayReset: variableLabel("array_reset", arrayReset), ResetName: stringPtr(resetName),
			IsCASResource: variableBool(isCASResource), ShowToUsers: variableLabel("show_to_users", remainder.showToUsers),
		},
		Format: &VariableFormatSettings{
			FormatType: variableLabel("format_type", formatType), FormatString: stringPtr(formatString),
			Digits: uint32Ptr(digits), LeadingZero: variableBool(leadingZero),
			ThousandsSymbol: stringPtr(thousands), DecimalSymbol: stringPtr(decimal),
			ZeroFormat: variableBool(remainder.zeroFormat), ZeroString: stringPtr(remainder.zeroString),
			NegativeFormat: variableLabel("negative_format", remainder.negativeFormat),
			CurrencySymbol: stringPtr(currency.symbol), UseLocaleSymbol: variableBool(currency.useLocaleSymbol),
			CurrencyAfterNumber: variableBool(currency.afterNumber), CurrencyAfterNegative: variableBool(currency.afterNegative),
			CurrencyInParentheses: variableBool(currency.inParentheses), UseLegacyBehavior: variableBool(useLegacyBehavior),
			ConvertYen: variableZeroTestBool(remainder.convertYen),
		},
		Calculation: &VariableCalculationSettings{
			IsFormula: variableBool(isFormula), ComputeName: stringPtr(remainder.computeName), NoBreak: variableBool(noBreak),
			TraceLevel:                  variableLabel("trace_level", remainder.traceLevel),
			WatchLevel:                  variableLabel("watch_level", remainder.watchLevel),
			UsesChecksumSystemVariables: variableBool(remainder.usesChecksumSystemVariables),
		},
		Validation: &VariableValidationSettings{
			Type: variableLabel("validation_type", validationType), Action: variableLabel("validation_action", validationAction),
			Validate1: validate1, Validate2: validate2,
		},
		Lookup: &VariableLookupSettings{
			Type: variableLabel("lookup_type", remainder.lookupType), Action: variableLabel("lookup_action", remainder.lookupAction),
			Sorted: variableBool(remainder.lookupsSorted),
		},
		Defaults:         defaults,
		DefaultsDeclared: defaultCount,
		Placeholder: &VariablePlaceholderSettings{
			ImportType: variableLabel("import_type", remainder.importType), ImportUnique: variableBool(remainder.importUnique),
			ImportHasVars: variableBool(remainder.importHasVars), ImportKeep: uint32Ptr(remainder.importKeep),
			DontConvertHTML: variableLabel("dont_convert_html", dontConvertHTML),
		},
		Interactive: &VariableInteractiveSettings{
			Interview: variableBool(liveInterview), LiveSelection: variableLabel("live_selection", liveSelection),
			MinSelectionsAllowed: uint32Ptr(remainder.minSelect), MaxSelectionsAllowed: uint32Ptr(remainder.maxSelect),
			LiveCaption: stringPtr(liveCaption), DefaultEntryMask: stringPtr(formMask),
			ExcludeDataSheet: variableBool(remainder.excludeDataSheet), CustomOptions: uint32Ptr(liveCustomOptions),
		},
		Privacy: privacy,
	}
	if !publishProvenFields {
		return settings, postSort
	}
	settings.Calculation.ComposeLate = variableZeroTestBool(lateCompose)
	settings.Lookup.AutoLookup = variableZeroTestBool(autoLookup)
	settings.Validation.Function = &VariableFunctionReference{OI: uint32Ptr(validationFunction)}
	if validationFunction == 0 {
		settings.Validation.Function = nil
		return settings, postSort
	}
	if name, ok := functionNames[validationFunction]; ok && name != "" {
		settings.Validation.Function.Name = stringPtr(name)
		return settings, postSort
	}
	// Keep the raw OI in the package report, but the shared field is unavailable
	// because the package catalog did not resolve the target Function row. A
	// consumer must not compare a bare local id as if it were a resolved edge.
	// The caller attaches this declaration to the owning variable object.
	return settings, postSort
}

type variableCurrencySettings struct {
	symbol          string
	useLocaleSymbol uint32
	afterNumber     uint32
	afterNegative   uint32
	inParentheses   uint32
}

func readVariableCurrencySettings(data []byte, run objectRun) (variableCurrencySettings, bool) {
	span, ok := run.blocks[0x83]
	if !ok {
		return variableCurrencySettings{}, false
	}
	symbol, next, ok := readEncodedString(data, span.payload)
	end := span.payload + span.length
	if !ok || next+16 != end || end > len(data) {
		return variableCurrencySettings{}, false
	}
	return variableCurrencySettings{
		symbol: symbol, useLocaleSymbol: u32(data, next), afterNumber: u32(data, next+4),
		afterNegative: u32(data, next+8), inParentheses: u32(data, next+12),
	}, true
}

func readVariablePrivacySettings(data []byte, run objectRun, wide bool) (*VariablePrivacySettings, bool) {
	span, ok := run.blocks[0x85]
	if !ok {
		return nil, false
	}
	charWidth := 1
	if wide {
		charWidth = 2
	}
	if span.length != 400+charWidth+4 || span.payload+span.length > len(data) {
		return nil, false
	}
	charAt := span.payload + 400
	var charCode uint16
	if wide {
		charCode = binary.LittleEndian.Uint16(data[charAt:])
	} else {
		charCode = uint16(data[charAt])
	}
	maskAll := u32(data, charAt+charWidth)
	return &VariablePrivacySettings{MaskChar: stringPtr(variableCharacter(charCode)), MaskAll: variableBool(maskAll)}, true
}

// attachVariableInfo binds every Variable object to its stored settings. The
// three newest fields are gated separately from the older grouped settings:
// this reader reads their positions only for Design Manager 1606070.
func attachVariableInfo(objects []PackageObject, data []byte, catalog *packageCatalog) {
	rows := map[uint32]catalogRow{}
	functionNames := map[uint32]string{}
	for _, row := range catalog.rows {
		if row.typeCode == variableTypeCode {
			rows[row.localID] = row
		}
	}
	for _, object := range objects {
		if object.ObjectType == "Function" && object.LocalID != nil && object.Name != "" {
			functionNames[*object.LocalID] = object.Name
		}
	}
	provenFields := catalog.designManagerVersion == variableProvenFieldsVersion
	for index := range objects {
		object := &objects[index]
		if object.TypeCode == nil || *object.TypeCode != variableTypeCode || object.LocalID == nil {
			continue
		}
		if !provenFields {
			object.Availability = append(object.Availability, variableFieldAvailability(
				variableFieldGenerationUnavailableReason(catalog.designManagerVersion))...)
			object.Availability = append(object.Availability, variableDefaultsAvailability(
				variableFieldGenerationUnavailableReason(catalog.designManagerVersion))...)
		}
		row, ok := rows[*object.LocalID]
		if !ok {
			if provenFields {
				object.Availability = append(object.Availability, variableDefaultsAvailability(
					variableFieldRecordUnavailableReason())...)
			}
			continue
		}
		settings, ok := readVariableSettingsFor(data, row, catalog.wideStrings, functionNames, provenFields, catalog.recordBounds(row))
		if !ok {
			if provenFields {
				object.Availability = append(object.Availability, variableDefaultsAvailability(
					variableFieldRecordUnavailableReason())...)
			}
			continue
		}
		object.DataType = settings.dataType
		object.CalcMethod = settings.calcMethod
		object.ComputeTime = settings.computeTime
		object.PostSort = settings.postSort
		object.VariableSettings = settings.details
		if !provenFields {
			if settings.details != nil {
				// The default entry layout is proven only for the accepted
				// generation. Do not publish a count read from an older record.
				settings.details.Defaults = nil
				settings.details.DefaultsDeclared = nil
				settings.details.DefaultsUnavailable = nil
			}
			continue
		}
		if settings.details == nil {
			object.Availability = append(object.Availability, variableDefaultsAvailability(
				variableFieldRecordUnavailableReason())...)
			continue
		}
		if settings.details.DefaultsUnavailable != nil && *settings.details.DefaultsUnavailable != 0 {
			object.Availability = append(object.Availability, PackageFieldAvailability{
				Path: designstate.PathVariableSettingsDefaults, State: packageAvailabilityNotDecoded,
				Reason: fmt.Sprintf("the package declares %d default value entries but %d could not be structurally decoded",
					*settings.details.DefaultsDeclared, *settings.details.DefaultsUnavailable),
			})
		}
		if validation := settings.details.Validation; validation != nil {
			if function := validation.Function; function != nil && function.Name == nil {
				object.Availability = append(object.Availability, PackageFieldAvailability{
					Path: "variable_settings.validation.function", State: packageAvailabilityNotDecoded,
					Reason: "the variable record stores validation function local id " +
						fmt.Sprint(*function.OI) + " but the package catalog does not resolve it to a Function row",
				})
			}
		}
	}
	if provenFields {
		for index := range objects {
			object := &objects[index]
			if object.ObjectType != "Variable" {
				continue
			}
			object.Availability = append(object.Availability, variableMissingGroupsAvailability(object.VariableSettings)...)
			for _, field := range []struct {
				path, value string
			}{
				{"variable_settings.type.data_type", object.DataType},
				{"variable_settings.calculation.method", object.CalcMethod},
				{"variable_settings.calculation.compute_time", object.ComputeTime},
				{"variable_settings.calculation.post_sort", object.PostSort},
			} {
				if field.value == "" {
					object.Availability = append(object.Availability, PackageFieldAvailability{
						Path: field.path, State: packageAvailabilityNotDecoded,
						Reason: "the variable record did not prove a mapped enum word within its validated plain-field boundaries",
					})
				}
			}
		}
	}
}

func variableMissingGroupsAvailability(settings *VariableSettings) []PackageFieldAvailability {
	const groupReason = "the variable record did not validate the complete grouped settings sequence and blocks"
	leafReason := payload.UndecodedVariableLeafReason
	entries := make([]PackageFieldAvailability, 0)
	add := func(path, reason string) {
		entries = append(entries, PackageFieldAvailability{
			Path: path, State: packageAvailabilityNotDecoded, Reason: reason,
		})
	}
	addLeaf := func(path string, missing bool) {
		if missing {
			add(path, leafReason)
		}
	}
	addGroup := func(group string, fields ...string) {
		for _, field := range fields {
			add("variable_settings."+group+"."+field, groupReason)
		}
	}
	if settings == nil {
		settings = &VariableSettings{}
	}
	if group := settings.Type; group == nil {
		addGroup("type", "language_dependent", "can_set_system_variable", "multi_valued", "array_type",
			"array_max", "array_reset", "reset_name", "is_cas_resource", "show_to_users")
	} else {
		addLeaf("variable_settings.type.language_dependent", group.LanguageDependent == nil)
		addLeaf("variable_settings.type.can_set_system_variable", group.CanSetSystemVariable == nil)
		addLeaf("variable_settings.type.multi_valued", group.MultiValued == nil)
		addLeaf("variable_settings.type.array_type", group.ArrayType == nil)
		addLeaf("variable_settings.type.array_max", group.ArrayMax == nil)
		addLeaf("variable_settings.type.array_reset", group.ArrayReset == nil)
		addLeaf("variable_settings.type.reset_name", group.ResetName == nil)
		addLeaf("variable_settings.type.is_cas_resource", group.IsCASResource == nil)
		addLeaf("variable_settings.type.show_to_users", group.ShowToUsers == nil)
	}
	if group := settings.Calculation; group == nil {
		addGroup("calculation", "is_formula", "compute_name", "no_break", "late_compose", "trace_level",
			"watch_level", "uses_checksum_system_variables")
	} else {
		addLeaf("variable_settings.calculation.is_formula", group.IsFormula == nil)
		addLeaf("variable_settings.calculation.compute_name", group.ComputeName == nil)
		addLeaf("variable_settings.calculation.no_break", group.NoBreak == nil)
		addLeaf("variable_settings.calculation.late_compose", group.ComposeLate == nil)
		addLeaf("variable_settings.calculation.trace_level", group.TraceLevel == nil)
		addLeaf("variable_settings.calculation.watch_level", group.WatchLevel == nil)
		addLeaf("variable_settings.calculation.uses_checksum_system_variables", group.UsesChecksumSystemVariables == nil)
	}
	if group := settings.Format; group == nil {
		addGroup("format", "format_type", "format_string", "digits", "leading_zero", "thousands_symbol",
			"decimal_symbol", "zero_format", "zero_string", "negative_format", "currency_symbol",
			"use_locale_symbol", "currency_after_number", "currency_after_negative", "currency_in_parentheses",
			"use_legacy_behavior", "convert_yen")
	} else {
		addLeaf("variable_settings.format.format_type", group.FormatType == nil)
		addLeaf("variable_settings.format.format_string", group.FormatString == nil)
		addLeaf("variable_settings.format.digits", group.Digits == nil)
		addLeaf("variable_settings.format.leading_zero", group.LeadingZero == nil)
		addLeaf("variable_settings.format.thousands_symbol", group.ThousandsSymbol == nil)
		addLeaf("variable_settings.format.decimal_symbol", group.DecimalSymbol == nil)
		addLeaf("variable_settings.format.zero_format", group.ZeroFormat == nil)
		addLeaf("variable_settings.format.zero_string", group.ZeroString == nil)
		addLeaf("variable_settings.format.negative_format", group.NegativeFormat == nil)
		addLeaf("variable_settings.format.currency_symbol", group.CurrencySymbol == nil)
		addLeaf("variable_settings.format.use_locale_symbol", group.UseLocaleSymbol == nil)
		addLeaf("variable_settings.format.currency_after_number", group.CurrencyAfterNumber == nil)
		addLeaf("variable_settings.format.currency_after_negative", group.CurrencyAfterNegative == nil)
		addLeaf("variable_settings.format.currency_in_parentheses", group.CurrencyInParentheses == nil)
		addLeaf("variable_settings.format.use_legacy_behavior", group.UseLegacyBehavior == nil)
		addLeaf("variable_settings.format.convert_yen", group.ConvertYen == nil)
	}
	if group := settings.Validation; group == nil {
		addGroup("validation", "type", "action", "validate_1", "validate_2", "function")
	} else {
		addLeaf("variable_settings.validation.type", group.Type == nil)
		addLeaf("variable_settings.validation.action", group.Action == nil)
		addLeaf("variable_settings.validation.validate_1", group.Validate1 == nil)
		addLeaf("variable_settings.validation.validate_2", group.Validate2 == nil)
	}
	if group := settings.Lookup; group == nil {
		addGroup("lookup", "auto_lookup", "type", "action", "sorted")
	} else {
		addLeaf("variable_settings.lookup.auto_lookup", group.AutoLookup == nil)
		addLeaf("variable_settings.lookup.type", group.Type == nil)
		addLeaf("variable_settings.lookup.action", group.Action == nil)
		addLeaf("variable_settings.lookup.sorted", group.Sorted == nil)
	}
	if group := settings.Placeholder; group == nil {
		addGroup("placeholder", "import_type", "import_unique", "import_has_vars", "import_keep", "dont_convert_html")
	} else {
		addLeaf("variable_settings.placeholder.import_type", group.ImportType == nil)
		addLeaf("variable_settings.placeholder.import_unique", group.ImportUnique == nil)
		addLeaf("variable_settings.placeholder.import_has_vars", group.ImportHasVars == nil)
		addLeaf("variable_settings.placeholder.import_keep", group.ImportKeep == nil)
		addLeaf("variable_settings.placeholder.dont_convert_html", group.DontConvertHTML == nil)
	}
	if group := settings.Interactive; group == nil {
		addGroup("interactive", "interview", "live_selection", "min_selections_allowed", "max_selections_allowed",
			"live_caption", "default_entry_mask", "exclude_data_sheet", "custom_options")
	} else {
		addLeaf("variable_settings.interactive.interview", group.Interview == nil)
		addLeaf("variable_settings.interactive.live_selection", group.LiveSelection == nil)
		addLeaf("variable_settings.interactive.min_selections_allowed", group.MinSelectionsAllowed == nil)
		addLeaf("variable_settings.interactive.max_selections_allowed", group.MaxSelectionsAllowed == nil)
		addLeaf("variable_settings.interactive.live_caption", group.LiveCaption == nil)
		addLeaf("variable_settings.interactive.default_entry_mask", group.DefaultEntryMask == nil)
		addLeaf("variable_settings.interactive.exclude_data_sheet", group.ExcludeDataSheet == nil)
		addLeaf("variable_settings.interactive.custom_options", group.CustomOptions == nil)
	}
	if group := settings.Privacy; group == nil {
		addGroup("privacy", "mask_char", "mask_all")
	} else {
		addLeaf("variable_settings.privacy.mask_char", group.MaskChar == nil)
		addLeaf("variable_settings.privacy.mask_all", group.MaskAll == nil)
	}
	return entries
}

const packageAvailabilityNotDecoded = "not-decoded"

var provenVariableFieldPaths = []string{
	"variable_settings.calculation.late_compose",
	"variable_settings.lookup.auto_lookup",
	"variable_settings.validation.function",
}

func variableFieldAvailability(reason string) []PackageFieldAvailability {
	entries := make([]PackageFieldAvailability, 0, len(provenVariableFieldPaths))
	for _, path := range provenVariableFieldPaths {
		entries = append(entries, PackageFieldAvailability{
			Path: path, State: packageAvailabilityNotDecoded, Reason: reason,
		})
	}
	return entries
}

func variableDefaultsAvailability(reason string) []PackageFieldAvailability {
	return []PackageFieldAvailability{{
		Path: designstate.PathVariableSettingsDefaults, State: packageAvailabilityNotDecoded, Reason: reason,
	}}
}

// variableDefaultSummary counts the package's declared default entries and
// the entries this build decoded or explicitly withheld. A declared count is
// available only after the Variable plain prefix and its first block anchor
// validate; callers keep the summary honest by omitting unbounded records from
// these totals rather than treating them as zero.
func variableDefaultSummary[T interface {
	variableDefaultSummaryFields() (string, *VariableSettings)
}](objects []T) (map[string]int, bool) {
	counts := map[string]int{
		"variable_defaults_declared":    0,
		"variable_defaults_decoded":     0,
		"variable_defaults_unavailable": 0,
		"variable_defaults_unknown":     0,
	}
	hasVariable := false
	for _, object := range objects {
		objectType, settings := object.variableDefaultSummaryFields()
		if objectType != "Variable" {
			continue
		}
		hasVariable = true
		if settings == nil || settings.DefaultsDeclared == nil {
			counts["variable_defaults_unknown"]++
			continue
		}
		counts["variable_defaults_declared"] += int(*settings.DefaultsDeclared)
		counts["variable_defaults_decoded"] += len(settings.Defaults)
		if settings.DefaultsUnavailable != nil {
			counts["variable_defaults_unavailable"] += int(*settings.DefaultsUnavailable)
		}
	}
	return counts, hasVariable
}

func updateVariableDefaultSummary[T interface {
	variableDefaultSummaryFields() (string, *VariableSettings)
}](summary map[string]any, objects []T) {
	counts, hasVariable := variableDefaultSummary(objects)
	if hasVariable {
		summary["variable_defaults"] = counts
	} else {
		delete(summary, "variable_defaults")
	}
}

func (object PackageObject) variableDefaultSummaryFields() (string, *VariableSettings) {
	return object.ObjectType, object.VariableSettings
}

func (object SnapshotObject) variableDefaultSummaryFields() (string, *VariableSettings) {
	return object.ObjectType, object.VariableSettings
}

func variableFieldGenerationUnavailableReason(version uint32) string {
	return fmt.Sprintf("this reader reads the package variable field positions only for Design Manager %d; this package is Design Manager %d",
		variableProvenFieldsVersion, version)
}

func variableFieldRecordUnavailableReason() string {
	return "the variable record did not validate its versioned plain-field sequence, archive-mode tail, and block run, so the three field positions are not read"
}
