package payload

import (
	"encoding/binary"
	"errors"
	"sync"
	"unicode/utf16"
)

// codecClass describes the stored shape of a class declaration; the reader
// traverses its fields.
type codecClass struct {
	readOnce                 sync.Once
	read                     *codecReadPlan
	base                     int32
	leadingMagic             int32 // nonzero prefix before the independent version word
	magicFailureStop         string
	versionFailureStop       string
	unframed                 bool // fields end the record; no ordinal list or terminator
	versions                 ClassVersion
	fields                   []codecField
	optionalVersion          bool
	optionalVersionAtOrAbove int32
	// tailVersion selects an explicit codecTailVersion field instead of a
	// leading version. That field owns the optional version and following u32.
	tailVersion             bool
	optionalVersionBelow    int32
	usesExternalTextVersion bool
	plainDerived            bool
	versionFromParent       bool
	versionWordParentAfter  int32
	noWordStorage           bool
	// exactBaseVersion marks classes whose declaration covers only the exact
	// base word, rather than the magnitude-bounded earlier versions.
	exactBaseVersion       bool
	preserveBaseSign       bool // older positive block IDs even with signed versions
	closedEnd              bool // require the terminator, not undeclared end blocks
	nonnegativeVersion     bool
	wordPlan               bool
	externalVersion        bool
	minimumExternalVersion int32
}

type codecKind uint8

const (
	codecU8 codecKind = iota + 1
	codecU16
	codecU32
	codecString
	codecCountedText
	codecList
	codecChild
	codecBlock
	codecListItem
	codecU64Bits
	codecGroup       // inline record sharing the parent's version and counts
	codecSequence    // repeated records bounded by an enclosing block
	codecTailVersion // optional version immediately before the final u32
	codecResource    // counted stored resource bytes, borrowed from the input
	codecRawText     // character units counted by a prior scalar, without a prefix
)

type codecCondition struct {
	field   string // "$version", "$effective", "$listFlag", or a prior scalar
	min     int64
	max     int64
	exclude bool // test outside the interval instead
}

type codecMinimum struct {
	minVersion int32
	maxVersion int32
	bytes      int
}

type codecWordConstraint struct {
	name string
	min  uint64
	max  uint64
}

type codecField struct {
	read                  *codecReadField // immutable read plan; nil on semantic declarations
	name                  string
	kind                  codecKind
	conditions            []codecCondition
	fields                []codecField // list item
	class                 *codecClass
	count                 string // name of an earlier scalar
	progressive           bool   // append per consumed item; bound capacity, not total count
	negativeCountIsEmpty  bool   // older signed int32 count skips its run when negative
	remainingCounts       []codecByteRequirement
	countMultiplier       uint64    // zero means one; checked before bounding allocation
	countProduct          [2]string // product of two earlier scalar counts
	minBytes              int       // minimum stored item width for count bounds
	minBytesByVersion     []codecMinimum
	ordinal               int32
	fixedSize             int32 // -1 variable; otherwise exact block size
	minBodyBytes          int
	failureStop           string
	countFailureStop      string
	encodingFailureStop   string
	validationFailureStop string
	validateWords         []codecWordConstraint
	visitListCompletion   bool
	countBoundMinBytes    int
	setVersion            int32     // effective version for an older record; stored version unchanged
	inWords               bool      // included in the ordered plain-scalar view
	fixedCount            int       // list count when no count word is stored; -1 uses count
	overflow              bool      // fixed declared size understates the known fields
	optionalBody          bool      // empty variable block carries no record
	keepBody              bool      // the block value keeps its stored body bytes in resource
	tail                  bool      // plain fields after the final block
	allowed               []int32   // independently established selector domain
	wordRange             *[2]int32 // signed bounds established by a stored check
	storeWord             bool      // set by the immutable word-use plan
	maxCount              int
	maxCountCategory      RejectionCategory
	maxCountGroup         string
	countCapacity         string
}

type codecByteRequirement struct {
	name  string
	bytes uint64
}

type codecText struct {
	units      []uint16 // UTF-16 code units, or source codepage bytes as uint16
	decoded    string
	hasDecoded bool
	wide       bool
	tagged     bool
	lengthKind uint8 // 1, 3 or 7 bytes; zero for counted text
}

