package designstate

// The construction rules of the contract's own leaf values, owned here rather
// than once per producer.
//
// Both producers construct the same contract shapes. Two rules belong to the
// contract rather than to either source: which member of a Color its Kind
// selects, and which contract path a producer declares when a reference has no
// name. Both are enforced here so neither can vary by producer.
//
// The availability paths are contract paths, and the path set is derived from
// the contract types. Declaring a path through these helpers cannot misspell a
// path or silently stop declaring an absence.
//
// Source-shaped work stays outside: SQL closure on one side and catalog
// resolution on the other are two things, and a fact one source proves and the
// other does not is not a construction rule.

// The contract paths a producer declares an absence at, issued here so that
// both producers name the same path for the same absence.
//
// Only the paths more than one producer has reason to declare are constants.
// A path only one source can ever be unable to fill - the package's format
// generation, the design side's sixty-six variable-settings columns - is that
// source's own vocabulary and stays there.
const (
	// PathObjectOwner and PathObjectContains are the two structural edges. A
	// package proves neither and says so; a repository proves both.
	PathObjectOwner    = "owner"
	PathObjectContains = "contains"

	// PathText is an object's wording, and PathTextBlocks its paragraph
	// formatting. Either source can fail to produce either: a repository whose
	// payload rows did not decode, a package whose Page wording sits behind a
	// graphic wrapper this build does not read.
	PathText       = "text"
	PathTextRuns   = "text[].runs"
	PathTextBlocks = "text[].blocks"
	// PathTextOrder is the box ordinal. It is declarable because a projection
	// can synthesize one box where the source stored none, and an ordinal the
	// source never stated must not read as evidence once a broader declaration
	// over it turns comparable.
	PathTextOrder = "text[].order"

	// PathComposedText is the composed stream of an
	// owner, and PathComposedTextBlocks its paragraph formatting. Both
	// producers have reason to declare them: a package whose wrapper walk
	// stopped inside the composition, and a repository, whose reconstruction of
	// the composition rests on edges a payload may not state.
	PathComposedText       = "composed_text"
	PathComposedTextBlocks = "composed_text[].blocks"

	// The composed run paths are the twins of the authored run paths below.
	// They are separate because the two streams are separate questions, and a
	// producer that resolves a font or named colour in one and not the other has
	// to be able to say so.
	PathComposedRunFont           = "composed_text[].runs[].font"
	PathComposedRunFontRef        = "composed_text[].runs[].font.ref"
	PathComposedRunFontDecoration = "composed_text[].runs[].font.decoration"
	PathComposedRunNamedColor     = "composed_text[].runs[].color.named_color"

	// PathRunFont is the resolved font of a run and PathRunFontRef its
	// reference. They are separate because the reference resolves when the row
	// behind it does not: a run names the font object either way.
	PathRunFont           = "text[].runs[].font"
	PathRunFontRef        = "text[].runs[].font.ref"
	PathRunFontDecoration = "text[].runs[].font.decoration"

	// PathRunNamedColor is the colour object a named-colour run points at.
	// Neither source always resolves it: a repository run can state a named
	// colour with no stored OI, and a package carries a palette value with no
	// per-entry OI link at all.
	PathRunNamedColor = "text[].runs[].color.named_color"

	// PathVariableSettingsDefaults is a variable's stored default values. Both
	// sources can fail to produce the whole collection: a repository schema
	// without E_DEFAULT_VALUE stores none, and a package whose default entry
	// framing did not validate decodes only a prefix of the declared entries.
	// The collection is one path rather than one per entry because an entry is
	// identified by its own stored sequence and language, so there is no member
	// a producer could fail to fill independently.
	PathVariableSettingsDefaults = "variable_settings.defaults"

	// PathVariableSettingsValidationFunctionName is the name of the function a
	// variable's validation points at. The reference carries the oi either way,
	// and the name resolves only when the function's own row did: a repository
	// states the function as a VALFUNC_OI on E_VARIABLE and its name in
	// EFUNCTION, so one read can state the reference and not the word.
	PathVariableSettingsValidationFunctionName = "variable_settings.validation.function.name"
)

// ObjectPath prefixes an object-scope path for declaration at document scope.
// The two scopes carry the same paths under different prefixes, and a producer
// that concatenated them by hand would be spelling the prefix as well.
func ObjectPath(path string) string { return ObjectFieldPrefix + path }

// NewRef builds a reference to a design object.
//
// The object type is the contract's own vocabulary, and passing a bare string
// would let one design object be called two things: a literal spelling of
// "font" or "variable" in one producer and the ObjectTypeFont or
// ObjectTypeVariable constant in the other agree only until one of them drifts.
//
// An OI of zero means the source stated no identifier, which is a real
// difference from an object at OI zero only because no design object has one.
func NewRef(objectType, name string, oi int64) Ref {
	return Ref{ObjectType: objectType, Name: name, OI: oi}
}

// RefPointer is NewRef for the members that carry a reference optionally.
func RefPointer(objectType, name string, oi int64) *Ref {
	ref := NewRef(objectType, name, oi)
	return &ref
}

// Named reports whether a reference resolved to a name.
//
// An unnamed reference is not a defect and is not dropped: the OI still pairs
// the object with the same object read from the other source, which is the
// whole point of pairing by OI. It is a declarable absence, and the producer
// declares it at the path the reference sits in.
func (r Ref) Named() bool { return r.Name != "" }

// NewRGBColor, NewCMYKColor and NewNamedColor are the only three ways to build
// a Color, so its documented invariant - the kind selects exactly one member -
// is true by construction rather than by two producers each remembering it.
//
// A named colour's reference is optional because the two sources prove
// different amounts of it. A repository resolves the colour object and passes
// its reference; a package carries selector 50 and a palette value with no OI
// link, so it passes nil and declares PathRunNamedColor. What neither can do
// any more is emit a named colour carrying channels, or an rgb colour carrying
// no channels.
func NewRGBColor(red, green, blue int64) *Color {
	return &Color{Kind: ColorRGB, RGB: &RGB{Red: red, Green: green, Blue: blue}}
}

func NewCMYKColor(cyan, magenta, yellow, black int64) *Color {
	return &Color{Kind: ColorCMYK,
		CMYK: &CMYK{Cyan: cyan, Magenta: magenta, Yellow: yellow, Black: black}}
}

func NewNamedColor(ref *Ref) *Color {
	return &Color{Kind: ColorNamed, NamedColor: ref}
}
