package payload

// codecContext holds only typed values read from fields before the current one.
// A scope shares the values with its enclosing object so a nested list can
// reference its count and selectors without scanning source bytes.
type codecContext struct {
	version       Version
	effective     int32
	listFlag      int32
	width         CharWidth
	words         map[string]uint64
	counts        map[string]uint64
	readContext   ReadContext
	compiledWords bool
	readWords     []codecReadWord
	readParent    *codecContext
	readExports   []codecReadExport
}

func decodeCodecContext(c *Cursor, class *codecClass, listFlag int32, retain bool, visit codecVisitor, scope string, readContext ReadContext) codecValue {
	return decodeCodecReadContext(c, class, listFlag, retain, visit, scope, readContext, nil, nil, nil)
}

func decodeCodecContextWithListItemReader(c *Cursor, class *codecClass, listFlag int32, retain bool, visit codecVisitor, scope string, readContext ReadContext, exportWords map[string]uint64, exportPrefix string, listItemReader codecListItemReader) codecValue {
	value := decodeCodecReadContext(c, class, listFlag, retain, visit, scope, readContext, nil, nil, listItemReader)
	if retain {
		exportCodecWords(exportWords, exportPrefix, value.children)
	}
	return value
}

// decodeCodecChildField reads one nested class field into v. A field the caller
// keeps as a tree keeps the nested record's children too, and the nested
// scalars that later fields test are exported to x under the field's name.
func decodeCodecChildField(c *Cursor, field *codecField, x *codecContext, retain bool, visit codecVisitor, v *codecValue) {
	if field.class == nil {
		c.Fail(ErrMismatch)
		return
	}
	childContext := x.readContext
	childContext.ParentVersion = x.version
	var child codecValue
	if retain {
		child = decodeCodecContext(c, field.class, x.listFlag, true, visit, field.name, childContext)
	} else {
		child = decodeCodecReadContext(c, field.class, x.listFlag, false, visit, field.name, childContext, x, field.read.exports, nil)
	}
	v.version = child.version
	v.hasVersion = child.hasVersion
	v.readContext = child.readContext
	if retain {
		v.children = child.children
		if field.read != nil {
			for _, export := range field.read.exports {
				if scalar := child.field(export.name); scalar != nil {
					x.storeReadWord(export.slot, scalar.word)
				}
			}
		} else if x.words != nil {
			exportCodecWords(x.words, field.name, v.children)
		}
	}
}