type codecValue struct {
	name         string
	kind         codecKind
	word         uint64
	text         codecText
	children     []codecValue
	words        []uint64 // compact typed primitive vectors, not source bytes
	resource     []byte   // bounded resource contents; never an unknown record tail
	version      Version
	hasVersion   bool
	readContext  ReadContext
	start        int
	end          int
	listItemDone bool
	decodeError  error
}

func (v *codecValue) field(name string) *codecValue {
	for i := range v.children {
		if v.children[i].name == name {
			return &v.children[i]
		}
	}
	return nil
}

func (v *codecValue) u32(name string) int32 {
	if f := v.field(name); f != nil {
		return int32(f.word)
	}
	return 0
}

func (v *codecValue) list(name string) []codecValue {
	if f := v.field(name); f != nil {
		return f.children
	}
	return nil
}

// exportCodecWords exposes direct scalar fields from a nested class to later
// sibling conditions, namespaced by the child field. This supports declarations
// whose following nested record selects on a preceding child's discriminator
// without duplicating that discriminator on the wire.
func exportCodecWords(words map[string]uint64, prefix string, children []codecValue) {
	if words == nil {
		return
	}
	for _, child := range children {
		switch child.kind {
		case codecU8, codecU16, codecU32:
			words[prefix+"."+child.name] = child.word
		}
	}
}

func (field codecField) minimumBytes(version Version) int {
	for _, minimum := range field.minBytesByVersion {
		if int32(version) >= minimum.minVersion && int32(version) <= minimum.maxVersion {
			return minimum.bytes
		}
	}
	return field.minBytes
}

func (x *codecContext) enabled(conditions []codecCondition) bool {
	for _, condition := range conditions {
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
			value = int64(int32(x.words[condition.field]))
		}
		inside := value >= condition.min && value <= condition.max
		if inside == condition.exclude {
			return false
		}
	}
	return true
}

// codecProjectionValue is one field as read; it carries no list storage or
// names, so a projection does not copy tree bookkeeping for every scalar.
type codecProjectionValue struct {
	word         uint64
	text         codecText
	version      Version
	hasVersion   bool
	readContext  ReadContext
	start, end   int
	listItemDone bool
	decodeError  error
}

func projectionValue(v codecValue) codecProjectionValue {
	return codecProjectionValue{
		word: v.word, text: v.text, version: v.version, hasVersion: v.hasVersion,
		readContext: v.readContext, start: v.start, end: v.end,
		listItemDone: v.listItemDone, decodeError: v.decodeError,
	}
}

type codecVisitor func(scope string, field *codecField, value codecProjectionValue, listItem bool)

// A codecListRequest is one list item handed to a reader that can read it
// itself. The reader sees the item's own decode context, so a record it projects
// reads through the same class, words and bounds the generic item decode would.
type codecListRequest struct {
	c           *Cursor
	version     Version
	effective   int32
	listFlag    int32
	width       CharWidth
	readContext ReadContext
	obj         *Object
	class       *codecClass
	limit       int
	scope       string
	field       codecField
	item        codecValue
}

type codecListItemReader func(codecListRequest) (codecValue, bool)

func compileCodecWordPlan(class *codecClass) {
	if class.wordPlan {
		return
	}
	class.wordPlan = true
	class.noWordStorage = true
	var mark func(fields []codecField, all []codecField)
	mark = func(fields []codecField, all []codecField) {
		for i := range fields {
			field := &fields[i]
			if field.kind == codecU8 || field.kind == codecU16 || field.kind == codecU32 {
				field.storeWord = codecWordIsUsed(all, field.name)
				if field.storeWord {
					class.noWordStorage = false
				}
			}
			if field.kind == codecCountedText && codecWordIsUsed(all, field.name+"Count") {
				class.noWordStorage = false
			}
			if field.kind == codecChild && field.class != nil {
				compileCodecWordPlan(field.class)
			}
			if len(field.fields) != 0 {
				mark(field.fields, all)
			}
		}
	}
	mark(class.fields, class.fields)
}

