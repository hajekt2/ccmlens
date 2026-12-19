package payload

// LiveControlProperties is the live-control property set: everything that decides how
// an object behaves when a person edits the document rather than when the
// engine composes it. It covers moving, resizing and hiding, the bound
// variable, tooltip and prompt, drop-down entries, and the mapping to an
// AcroForm field.
//
// A drawing object stores it inline when its live-editable flag is set, and the
// EDITABLE_PROPERTY table stores one per row.
//
// Its class base is 102, so the first block ordinal is 104. The plain fields
// before the first block are read field by field, as are the blocks after them
// up to the AcroForm group the class ends with. Blocks 106, 114, 115, 117 and
// 124 are crossed by their declared size where their contents are not read;
// 114 is read as the nested scoped object and 123 as its raw presence word,
// count and application OIs.
//
// Block 121 is the reason this class cannot simply be handed to End. It
// declares four bytes and then stores the page-name variable, a character count
// and the characters after them. The reader reads those fields to the end
// instead of trusting the declared size.

// LiveControlPropertiesBase is the class base. The first block ordinal is base + 2.
const LiveControlPropertiesBase int32 = 102

// liveControlPropertiesNamedFrom is the first version that carries the object's name,
// selection variable, prompt and validity.
const liveControlPropertiesNamedFrom int32 = 102

// A LiveControlProperties is one live-control property set.
type LiveControlProperties struct {
	Version    Version
	blockStart int // first outer block, after the plain fields
	// HideAllowed is the hidden-type enumeration. ResizeAllowed, MoveAllowed and
	// RotateAllowed are the three boolean manipulation permissions beside it.
	HideAllowed, ResizeAllowed, MoveAllowed, RotateAllowed int32
	// ChangeKind is the edit-change-type enumeration, and FormatChangeAllowed,
	// TypingAllowed and PropertyChangeAllowed the permissions beside it.
	ChangeKind                                                int32
	FormatChangeAllowed, TypingAllowed, PropertyChangeAllowed int32
	// LiveValidation is the live-validation enumeration.
	LiveValidation int32
	// ContentVariable is the OI of the variable the control's value is bound to,
	// and ObjectPropsAllowed is the object-properties permission word.
	ContentVariable, ObjectPropsAllowed int32
	// ButtonFunctionOI is the function used by a live control when its content-pick
	// mode is none.
	ButtonFunctionOI int32
	// ContentPickType is the content-pick enumeration and ListKind the list
	// type word.
	ContentPickType, ListKind int32
	// ToolTip is the tooltip string.
	ToolTip string
	// ListReturnVariableOI and ListDisplayVariableOI are the two variables a list
	// control binds, LinkVisited is the visited-link flag, and MultiSelectAllowed
	// and SortedListEnabled are the list's own flags.
	ListReturnVariableOI, LinkVisited, ListDisplayVariableOI int32
	MultiSelectAllowed, SortedListEnabled                    int32
	// Choices is the control's drop-down entries.
	Choices ChoiceList
	// EnableVariable is the enable-variable OI and Changed the changed flag.
	EnableVariable, Changed int32
	// Link is the hyperlink destination string.
	Link string
	// TextField is the text-field enumeration and MinTextWidth the minimum
	// text width word.
	TextField, MinTextWidth int32
	// Name is the control's name string, SelectionVariable the selection-variable
	// OI, PromptType the prompt enumeration, SelectionValue the selection-value
	// string, UserHidden the hidden-by-user flag and Valid the valid flag. All
	// six are stored from version 102 on, so HasName reports whether the payload
	// carries any of them.
	Name                          string
	SelectionVariable, PromptType int32
	SelectionValue                string
	UserHidden, Valid             int32
	HasName                       bool
	// ContentVariableIndex is the content-variable index word. Block 104.
	ContentVariableIndex int32
	// LinkType is the link-type enumeration and LinkOI the object the hyperlink
	// resolves to when it is not the literal destination in Link. Block 105.
	LinkType, LinkOI int32
	// FormMask is the input mask a form field validates against; FormFieldSource
	// and FormFieldOI are its source and OI. FormFieldRecord is the nested form-field
	// record in block 107.
	FormMask                     string
	FormFieldSource, FormFieldOI int32
	FormFieldRecord              *FormFieldRecord
	// StartButtonFunctionOI and EndButtonFunctionOI are the OIs of the functions a
	// button runs. Block 108.
	StartButtonFunctionOI, EndButtonFunctionOI int32
	// LiveCaption is the live caption string. Block 109.
	LiveCaption string
	// Inheritance is the inheritance enumeration word. Block 110.
	Inheritance int32
	// TabOrderNumber is the tab-order id, DesignerTabVisible the show-in-designer flag
	// and TabStopAllowed the allow-tab-stop flag. Block 111.
	TabOrderNumber, DesignerTabVisible, TabStopAllowed int32
	// UploadPrompt is the upload-prompt string. Block 112.
	UploadPrompt string
	// InLibrary is the in-library flag, block 113; OutlineTreeExcluded is the
	// exclude-from-outline-tree flag, block 116; TextPropertiesEditable is the
	// can-change-text-properties flag, block 118; RequireComment is the
	// require-comment flag, block 119.
	InLibrary, OutlineTreeExcluded         int32
	TextPropertiesEditable, RequireComment int32
	// Scoped is the scoped base object in block 114. Its nested object has its own
	// version and terminator.
	Scoped       *Scoped
	ScopedOffset int
	// ObjPropsVars is the list of variable OIs the object's editable properties
	// are bound to. Block 120.
	ObjPropsVars []int32
	// PageNameMode is the page-name method enumeration, PageNameVariableOI the
	// page-name variable OI and StaticPageName the static page-name string. The
	// last two are the fields that spill out of block 121.
	PageNameMode       int32
	PageNameVariableOI int32
	StaticPageName     string
	// EditRolesPresent is the edit-roles presence word and EditRoleOIs are the
	// application OIs in that collection. Block 123.
	EditRolesPresent int32
	EditRoleOIs      []int32
	EditRolesOffset  int
	// AcroForm is the block 125 group: how the control maps to a field in an
	// interactive PDF. It is nil when the object declares no AcroForm field.
	AcroForm       *AcroFormField
	AcroFormOffset int
	// Words are the scalars this package locates but cannot name: the JSON output
	// does not emit them.
	Words []int32
}

