package payload

const (
	compiledCodeHeaderStop           = "a compiled rule's header"
	compiledCodeReferencesStop       = "a compiled rule's reference tables"
	compiledCodeInstructionCountStop = "a compiled rule's instruction count"
	compiledCodeInstructionTableStop = "a compiled rule's instruction table"
	compiledCodeSlotCountStop        = "a compiled rule's slot count"
	compiledCodePoolsStop            = "a compiled rule's constant pools"
	compiledCodePoolLengthsStop      = "a compiled rule's constant pool lengths"
	compiledCodeOperandTextStop      = "a compiled rule's operand text"
	compiledCodeOperandCountsStop    = "a compiled rule's operand counts"
	compiledCodeOperandTableStop     = "a compiled rule's operand table"
	compiledCodeSourceLengthStop     = "a compiled rule's source length"
	compiledCodeTraceTableStop       = "a compiled rule's trace table"
)

// compiledCodeCodec declares the compiled rule record. This is not a framed object:
// magic precedes its independent version and there is no end marker. Inline
// records below are tables, not separately invented classes.
var compiledCodeCodec = codecClass{
	base: 0, versions: CompiledCodeVersions, leadingMagic: CodeBlobMagic, nonnegativeVersion: true,
	magicFailureStop:   "a compiled rule that does not lead with its magic",
	versionFailureStop: compiledCodeHeaderStop, unframed: true,
	fields: []codecField{
		compiledCodeHeaderScalar("Count0"), compiledCodeHeaderScalar("Count1"), compiledCodeHeaderCount("Count2"), compiledCodeHeaderCount("Count3"),
		compiledCodeHeaderCount("Count4"), compiledCodeHeaderScalar("Count5"), compiledCodeHeaderScalar("Count6"), compiledCodeHeaderCount("Count7"),
		compiledCodeHeaderU16("Half0"), compiledCodeHeaderU16("Half1"),
		compiledCodeHeaderU16("Half2"), compiledCodeHeaderU16("Half3"),
		compiledCodePoolCount("Half4"), compiledCodePoolCount("Half5"),
		compiledCodePoolCount("Half6"), compiledCodePoolCount("Half7"),
		compiledCodeHeaderField(codecField{name: "Word1", kind: codecU32, conditions: []codecCondition{pvGate("$version", int64(codeBlobExtraFrom), 1<<31-1)}}),
		compiledCodeHeaderField(codecField{name: "Word2", kind: codecU32, conditions: []codecCondition{pvGate("$version", int64(codeBlobExtraFrom), 1<<31-1)}}),
		compiledCodeHeaderField(codecField{name: "Half8", kind: codecU16, conditions: []codecCondition{pvGate("$version", int64(codeBlobExtraFrom), 1<<31-1)}}),
		compiledCodeHeaderField(codecField{name: "Byte", kind: codecU8, conditions: []codecCondition{pvGate("$version", int64(codeBlobExtraFrom), 1<<31-1)}}),
		{name: "Variables", kind: codecList, count: "Count2", minBytes: codeBlobRefMinBytes, countFailureStop: compiledCodeReferencesStop, failureStop: compiledCodeReferencesStop, fields: compiledCodeRefFields(true)},
		{name: "Functions", kind: codecList, count: "Count3", minBytes: codeBlobRefMinBytes, countFailureStop: compiledCodeReferencesStop, failureStop: compiledCodeReferencesStop, fields: compiledCodeRefFields(false)},
		{name: "Labels", kind: codecList, count: "Word1", minBytes: codeBlobRefMinBytes, countFailureStop: compiledCodeReferencesStop, failureStop: compiledCodeReferencesStop,
			conditions: []codecCondition{pvGate("$version", int64(codeBlobExtraFrom), 1<<31-1)}, fields: compiledCodeRefFields(false)},
		{name: "Ops", kind: codecList, count: "Count4", countMultiplier: 2, minBytes: codeBlobOpBytes, countFailureStop: compiledCodeInstructionCountStop, failureStop: compiledCodeInstructionTableStop,
			fields: []codecField{pvScalar("Word"), {name: "A", kind: codecU8}, {name: "B", kind: codecU8}, {name: "Half", kind: codecU16}, pvScalar("Extra")}},
		{name: "Slots", kind: codecList, count: "Word2", countMultiplier: 4, minBytes: codeBlobSlotBytes, countFailureStop: compiledCodeSlotCountStop, failureStop: compiledCodeInstructionTableStop,
			conditions: []codecCondition{pvGate("$version", int64(codeBlobSlotsAfter)+1, 1<<31-1)},
			fields:     []codecField{pvScalar("Word"), {name: "Half", kind: codecU16}, {name: "Hi", kind: codecU16}}},
		{name: "Numbers", kind: codecList, progressive: true, count: "Half4", minBytes: 1, failureStop: compiledCodePoolsStop, validationFailureStop: compiledCodePoolLengthsStop,
			validateWords: []codecWordConstraint{{name: "Half4", min: 0, max: 32767}, {name: "Half5", min: 0, max: 32767}, {name: "Half6", min: 0, max: 32767}, {name: "Half7", min: 0, max: 32767}},
			fields:        []codecField{{name: "Text", kind: codecString, failureStop: compiledCodePoolsStop}}},
		{name: "Dates", kind: codecList, progressive: true, count: "Half5", minBytes: 12, failureStop: compiledCodePoolsStop, fields: []codecField{{name: "Ticks", kind: codecU64Bits}, pvScalar("Zone")}},
		{name: "Pairs", kind: codecList, progressive: true, count: "Half6", minBytes: 8, failureStop: compiledCodePoolsStop, fields: []codecField{pvScalar("A"), pvScalar("B")}},
		{name: "Operands", kind: codecList, progressive: true, count: "Half7", minBytes: 8, failureStop: compiledCodeOperandTableStop, visitListCompletion: true, fields: []codecField{
			compiledCodeFailureStop(pvScalar("Flag"), compiledCodeOperandTableStop), compiledCodeFailureStop(pvScalar("Length"), compiledCodeOperandTableStop),
			pvScalar("Kind", pvExcept("Flag", 0)),
			{name: "Text", kind: codecRawText, count: "Length", countFailureStop: compiledCodeOperandTextStop, conditions: []codecCondition{pvExcept("Flag", 0), pvGate("Kind", 0, 0)}},
			{name: "Runs", kind: codecGroup, conditions: []codecCondition{pvExcept("Flag", 0), pvExcept("Kind", 0)}, failureStop: compiledCodeOperandCountsStop, fields: []codecField{
				compiledCodeOperandCount("WordCount"), compiledCodeOperandCount("PairCount"),
				{name: "Words", kind: codecList, count: "WordCount", minBytes: 4, remainingCounts: []codecByteRequirement{{name: "WordCount", bytes: 4}, {name: "PairCount", bytes: 8}}, countFailureStop: compiledCodeOperandCountsStop, failureStop: compiledCodeOperandCountsStop, fields: []codecField{pvScalar("Word")}},
				{name: "Pairs", kind: codecList, progressive: true, count: "PairCount", minBytes: 8, countFailureStop: compiledCodeOperandCountsStop, failureStop: compiledCodeOperandTableStop,
					fields: []codecField{
						{name: "A", kind: codecU16},
						{name: "B", kind: codecU16, conditions: []codecCondition{pvGate("$version", -1<<31, int64(codeBlobWidePairFrom)-1)}},
						pvScalar("B", pvGate("$version", int64(codeBlobWidePairFrom), 1<<31-1)),
						{name: "C", kind: codecU16, conditions: []codecCondition{pvGate("$version", -1<<31, int64(codeBlobWidePairFrom)-1)}},
						pvScalar("C", pvGate("$version", int64(codeBlobWidePairFrom), 1<<31-1)),
						{name: "D", kind: codecU16},
					}},
			}},
		}},
		{name: "Source", kind: codecCountedText, failureStop: compiledCodeSourceLengthStop, encodingFailureStop: compiledCodeTraceTableStop},
		// Traces is read while the index is below the signed Count7: a negative
		// count reads as an empty list and leaves the following bytes unread. The
		// stored raw count is kept.
		{name: "Traces", kind: codecList, progressive: true, negativeCountIsEmpty: true, count: "Count7", minBytes: 31, failureStop: compiledCodeTraceTableStop,
			minBytesByVersion: []codecMinimum{{minVersion: codeBlobTraceByteAfter + 1, maxVersion: 1<<31 - 1, bytes: 32}},
			fields: []codecField{
				pvScalar("Word0"), pvScalar("Word1"), pvScalar("Word2"), pvScalar("Word3"), pvScalar("Word4"),
				{name: "Half0", kind: codecU16}, {name: "Half1", kind: codecU16},
				{name: "Raw0", kind: codecU8}, {name: "Raw1", kind: codecU8}, {name: "Raw2", kind: codecU8},
				{name: "Raw3", kind: codecU8}, {name: "Raw4", kind: codecU8}, {name: "Raw5", kind: codecU8},
				{name: "Byte", kind: codecU8},
				{name: "RawExtra", kind: codecU8, conditions: []codecCondition{pvGate("$version", int64(codeBlobTraceByteAfter)+1, 1<<31-1)}},
			}},
	},
}