func codecWordIsUsed(fields []codecField, name string) bool {
	for _, field := range fields {
		if field.count == name || field.countProduct[0] == name || field.countProduct[1] == name {
			return true
		}
		for _, requirement := range field.remainingCounts {
			if requirement.name == name {
				return true
			}
		}
		for _, constraint := range field.validateWords {
			if constraint.name == name {
				return true
			}
		}
		for _, condition := range field.conditions {
			if condition.field == name {
				return true
			}
		}
		if field.kind != codecChild && codecWordIsUsed(field.fields, name) {
			return true
		}
	}
	return false
}

var codecObjectPool = sync.Pool{New: func() any { return new(Object) }}

func codecObjectAt(c *Cursor, base int32, version Version, start int, hasVersionWord bool) *Object {
	if c.blockHeaders {
		obj := ObjectAt(c, base, version, start)
		obj.hasVersionWord = hasVersionWord
		return obj
	}
	obj := codecObjectPool.Get().(*Object)
	*obj = Object{c: c, Version: version, base: base, start: start, hasVersionWord: hasVersionWord}
	obj.ordinal = base
	if base > 0 {
		obj.ordinal++
	} else if base < 0 {
		obj.ordinal--
	} else {
		obj.ordinal = -1
	}
	return obj
}

func releaseCodecObject(c *Cursor, obj *Object) {
	if !c.blockHeaders {
		*obj = Object{}
		codecObjectPool.Put(obj)
	}
}

type codecWordState struct {
	name    string
	value   uint64
	present bool
}

func saveCodecWords(fields []codecField, words map[string]uint64, compiled bool) []codecWordState {
	var states []codecWordState
	var collect func([]codecField)
	collect = func(fields []codecField) {
		for _, field := range fields {
			if compiled && !field.storeWord {
				continue
			}
			switch field.kind {
			case codecU8, codecU16, codecU32:
				found := false
				for _, state := range states {
					if state.name == field.name {
						found = true
						break
					}
				}
				if !found {
					value, present := words[field.name]
					states = append(states, codecWordState{name: field.name, value: value, present: present})
				}
			case codecCountedText:
				name := field.name + "Count"
				value, present := words[name]
				states = append(states, codecWordState{name: name, value: value, present: present})
			case codecBlock, codecList, codecSequence, codecGroup:
				collect(field.fields)
			}
		}
	}
	collect(fields)
	return states
}

func restoreCodecWords(words map[string]uint64, states []codecWordState) {
	for _, state := range states {
		if state.present {
			words[state.name] = state.value
		} else {
			delete(words, state.name)
		}
	}
}

func decodeCodecMode(c *Cursor, class *codecClass, listFlag int32, retain bool, visit codecVisitor, scope string) codecValue {
	return decodeCodecContext(c, class, listFlag, retain, visit, scope, databaseContext())
}

