package payload

// A read plan resolves selector and count names once. A read keeps only the
// words the grammar uses, in stack-backed slots. Plans hold no input or
// projection state.
type codecReadPlan struct {
	fields []codecField
	names  []string
}

type codecReadField struct {
	store, count, capacity int
	product                [2]int
	conditions             []int
	remainingCounts        []int
	validateWords          []int
	exports                []codecReadExport
	reset                  []int
}

type codecReadExport struct {
	name string
	slot int
}

type codecReadWord struct {
	value   uint64
	present bool
}

func (class *codecClass) readPlan() *codecReadPlan {
	class.readOnce.Do(func() { class.read = compileCodecReadPlan(class.fields, class.wordPlan) })
	return class.read
}

func compileCodecReadPlan(fields []codecField, compiledWords bool) *codecReadPlan {
	plan := &codecReadPlan{}
	slots := make(map[string]int)
	slot := func(name string) int {
		if name == "" {
			return 0
		}
		if index := slots[name]; index != 0 {
			return index
		}
		plan.names = append(plan.names, name)
		index := len(plan.names)
		slots[name] = index
		return index
	}
	var collect func([]codecField)
	collect = func(fields []codecField) {
		for _, field := range fields {
			slot(field.count)
			slot(field.countCapacity)
			slot(field.countProduct[0])
			slot(field.countProduct[1])
			for _, condition := range field.conditions {
				slot(condition.field)
			}
			for _, requirement := range field.remainingCounts {
				slot(requirement.name)
			}
			for _, constraint := range field.validateWords {
				slot(constraint.name)
			}
			collect(field.fields)
		}
	}
	collect(fields)
	var compile func([]codecField) []codecField
	compile = func(fields []codecField) []codecField {
		out := append([]codecField(nil), fields...)
		for i := range out {
			field := &out[i]
			r := &codecReadField{
				store: slots[field.name], count: slots[field.count], capacity: slots[field.countCapacity],
				product: [2]int{slots[field.countProduct[0]], slots[field.countProduct[1]]},
			}
			if compiledWords && !field.storeWord {
				r.store = 0
			}
			if field.kind == codecCountedText {
				r.store = slots[field.name+"Count"]
			}
			for _, condition := range field.conditions {
				r.conditions = append(r.conditions, slots[condition.field])
			}
			for _, requirement := range field.remainingCounts {
				r.remainingCounts = append(r.remainingCounts, slots[requirement.name])
			}
			for _, constraint := range field.validateWords {
				r.validateWords = append(r.validateWords, slots[constraint.name])
			}
			if field.class != nil {
				for _, child := range field.class.fields {
					if child.kind == codecU8 || child.kind == codecU16 || child.kind == codecU32 {
						if index := slots[field.name+"."+child.name]; index != 0 {
							r.exports = append(r.exports, codecReadExport{name: child.name, slot: index})
						}
					}
				}
			}
			field.fields = compile(field.fields)
			if field.kind == codecList || field.kind == codecSequence {
				var resets func([]codecField)
				resets = func(fields []codecField) {
					for _, f := range fields {
						// Match saveCodecWords' compiled-word scope rules.
						if compiledWords && !f.storeWord {
							continue
						}
						switch f.kind {
						case codecU8, codecU16, codecU32, codecCountedText:
							if f.read.store != 0 {
								found := false
								for _, index := range r.reset {
									found = found || index == f.read.store
								}
								if !found {
									r.reset = append(r.reset, f.read.store)
								}
							}
						case codecBlock, codecList, codecSequence, codecGroup:
							resets(f.fields)
						}
					}
				}
				resets(field.fields)
			}
			field.read = r
		}
		return out
	}
	plan.fields = compile(fields)
	return plan
}

// Scalar runs use small ephemeral observations rather than constructing a
// codecValue for every word.
func codecScalarKind(kind codecKind) bool {
	return kind == codecU8 || kind == codecU16 || kind == codecU32 || kind == codecU64Bits
}

func decodeCodecScalarRun(c *Cursor, fields []codecField, x *codecContext, obj *Object, limit int, exportDirect bool, visit codecVisitor, scope string) int {
	for i := range fields {
		field := &fields[i]
		if !codecScalarKind(field.kind) {
			return i
		}
		if !c.Ok() || !x.enabledRead(field) {
			continue
		}
		if field.tail {
			obj.MarkTail()
		}
		value := codecProjectionValue{start: c.At()}
		switch field.kind {
		case codecU8:
			value.word = uint64(c.U8())
		case codecU16:
			value.word = uint64(c.U16())
		case codecU32:
			value.word = uint64(c.U32())
		case codecU64Bits:
			value.word = c.U64()
		}
		if c.Ok() && field.countBoundMinBytes > 0 && value.word > uint64(c.Remaining()/field.countBoundMinBytes) {
			rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" count")
		}
		if c.Ok() && !codecAllowed(field, value.word) {
			c.Fail(ErrMismatch)
		}
		if c.Ok() && limit >= 0 && c.At() > limit {
			c.reject(BoundedReaderSafety, field.name+" exceeds block body", ErrMismatch)
		}
		if !c.Ok() {
			if field.failureStop != "" && c.Stop() == "" {
				c.stop = field.failureStop
			}
			return i + 1
		}
		value.end = c.At()
		x.storeCodecScalar(field, value.word, exportDirect)
		if field.setVersion != 0 {
			x.effective = field.setVersion
		}
		if visit != nil {
			visit(scope, field, value, false)
		}
	}
	return len(fields)
}

func (x *codecContext) storeCodecScalar(field *codecField, word uint64, exportDirect bool) {
	if field.kind != codecU8 && field.kind != codecU16 && field.kind != codecU32 {
		return
	}
	if field.read != nil {
		x.storeReadWord(field.read.store, word)
		if exportDirect && x.readParent != nil {
			for _, export := range x.readExports {
				if export.name == field.name {
					x.readParent.storeReadWord(export.slot, word)
				}
			}
		}
	} else if x.words != nil && (!x.compiledWords || field.storeWord) {
		x.words[field.name] = word
	}
}

func (x *codecContext) readWord(name string, slot int) (uint64, bool) {
	if x.readWords != nil {
		if slot == 0 {
			return 0, false
		}
		word := x.readWords[slot-1]
		return word.value, word.present
	}
	word, ok := x.words[name]
	return word, ok
}

func (x *codecContext) storeReadWord(slot int, value uint64) {
	if slot != 0 {
		x.readWords[slot-1] = codecReadWord{value: value, present: true}
	}
}

func (x *codecContext) restoreReadWords(words []codecWordState, slots []int, saved []codecReadWord) {
	if x.readWords == nil {
		restoreCodecWords(x.words, words)
		return
	}
	for i, slot := range slots {
		x.readWords[slot-1] = saved[i]
	}
}

func (x *codecContext) enabledRead(field *codecField) bool {
	if x.readWords == nil {
		return x.enabled(field.conditions)
	}
	for i, condition := range field.conditions {
		var value int64
		switch condition.field {
		case "$version":
			value = int64(x.version)
		case "$effective":
			value = int64(x.effective)
		case "$textVersion":
			value = int64(x.readContext.TextVersion)
		case "$listFlag":
			value = int64(x.listFlag)
		case "$width":
			value = int64(x.width)
		default:
			word, _ := x.readWord("", field.read.conditions[i])
			value = int64(int32(word))
		}
		if (value >= condition.min && value <= condition.max) == condition.exclude {
			return false
		}
	}
	return true
}