func compiledCodeCount(name string) codecField {
	return codecField{name: name, kind: codecU32}
}

func compiledCodeHeaderScalar(name string) codecField {
	return compiledCodeHeaderField(pvScalar(name))
}

func compiledCodeHeaderCount(name string) codecField {
	return compiledCodeHeaderField(compiledCodeCount(name))
}

func compiledCodeHeaderU16(name string) codecField {
	return compiledCodeHeaderField(codecField{name: name, kind: codecU16})
}

func compiledCodeHeaderField(field codecField) codecField {
	field.failureStop = compiledCodeHeaderStop
	return field
}

func compiledCodeFailureStop(field codecField, stop string) codecField {
	field.failureStop = stop
	return field
}

func compiledCodeOperandCount(name string) codecField {
	return codecField{name: name, kind: codecU32, wordRange: &[2]int32{0, 1<<31 - 1}, failureStop: compiledCodeOperandCountsStop}
}

func compiledCodePoolCount(name string) codecField {
	return codecField{name: name, kind: codecU16, failureStop: compiledCodeHeaderStop}
}

func compiledCodeRefFields(hasRefID bool) []codecField {
	fields := []codecField{pvScalar("Word0"), pvScalar("Word1"), pvScalar("Word2"), pvScalar("Word3"), {name: "Name", kind: codecCountedText, failureStop: compiledCodeReferencesStop}, pvScalar("Word")}
	if hasRefID {
		fields = append(fields, pvScalar("RefID", pvGate("$version", int64(codeBlobRefIDAfter)+1, 1<<31-1)))
	}
	return fields
}

func init() { compileCodecWordPlan(&compiledCodeCodec) }