func decodeCodecReadContext(c *Cursor, class *codecClass, listFlag int32, retain bool, visit codecVisitor, scope string, readContext ReadContext, parent *codecContext, exports []codecReadExport, listItemReader codecListItemReader) codecValue {
	start := c.At()
	if class.leadingMagic != 0 && c.I32() != class.leadingMagic {
		stop := class.magicFailureStop
		if stop == "" {
			stop = class.versions.Label + " magic"
		}
		if c.Stop() == "" {
			c.stop = stop
		}
		c.FailWith(ErrMismatch, stop)
	}
	version := Version(ParagraphFormatBase)
	hasVersion := class != &paragraphFormatCodec || readContext.TextVersion == 0 || readContext.TextVersion >= 86
	if class.plainDerived {
		version = readContext.TextVersion
		hasVersion = false
	}
	if class.versionFromParent {
		version = Version(class.base)
		hasVersion = int32(readContext.ParentVersion) > class.versionWordParentAfter
	}
	if class.externalVersion {
		version = readContext.TextVersion
		hasVersion = false
		if int32(version) > class.minimumExternalVersion {
			c.Fail(ErrVersion)
		}
	}
	if class.optionalVersion {
		nextWord := c.PeekI32()
		if class.optionalVersionAtOrAbove != 0 {
			hasVersion = nextWord >= class.optionalVersionAtOrAbove
		} else {
			hasVersion = nextWord < class.optionalVersionBelow
		}
		version = Version(class.base)
	}
	if class.tailVersion {
		version, hasVersion = Version(class.base), false
	}
	if hasVersion {
		version = Version(c.I32())
		if !c.Ok() && c.Stop() == "" && class.versionFailureStop != "" {
			c.stop = class.versionFailureStop
		}
	}
	if class.exactBaseVersion && version != Version(class.base) {
		c.reject(UnsupportedGrammar, class.versions.Label+" exact-base-version grammar", ErrVersion)
	}
	if class == &textRecordCodec {
		readContext.TextVersion = version
		if c.Ok() && readContext.Form != DatabaseForm {
			c.reject(UnsupportedGrammar, boundaryTextBodyForm, ErrVersion)
		}
		if c.Ok() && version < 81 {
			c.reject(UnsupportedGrammar, boundaryTextBodyLegacyU16, ErrVersion)
		} else if c.Ok() && version <= 93 {
			c.reject(UnsupportedGrammar, boundaryTextBodyLegacyRevisions, ErrVersion)
		}
	}
	if class == &paragraphFormatCodec && readContext.TextVersion != 0 {
		RequireVersion(c, TextRecordVersions, readContext.TextVersion)
	}
	storedContext := readContext
	// A standalone paragraph record takes its own version as the text version.
	// Nested text never takes this path: its text version is explicit.
	if class == &paragraphFormatCodec && readContext.TextVersion == 0 {
		readContext.TextVersion = version
	}
	base := class.base
	if base < 0 {
		base = -base
	}
	if version.Negative() && !class.preserveBaseSign {
		base = -base
	}
	obj := codecObjectAt(c, base, version, start, hasVersion)
	RequireVersion(c, class.versions, obj.Version)
	if c.Ok() && class.nonnegativeVersion && int32(obj.Version) < 0 {
		c.FailWith(ErrVersion, class.versions.Stop(obj.Version))
	}
	if c.codecClassVisit != nil {
		c.codecClassVisit(scope, class, obj.Version)
	}
	value := codecValue{version: obj.Version, hasVersion: hasVersion, readContext: storedContext, start: start}
	effective := int32(obj.Version)
	if class.versionFromParent && !hasVersion {
		effective = int32(readContext.ParentVersion)
	}
	if class == &paragraphFormatCodec {
		effective = int32(readContext.TextVersion)
		if c.Ok() && (effective < 81 || version.Negative()) {
			c.reject(UnsupportedGrammar, boundaryParagraphFormatHistorical, ErrVersion)
		}
	}
	var localWords [16]codecReadWord
	var words map[string]uint64
	if retain && !class.noWordStorage {
		words = make(map[string]uint64)
	}
	x := &codecContext{
		version: obj.Version, effective: effective, listFlag: listFlag, width: c.Width(),
		readContext: readContext, compiledWords: class.wordPlan,
		readParent: parent, readExports: exports, readWords: localWords[:], words: words,
	}
	fields := class.fields
	if retain {
		x.readWords = nil
	} else {
		plan := class.readPlan()
		fields = plan.fields
		if len(plan.names) > len(localWords) {
			x.readWords = make([]codecReadWord, len(plan.names))
		}
	}
	value.children = decodeCodecFields(c, obj, class, fields, x, -1, retain, true, visit, scope, listItemReader)
	if class.tailVersion {
		value.version, value.hasVersion = obj.Version, obj.hasVersionWord
	}
	if !class.plainDerived && !class.unframed {
		if class.closedEnd && c.Ok() && magnitude(int32(obj.Version)) > magnitude(base) && c.Peek(4) != nil && c.PeekI32() != int32(Terminator) {
			c.reject(UnsupportedGrammar, class.versions.Label+" undeclared end block", ErrMismatch)
		}
		obj.End()
	}
	releaseCodecObject(c, obj)
	value.end = c.At()
	return value
}

func rejectCodecCount(c *Cursor, field codecField, category RejectionCategory, name string) {
	c.reject(category, name, ErrMismatch)
	if field.countFailureStop != "" && c.Stop() == "" {
		c.stop = field.countFailureStop
	}
}