// An AcroFormField is the block 125 group: the interactive PDF form field a
// live control becomes on output.
//
// The whole group is stored only when Active is one. That is a value gate
// rather than a version gate, so a reader that expects the fields
// unconditionally misreads every payload that has no form field.
type AcroFormField struct {
	// Active is the acro-form-active flag.
	Active int32
	// Name is the field name the PDF carries.
	Name string
	// Required is the acro-form-required flag and Multiline the multi-line flag.
	Required, Multiline int32
	// ListType is the acro-form list-type enumeration and VariableListOI the
	// variable-list OI. A list type of AcroFormListInline is what puts the
	// entries in Choices rather than behind a variable.
	ListType, VariableListOI int32
	// Choices is present only for an inline list.
	Choices *ChoiceList
	// MaxLength is the acro-form maximum length. ExtraLength is a second stored
	// length word whose meaning is not established.
	MaxLength, ExtraLength int32
}

// Gate values the reader tests.
const (
	// acroFormActive is the acro-form-active value that puts the rest of the
	// group in the payload.
	acroFormActive int32 = 1
	// AcroFormListInline is the list-type value that carries its entries inline
	// instead of taking them from a variable.
	AcroFormListInline int32 = 2
)

// ReadLiveControlProperties reads one live-control property set and leaves the cursor
// after its terminator.
func ReadLiveControlProperties(c *Cursor) LiveControlProperties {
	obj := ReadObject(c, LiveControlPropertiesBase)
	RequireVersion(c, LiveControlPropertiesVersions, obj.Version)
	var e LiveControlProperties
	e.Version = obj.Version

	word := func() int32 {
		v := c.I32()
		e.Words = append(e.Words, v)
		return v
	}

	e.HideAllowed = c.I32()
	e.ResizeAllowed = c.I32()
	e.MoveAllowed = c.I32()
	e.ChangeKind = c.I32()
	e.FormatChangeAllowed = c.I32()
	e.TypingAllowed = c.I32()
	e.PropertyChangeAllowed = c.I32()
	e.LiveValidation = c.I32() // LiveValidation.
	e.ContentVariable = c.I32()
	word() // Unnamed stored word.
	word() // Unnamed stored word.
	e.ContentPickType = c.I32()
	e.ObjectPropsAllowed = c.I32()
	e.ListKind = c.I32()
	e.ButtonFunctionOI = c.I32() // ButtonFunctionOI.
	e.ToolTip = c.CountedText()
	e.ListReturnVariableOI = c.I32()
	e.LinkVisited = c.I32()
	e.ListDisplayVariableOI = c.I32()
	e.MultiSelectAllowed = c.I32()
	e.SortedListEnabled = c.I32()
	e.Choices = ReadChoiceList(c)
	e.EnableVariable = c.I32()
	c.Skip(4) // A word stepped over without being stored.
	e.Changed = c.I32()
	e.Link = c.CountedText()
	e.RotateAllowed = c.I32()
	e.TextField = c.I32()
	e.MinTextWidth = c.I32()

	if int32(e.Version) > liveControlPropertiesNamedFrom-1 {
		e.Name = c.CountedText()
		e.SelectionVariable = c.I32()
		e.PromptType = c.I32()
		e.SelectionValue = c.CountedText()
		e.UserHidden = c.I32()
		e.Valid = c.I32()
		e.HasName = c.Err() == nil
	}

	// The blocks, in order. Each declares its own size, and a block this
	// package reads only part of is closed with EndBlock so the next one starts
	// where it would have anyway.
	e.blockStart = c.At()
	if _, present := obj.Block(4); present { // 104
		e.ContentVariableIndex = c.I32()
	}
	if _, present := obj.Block(8); present { // 105
		e.LinkType = c.I32()
		e.LinkOI = c.I32()
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 106
		// Its own gate is a version below 107; version 125 is the newest version
		// read. The reader steps over the block by its declared size without
		// reading its fields.
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 107
		// The block opens with a word stored as a literal zero and not kept. Reading
		// the form mask from the first word would put every field in this block one
		// word early, so the skip is part of the format.
		c.Skip(4)
		e.FormMask = c.CountedText()
		e.FormFieldSource = c.I32()
		e.FormFieldOI = c.I32()
		if c.Ok() {
			info := ReadFormFieldRecord(c)
			e.FormFieldRecord = &info
		}
		obj.EndBlock(end)
	}
	if _, present := obj.Block(8); present { // 108
		e.StartButtonFunctionOI = c.I32()
		e.EndButtonFunctionOI = c.I32()
	}
	if _, present := obj.Block(SizeVariable); present { // 109
		e.LiveCaption = c.CountedText()
	}
	if _, present := obj.Block(4); present { // 110
		e.Inheritance = c.I32()
	}
	if _, present := obj.Block(12); present { // 111
		e.TabOrderNumber = c.I32()
		e.DesignerTabVisible = c.I32()
		e.TabStopAllowed = c.I32()
	}
	if _, present := obj.Block(SizeVariable); present { // 112
		e.UploadPrompt = c.CountedText()
	}
	if _, present := obj.Block(4); present { // 113
		e.InLibrary = c.I32()
	}
	if end, present := obj.BlockBody(SizeVariable); present { // Block 114 carries the nested scoped object.
		e.ScopedOffset = c.At()
		e.Scoped = readScoped(c)
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 115, the list items
		obj.EndBlock(end)
	}
	if _, present := obj.Block(4); present { // 116
		e.OutlineTreeExcluded = c.I32()
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 117
		obj.EndBlock(end)
	}
	if _, present := obj.Block(SizeVariable); present { // 118
		e.TextPropertiesEditable = c.I32()
	}
	if _, present := obj.Block(4); present { // 119
		e.RequireComment = c.I32()
	}
	if _, present := obj.Block(SizeVariable); present { // 120
		e.ObjPropsVars = readInt32List(c)
	}
	// Block 121 and the three fields that spill out of it.
	if _, present := obj.Block(4); present {
		e.PageNameMode = c.I32() // the one field the declared size covers
		e.PageNameVariableOI = c.I32()
		e.StaticPageName = c.CountedText()
	}
	if end, present := obj.BlockBody(4); present { // 122
		// This block is reserved; the reader steps over it.
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 123, the edit roles
		e.EditRolesOffset = c.At()
		e.EditRolesPresent = c.I32()
		count := c.I32()
		if count < 0 || int64(count)*4 > int64(end-c.At()) {
			c.Fail(ErrMismatch)
		} else {
			e.EditRoleOIs = make([]int32, 0, count)
			for i := int32(0); i < count && c.Ok(); i++ {
				e.EditRoleOIs = append(e.EditRoleOIs, c.I32())
			}
		}
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 124
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present { // 125
		e.AcroFormOffset = c.At()
		e.AcroForm = readAcroFormField(c)
		obj.EndBlock(end)
	}
	obj.End()
	return e
}

// Scoped is the scoped object carried by LiveControlProperties block 114.
//
// The scalar fields below follow the stored layout. The owned metadata records
// use their own versioned archive envelope.
type Scoped struct {
	Version                   Version
	TableNumber               int32
	OI                        int32
	Name                      string
	Expires                   float64
	Status                    int32
	MetadataOIs               []int32
	OwnedMetadataCount        int32
	OwnedMetadataCountPresent bool
	OwnedMetadata             []MetadataEntry
	OwnedMetadataOpaqueBytes  int
	OwnedMetadataOffset       int
	Block103Word              *int32
}

const scopedBase int32 = 100

// MetadataEntry is one owned-metadata entry.
//
// The owner table number and scoped metadata OI are plain fields; block 102
// carries the value text and value variable OI.
type MetadataEntry struct {
	Version          Version
	OwnerTableNumber int32
	MetadataOI       int32
	ValueText        string
	ValueVarOI       int32
}

// ReadMetadataEntry reads one owned-metadata entry and leaves the cursor
// after its terminator.
func ReadMetadataEntry(c *Cursor) MetadataEntry {
	obj := ReadObject(c, scopedBase)
	RequireVersion(c, MetadataEntryVersions, obj.Version)
	m := MetadataEntry{Version: obj.Version}
	m.OwnerTableNumber = c.I32()
	m.MetadataOI = c.I32()
	if end, present := obj.BlockBody(SizeVariable); present {
		m.ValueText = c.Text()
		m.ValueVarOI = c.I32()
		obj.EndBlock(end)
	}
	obj.End()
	return m
}

// readScoped reads the scoped object from the start of its nested block body.
func readScoped(c *Cursor) *Scoped {
	obj := ReadObject(c, scopedBase)
	RequireVersion(c, ScopedVersions, obj.Version)
	s := &Scoped{Version: obj.Version}
	s.TableNumber = c.I32()
	s.OI = c.I32()
	s.Name = c.Text()
	s.Expires = c.F64()
	s.Status = c.I32()

	// Block 102 is the older metadata list form. It is read only below version
	// 104; from version 104 the list is stored in block 104.
	if end, present := obj.BlockBody(SizeVariable); present {
		if int32(obj.Version) < 104 {
			count := c.I32()
			if count < 0 || int64(count)*4 > int64(end-c.At()) {
				c.Fail(ErrMismatch)
			} else {
				s.MetadataOIs = make([]int32, 0, count)
				for i := int32(0); i < count && c.Ok(); i++ {
					s.MetadataOIs = append(s.MetadataOIs, c.I32())
				}
			}
		}
		obj.EndBlock(end)
	}
	// Block 103 stores a discriminator and, when it is non-zero, one version
	// word. The reader reports the discriminator when present; the remaining
	// bytes stay bounded by the block.
	if end, present := obj.BlockBody(SizeVariable); present {
		if c.At()+4 <= end {
			word := c.I32()
			s.Block103Word = &word
			if word != 0 && c.At()+4 <= end {
				c.Skip(4)
			}
		}
		obj.EndBlock(end)
	}
	// Block 104 is the owned metadata collection. Its count precedes the
	// metadata entries. Each entry has its own version, declared block sizes and
	// terminator, so the collection is deterministic from the block start.
	if end, present := obj.BlockBody(SizeVariable); present {
		s.OwnedMetadataOffset = c.At()
		if end-c.At() < 4 {
			c.Fail(ErrMismatch)
		} else {
			s.OwnedMetadataCount = c.I32()
			s.OwnedMetadataCountPresent = c.Ok()
			if s.OwnedMetadataCount < 0 {
				c.Fail(ErrMismatch)
			} else {
				if int64(s.OwnedMetadataCount) > int64(end-c.At()) {
					c.Fail(ErrMismatch)
				} else {
					s.OwnedMetadata = make([]MetadataEntry, 0, s.OwnedMetadataCount)
					for i := int32(0); i < s.OwnedMetadataCount && c.Ok(); i++ {
						s.OwnedMetadata = append(s.OwnedMetadata, ReadMetadataEntry(c))
					}
					if c.Ok() && c.At() > end {
						c.Fail(ErrMismatch)
					}
					if c.Ok() {
						s.OwnedMetadataOpaqueBytes = end - c.At()
					}
				}
			}
		}
		obj.EndBlock(end)
	}
	obj.End()
	return s
}

// FormFieldRecord is the nested form-field appearance and sizing record owned by
// LiveControlProperties.
//
// Its field order is comb type, fill and line colours, line width, want-fill,
// auto-size, form spacing, form height, form width, and the version-gated
// allow-form-insert block.
type FormFieldRecord struct {
	CombKind          int32
	FillColor         Color
	LineColor         Color
	LineWidth         int32
	FillEnabled       int32
	AutoSized         int32
	FormSpace         int32
	FormHeight        int32
	FormWidth         int32
	FormInsertAllowed int32
}

const formFieldRecordBase int32 = 100

// ReadFormFieldRecord reads the nested form-field object reached inside
// LiveControlProperties block 107.
func ReadFormFieldRecord(c *Cursor) FormFieldRecord {
	obj := ReadObject(c, formFieldRecordBase)
	RequireVersion(c, FormFieldRecordVersions, obj.Version)
	var info FormFieldRecord
	info.CombKind = c.I32()
	info.LineColor = ReadColor(c)
	info.FillColor = ReadColor(c)
	info.LineWidth = c.I32()
	info.FillEnabled = c.I32()
	info.AutoSized = c.I32()
	info.FormSpace = c.I32()
	info.FormHeight = c.I32()
	info.FormWidth = c.I32()
	if _, present := obj.Block(4); present {
		info.FormInsertAllowed = c.I32()
	}
	obj.End()
	return info
}

// readAcroFormField reads the block 125 group.
func readAcroFormField(c *Cursor) *AcroFormField {
	var a AcroFormField
	a.Active = c.I32()
	if c.Err() != nil || a.Active != acroFormActive {
		if c.Err() != nil {
			return nil
		}
		return &a
	}
	a.Name = c.CountedText()
	a.Required = c.I32()
	a.Multiline = c.I32()
	a.ListType = c.I32()
	a.VariableListOI = c.I32()
	if a.ListType == AcroFormListInline && c.Ok() {
		items := ReadChoiceList(c)
		a.Choices = &items
	}
	a.MaxLength = c.I32()
	a.ExtraLength = c.I32()
	if c.Err() != nil {
		return nil
	}
	return &a
}

// readInt32List reads a word count followed by that many words.
func readInt32List(c *Cursor) []int32 {
	count := c.I32()
	if c.Err() != nil {
		return nil
	}
	if count < 0 || int64(count)*4 > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return nil
	}
	if count == 0 {
		return nil
	}
	list := make([]int32, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		list = append(list, c.I32())
	}
	return list
}

// ChoiceList is the entry list of a drop-down or multi-select control. It
// belongs to this class rather than being shared.
//
// Base 100, version 101. Each entry is a display string and a return value,
// both stored as a count followed by the characters.
type ChoiceList struct {
	Version Version
	Items   []ListItem
}

// A ListItem is one entry: what the control shows and what it returns.
type ListItem struct{ Display, Value string }

// ChoiceListBase is the class base for the entry list.
const ChoiceListBase int32 = 100

// ReadChoiceList reads one entry list and leaves the cursor after its
// terminator.
func ReadChoiceList(c *Cursor) ChoiceList {
	obj := ReadObject(c, ChoiceListBase)
	RequireVersion(c, ChoiceListVersions, obj.Version)
	var l ChoiceList
	l.Version = obj.Version
	count := c.I32()
	if c.Err() != nil {
		return l
	}
	// Each entry is at least two length words, so a count larger than the
	// remaining bytes allow cannot be one.
	if count < 0 || int64(count)*8 > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return l
	}
	l.Items = make([]ListItem, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		l.Items = append(l.Items, ListItem{Display: c.CountedText(), Value: c.CountedText()})
	}
	obj.End()
	return l
}
