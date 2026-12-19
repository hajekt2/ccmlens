package payload

// ColorScheme is a named colour scheme: a pair of colours, and a list of named
// overrides that each carry a pair of their own.
//
// A text body's accessibility record stores one when the word before it is not
// zero. It is the only field in that record gated on a value rather than on a
// version.
//
// Its class base is 104; version 105 is the newest version read.

// ColorSchemeBase is the class base. A scheme carries a terminator whenever its
// version exceeds the base.
const ColorSchemeBase int32 = 104

// colorSchemeFixedEntries is the number of overrides a scheme stores below
// version 104, where the list has no count word.
const (
	colorSchemeFixedEntries = 6
)

// colorSchemeEntryMinBytes is the smallest an override can be: a word, an empty
// string, two narrow colours and a word.
const colorSchemeEntryMinBytes = 20

// A ColorSchemeEntry is one named override.
type ColorSchemeEntry struct {
	Word  int32
	Name  string
	Fore  Color
	Back  Color
	Trail int32
}

// A ColorScheme is one colour scheme.
type ColorScheme struct {
	Version Version
	// Flag is the word after the version: the scheme's variable OI. When it is
	// zero the scheme stores no overrides at all, not even a count. A component
	// whose text stores a scheme lists that variable in COMPONENT_X_VAR.
	Flag int32
	// Fore and Back are the scheme's own pair.
	Fore, Back Color
	// Extra is the pair behind the version gate at 0x66.
	Extra [2]int32
	// Entries are the named overrides.
	Entries []ColorSchemeEntry
}