// Pass the immutable declaration separately from the input context. Reading a
// class label through x would make recursive parent contexts and word slots
// escape even for classes without a trailing version.
func decodeCodecFields(c *Cursor, obj *Object, class *codecClass, fields []codecField, x *codecContext, limit int, retain bool, exportDirect bool, visit codecVisitor, scope string, listItemReader codecListItemReader) []codecValue {
	var out []codecValue
	if retain {
		out = make([]codecValue, 0, len(fields))
	}
	for i := 0; i < len(fields); i++ {
		field := &fields[i]
		if !retain && field.read != nil && codecScalarKind(field.kind) {
			i += decodeCodecScalarRun(c, fields[i:], x, obj, limit, exportDirect, visit, scope) - 1
			continue
		}
		if !c.Ok() || !x.enabledRead(field) {
			continue
		}
		if !codecReadWordConstraintsValid(field, x) {
			c.Fail(ErrMismatch)
			stop := field.validationFailureStop
			if stop == "" {
				stop = field.failureStop
			}
			if stop != "" && c.Stop() == "" {
				c.stop = stop
			}
			break
		}
		if !codecReadCountsFit(field, x, uint64(c.Remaining())) {
			rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" combined counts")
			break
		}
		if field.tail {
			obj.MarkTail()
		}
		at := c.At()
		v := codecValue{name: field.name, kind: field.kind, start: at}
		switch field.kind {
		case codecU8:
			v.word = uint64(c.U8())
		case codecU16:
			v.word = uint64(c.U16())
		case codecU32:
			v.word = uint64(c.U32())
		case codecU64Bits:
			v.word = c.U64()
		case codecTailVersion:
			word := c.I32()
			obj.start = at
			obj.hasVersionWord = word < class.optionalVersionBelow
			if obj.hasVersionWord {
				obj.Version = Version(word)
				RequireVersion(c, class.versions, obj.Version)
				word = c.I32()
			}
			x.version, x.effective = obj.Version, int32(obj.Version)
			v.version, v.hasVersion = obj.Version, obj.hasVersionWord
			v.word = uint64(uint32(word))
		case codecGroup:
			v.children = decodeCodecFields(c, obj, class, field.fields, x, limit, retain, false, visit, field.name, nil)
		case codecRawText:
			var read codecReadField
			if field.read != nil {
				read = *field.read
			}
			count, ok := x.readWord(field.count, read.count)
			length, fits := codecRawTextCount(count, uint64(c.Remaining()), c.CharBytes())
			if !ok || !fits {
				rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" character count")
				break
			}
			v.text = readCodecRawText(c, length)
		case codecString, codecCountedText:
			v.text = readCodecText(c, field.kind == codecCountedText, field.failureStop, field.encodingFailureStop)
			if field.kind == codecCountedText {
				if field.read != nil {
					x.storeReadWord(field.read.store, uint64(len(v.text.units)))
				} else {
					x.words[field.name+"Count"] = uint64(len(v.text.units))
				}
			}
		case codecResource:
			var read codecReadField
			if field.read != nil {
				read = *field.read
			}
			count, ok := x.readWord(field.count, read.count)
			available := c.Remaining()
			if limit >= 0 && limit-c.At() < available {
				available = limit - c.At()
			}
			if !ok || available < 0 || count > uint64(available) {
				rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" byte count")
				break
			}
			// A byte resource is not a numeric vector. Borrow its bounded span;
			// do not build a per-byte tree.
			v.resource = c.Bytes(int(count))
		case codecList, codecSequence:
			var read codecReadField
			if field.read != nil {
				read = *field.read
			}
			count, ok := x.readWord(field.count, read.count)
			if field.count == "" && field.kind == codecList {
				count, ok = uint64(field.fixedCount), field.fixedCount >= 0
			}
			if field.kind == codecSequence {
				count, ok = 0, limit >= c.At()
			}
			if field.countProduct[0] != "" {
				a, aok := x.readWord(field.countProduct[0], read.product[0])
				b, bok := x.readWord(field.countProduct[1], read.product[1])
				count, ok = a*b, aok && bok && (a == 0 || b <= ^uint64(0)/a)
			}
			count = codecSignedEmptyCount(count, field.negativeCountIsEmpty)
			count, ok = codecMultiplyCount(count, ok, field.countMultiplier)
			available := c.Remaining()
			if limit >= 0 && limit-c.At() < available {
				available = limit - c.At()
			}
			minBytes := field.minimumBytes(x.version)
			if minBytes < 1 {
				minBytes = 1 // even an empty string has a length prefix
			}
			capacity, _ := x.readWord(field.countCapacity, read.capacity)
			if !ok || available < 0 || !field.progressive && count > uint64(available/minBytes) || field.countCapacity != "" && count > capacity {
				rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" count")
				break
			}
			if field.maxCount > 0 && count > uint64(field.maxCount) {
				category := field.maxCountCategory
				if category == "" {
					category = BoundedReaderSafety
				}
				rejectCodecCount(c, *field, category, field.name+" count")
				break
			}
			if field.maxCountGroup != "" {
				used := x.counts[field.maxCountGroup]
				limit := uint64(field.maxCount)
				if field.maxCount <= 0 || used > limit || count > limit-used {
					category := field.maxCountCategory
					if category == "" {
						category = BoundedReaderSafety
					}
					rejectCodecCount(c, *field, category, field.name+" aggregate count")
					break
				}
				if x.counts == nil {
					x.counts = make(map[string]uint64)
				}
				x.counts[field.maxCountGroup] = used + count
			}
			width := codecVectorWidth(field.fields)
			if retain && visit == nil && !field.progressive && width != 0 {
				if field.kind == codecSequence && available%width != 0 {
					c.Fail(ErrMismatch)
					break
				}

				if field.kind == codecSequence {
					count = uint64(available / width)
				}
				v.words = make([]uint64, int(count))
				for i := range v.words {
					switch width {
					case 1:
						v.words[i] = uint64(c.U8())
					case 2:
						v.words[i] = uint64(c.U16())
					case 4:
						v.words[i] = uint64(c.U32())
					case 8:
						v.words[i] = c.U64()
					}
					if !codecAllowed(&field.fields[0], v.words[i]) {
						c.Fail(ErrMismatch)
						break
					}
				}
				break
			}
			if retain && count > 0 {
				capacity := count
				if field.progressive && capacity > uint64(available/minBytes+1) {
					capacity = uint64(available/minBytes + 1)
				}
				v.children = make([]codecValue, 0, int(capacity))
			}
			if count > 0 || field.kind == codecSequence {
				var words []codecWordState
				var localSaved [16]codecReadWord
				saved := localSaved[:0]
				if field.read == nil {
					words = saveCodecWords(field.fields, x.words, x.compiledWords)
				} else {
					if len(read.reset) > cap(saved) {
						saved = make([]codecReadWord, 0, len(read.reset))
					}
					for _, slot := range read.reset {
						saved = append(saved, x.readWords[slot-1])
					}
				}
				effective := x.effective
				for i := uint64(0); c.Ok() && (i < count || field.kind == codecSequence && c.At() < limit); i++ {
					x.restoreReadWords(words, read.reset, saved)
					x.effective = effective
					item := codecValue{kind: codecListItem, start: c.At()}
					if visit != nil {
						visit(scope, field, projectionValue(item), true)
					}
					if listItemReader != nil {
						request := codecListRequest{
							c: c, version: x.version, effective: x.effective, listFlag: x.listFlag, width: x.width,
							readContext: x.readContext, obj: obj, class: class, limit: limit, scope: scope, field: *field, item: item,
						}
						if decoded, handled := listItemReader(request); handled {
							item = decoded
						} else {
							item.children = decodeCodecFields(c, obj, class, field.fields, x, limit, retain, false, visit, field.name, nil)
						}
					} else {
						item.children = decodeCodecFields(c, obj, class, field.fields, x, limit, retain, false, visit, field.name, nil)
					}
					item.end = c.At()
					if item.end <= item.start || limit >= 0 && item.end > limit {
						c.Fail(ErrMismatch)
					}
					if field.visitListCompletion && visit != nil {
						item.listItemDone = true
						item.decodeError = c.Err()
						visit(scope, field, projectionValue(item), true)
					}
					if retain {
						v.children = append(v.children, item)
					}
				}
				x.restoreReadWords(words, read.reset, saved)
				x.effective = effective
			}
		case codecChild:
			decodeCodecChildField(c, field, x, retain, visit, &v)
		case codecBlock:
			if !obj.Version.Has(field.ordinal) {
				continue
			}
			if field.ordinal <= 0 || field.fixedSize < -1 {
				c.Fail(ErrMismatch)
				break
			}
			end, present := obj.BlockBody(field.fixedSize)
			if !present {
				if c.Err() == nil {
					continue
				}
				break
			}
			v.start = at
			if obj.base == TextRecordBase && field.ordinal == 88 && c.At() != end {
				c.reject(UnsupportedGrammar, boundaryTextBodyBlock88, ErrMismatch)
				break
			}
			if field.overflow {
				end = -1
			}
			if end >= 0 && field.minBodyBytes > 0 && end-c.At() < field.minBodyBytes {
				c.reject(NativeRejection, field.name+" minimum body size", ErrMismatch)
				break
			}
			bodyStart := c.At()
			if c.At() != end || !field.optionalBody {
				v.children = decodeCodecFields(c, obj, class, field.fields, x, end, retain, false, visit, field.name, nil)
			}
			if end >= 0 {
				if c.Ok() && c.At() != end {
					c.reject(BoundedReaderSafety, field.name+" declared body span", ErrMismatch)
				}
				if field.keepBody && c.Ok() {
					v.resource = c.data[bodyStart:end]
				}
				obj.EndBlock(end)
			}
		default:
			c.Fail(ErrMismatch)
		}
		if c.Ok() && field.countBoundMinBytes > 0 && v.word > uint64(c.Remaining()/field.countBoundMinBytes) {
			rejectCodecCount(c, *field, BoundedReaderSafety, field.name+" count")
		}
		if c.Ok() && !codecAllowed(field, v.word) {
			c.Fail(ErrMismatch)
		}
		if c.Ok() && limit >= 0 && c.At() > limit {
			c.reject(BoundedReaderSafety, field.name+" exceeds block body", ErrMismatch)
		}
		if c.Err() != nil {
			if field.failureStop != "" && c.Stop() == "" {
				c.stop = field.failureStop
			}
			if retain && (len(v.children) != 0 || len(v.words) != 0 || field.kind == codecChild || field.kind == codecU8 || field.kind == codecU16 || field.kind == codecU32 || field.kind == codecU64Bits) {
				out = append(out, v)
			}
			break
		}
		v.end = c.At()
		x.storeCodecScalar(field, v.word, exportDirect)
		if field.setVersion != 0 {
			x.effective = field.setVersion
		}
		if visit != nil {
			visit(scope, field, projectionValue(v), false)
		}
		if retain {
			if visit != nil {
				v.text.decoded = ""
				v.text.hasDecoded = false
			}
			out = append(out, v)
		}
	}
	return out
}

