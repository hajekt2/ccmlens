package payload

// The enumeration that says what a Message row of an Exstream design actually
// is, owned once.
//
// One table holds three design object classes. A repository stores every page,
// paragraph and legacy message in MESSAGE and tells them apart by the
// MSGPAGETYPE column; a compiled package stores the same rows as catalog
// objects and labels them "Page" or "Message". Neither label is the class on
// its own, and reading a row as the wrong class gives one object two names.
//
// The value set is declared as an entity:
//
//	<!ENTITY % enumMessagePageType
//	    "( text | graphic | insert | both | page | msg-analysis |
//	       multipleup | form | paragraph)">
//
// Position is the contract, as it is for every other table in this package: the
// stored code is the ordinal of its value.
//
// It lives in payload rather than in either CLI: it is knowledge about what
// the artifacts store, and the same enumeration reaches both CLIs.
var MessagePageTypes = []string{
	"text", "graphic", "insert", "both", "page", "msg-analysis",
	"multipleup", "form", "paragraph",
}