func codecReadCountsFit(field *codecField, x *codecContext, remaining uint64) bool {
	for i, requirement := range field.remainingCounts {
		slot := 0
		if field.read != nil && i < len(field.read.remainingCounts) {
			slot = field.read.remainingCounts[i]
		}
		count, ok := x.readWord(requirement.name, slot)
		if !ok || requirement.bytes <= 0 || count > remaining/uint64(requirement.bytes) {
			return false
		}
		remaining -= count * uint64(requirement.bytes)
	}
	return true
}

func codecReadWordConstraintsValid(field *codecField, x *codecContext) bool {
	for i, constraint := range field.validateWords {
		slot := 0
		if field.read != nil && i < len(field.read.validateWords) {
			slot = field.read.validateWords[i]
		}
		word, ok := x.readWord(constraint.name, slot)
		if !ok || word < constraint.min || word > constraint.max {
			return false
		}
	}
	return true
}

func codecSignedEmptyCount(count uint64, enabled bool) uint64 {
	if enabled && count <= 0xffffffff && int32(count) < 0 {
		return 0
	}
	return count
}

func codecMultiplyCount(count uint64, ok bool, multiplier uint64) (uint64, bool) {
	if multiplier == 0 {
		multiplier = 1
	}
	if !ok || count > ^uint64(0)/multiplier {
		return 0, false
	}
	return count * multiplier, true
}

func codecRawTextCount(count, remaining uint64, charBytes int) (int, bool) {
	if count > uint64(1<<31-1) || charBytes <= 0 || count > remaining/uint64(charBytes) {
		return 0, false
	}
	return int(count), true
}

// Like counted strings, raw text exposes stored units to every visitor.
func readCodecRawText(c *Cursor, count int) codecText {
	start := c.At()
	t := codecText{decoded: c.RawText(count), wide: c.Width() == WideChars}
	t.hasDecoded = c.Ok()
	if !c.Ok() {
		return t
	}
	t.units = make([]uint16, count)
	for i := range t.units {
		if t.wide {
			t.units[i] = binary.LittleEndian.Uint16(c.data[start+i*2:])
		} else {
			t.units[i] = uint16(c.data[start+i])
		}
	}
	return t
}

func readCodecText(c *Cursor, counted bool, failureStop string, encodingFailureStops ...string) codecText {
	start := c.At()
	encodingFailureStop := ""
	if len(encodingFailureStops) != 0 {
		encodingFailureStop = encodingFailureStops[0]
	}
	var t codecText
	if counted {
		t.decoded, t.units = c.CountedTextUnits()
		if c.Err() == ErrMismatch {
			c.wrapRejection(BoundedReaderSafety, "counted raw string length", c.Err(), failureStop)
		} else if errors.Is(c.Err(), ErrEncoding) {
			stop := encodingFailureStop
			if stop == "" {
				stop = failureStop
			}
			c.wrapRejection(UnsupportedGrammar, "raw string encoding", c.Err(), stop)
		}
		t.hasDecoded = c.Ok()
		t.wide = c.Width() == WideChars
		if !t.wide && c.Ok() {
			// Codepage bytes are kept as typed units: CP1252 has undefined
			// positions with no Unicode equivalent.
			for i := range t.units {
				t.units[i] = uint16(c.data[start+4+i])
			}
		}
		return t
	}
	t.decoded, _, _ = c.TextAt()
	if !c.Ok() {
		cause := c.Err()
		category := RejectionCategory("")
		field := ""
		switch {
		case errors.Is(cause, ErrShort), errors.Is(cause, ErrExtendedLength):
			category, field = BoundedReaderSafety, "length-prefixed string body"
		case errors.Is(cause, ErrEncoding):
			category, field = UnsupportedGrammar, "length-prefixed string encoding"
		}
		if category != "" {
			c.wrapRejection(category, field, cause, failureStop)
		}
		return t
	}
	t.hasDecoded = true
	prefix := c.data[start:c.At()]
	if len(prefix) > 2 && prefix[0] == 0xff && prefix[1] == 0xfe && prefix[2] == 0xff {
		t.tagged = true
		prefix = prefix[3:]
	}
	if len(prefix) == 0 {
		c.Fail(ErrMismatch)
		return t
	}
	switch {
	case prefix[0] < 0xff:
		t.lengthKind = 1
	case len(prefix) >= 3 && binary.LittleEndian.Uint16(prefix[1:]) != 0xffff:
		t.lengthKind = 3
	default:
		t.lengthKind = 7
	}
	header := int(t.lengthKind)
	if t.tagged {
		header += 3
	}
	body := c.data[start+header : c.At()]
	t.wide = t.tagged
	if t.wide {
		t.units = make([]uint16, len(body)/2)
		for i := range t.units {
			t.units[i] = binary.LittleEndian.Uint16(body[i*2:])
		}
	} else {
		t.units = make([]uint16, len(body))
		for i, unit := range body {
			t.units[i] = uint16(unit)
		}
	}
	return t
}

func (t codecText) string() string {
	if t.hasDecoded {
		return t.decoded
	}
	if t.wide {
		return string(utf16.Decode(t.units))
	}
	b := make([]byte, len(t.units))
	for i, u := range t.units {
		b[i] = byte(u)
	}
	return DecodeANSI(b)
}

func codecVectorWidth(fields []codecField) int {
	if len(fields) != 1 || len(fields[0].conditions) != 0 || fields[0].setVersion != 0 {
		return 0
	}
	switch fields[0].kind {
	case codecU8:
		return 1
	case codecU16:
		return 2
	case codecU32:
		return 4
	case codecU64Bits:
		return 8
	}
	return 0
}

func codecAllowed(field *codecField, word uint64) bool {
	if field.wordRange != nil && (int32(word) < field.wordRange[0] || int32(word) > field.wordRange[1]) {
		return false
	}
	if len(field.allowed) == 0 {
		return true
	}
	for _, allowed := range field.allowed {
		if uint32(word) == uint32(allowed) {
			return true
		}
	}
	return false
}
