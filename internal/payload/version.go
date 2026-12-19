package payload

import (
	"errors"
	"fmt"
)

// Version ceilings.
//
// Every class here is supported from one revision of the format, and a
// repository from a newer release can carry a revision that support does not
// cover. The archive's framing hides that in the two ways that matter. A
// block-framed class steps over a block it does not know by the block's own
// declared size, so a newer payload still lands on the terminator with a field
// silently missing from the output. A class with no framing loses its position
// outright, and the derived class's terminator absorbs the error often enough
// that the exact-consumption check does not always catch that either.
//
// So exact consumption is not sufficient on its own. It says the reader landed
// where the payload ends, not that the reader knew every field in between. What
// says the second thing is the version word, and a class declares the newest
// version its support accounts for.
//
// The response to a version past that is to stop with the class and the version
// named, not to read what can be read. A design from a newer release is
// refused rather than opened with parts missing, which is the same fail-closed
// rule the rest of this package follows: an unsupported structure returns
// nothing, never a partial guess.
//
// # Why a ceiling and not a range
//
// The bound is one-sided: it checks compatibility, not complete coverage of
// every form. Individual readers additionally refuse older, signed or
// context-dependent forms they do not read. A universal floor at the class base
// would also reject valid unframed records: a colour record is stored at
// version 0, below its own class base of 100, where the record stores its two
// words and no terminator. A floor at the class base would fail those records
// for no reason.
//
// A ceiling also subsumes the check a floor was meant to provide. A version
// word read at the wrong offset is an arbitrary number, and an arbitrary number
// is far more likely to exceed the ceiling than to sit under it - a stray
// 12,345 fails against a colour record's 101 exactly as a genuine newer
// revision would.
//
// The comparison is by magnitude, because that is the format's own ordering. A
// negative version numbers its blocks downward and Version.Has compares
// absolute values, so -108 carries strictly more than -100 does in exactly the
// way 108 carries more than 100.

// ErrVersion reports a class version past the newest this package supports. It
// is a decode failure like any other structural mismatch: the payload may be
// perfectly well formed and simply newer than this reader.
var ErrVersion = errors.New("payload class version past the supported version")

// A ClassVersion is the newest revision of one record this package reads.
type ClassVersion struct {
	// Code is the stable support token for this record. It is what a report
	// quotes back. The code is stable across rewordings of Label; Label is
	// not.
	Code string
	// Label describes the record in the format's own terms. It is what the stop
	// names, so it has to say which structure stopped in terms of the stored
	// format.
	Label string
	// The newest version this package reads, compared by magnitude.
	Supported int32
}

// Covers reports whether a version word is within the version this package reads.
//
// The magnitudes are taken in int64 rather than int32 because negating the most
// negative int32 does not change it, and a check that fails closed must not let
// the one word it cannot negate through.
func (r ClassVersion) Covers(v Version) bool {
	return magnitude(int32(v)) <= magnitude(r.Supported)
}

func magnitude(v int32) int64 {
	if v < 0 {
		return -int64(v)
	}
	return int64(v)
}

// Stop renders the named stop for a version past the supported one.
func (r ClassVersion) Stop(v Version) string {
	return fmt.Sprintf("%s version %d is past the version this build reads, %d [%s]",
		r.Label, int32(v), r.Supported, r.Code)
}

// RequireVersion stops the read unless the class covers the version.
//
// It is called immediately after the version word is read, which is the only
// point where stopping costs nothing: nothing after it has been interpreted
// yet, so the payload is refused rather than half decoded. It needs no return
// value because the cursor's error is sticky - every read after this one is a
// no-op returning a zero, so the decoder reads no further whether or not its
// caller remembered to check.
func RequireVersion(c *Cursor, r ClassVersion, v Version) {
	if c.Err() != nil || r.Covers(v) {
		return
	}
	c.FailWith(ErrVersion, r.Stop(v))
}

// The newest supported version of every class this package reads.
//
// Two kinds of bound appear here. Where the format states a version for the
// class, that is the bound. Where it does not, the bound is the newest version
// whose fields this package reads.
var (
	// The drawing-object base class and the derived classes component.go
	// registers.
	DrawingObjectVersions   = ClassVersion{Code: "CLS-001", Label: "the drawing-object base record", Supported: -184}
	ReferenceRecordVersions = ClassVersion{Code: "CLS-002", Label: "a reference drawing object", Supported: -102}
	PolygonRecordVersions   = ClassVersion{Code: "CLS-003", Label: "a polygon drawing object", Supported: -102}
	GroupRecordVersions     = ClassVersion{Code: "CLS-004", Label: "a group drawing object", Supported: -102}
	TextFrameRecordVersions = ClassVersion{Code: "CLS-005", Label: "a text-frame drawing object", Supported: -102}
	BarcodeRecordVersions   = ClassVersion{Code: "CLS-006", Label: "a barcode drawing object", Supported: -102}
	TableRecordVersions     = ClassVersion{Code: "CLS-007", Label: "a table drawing object", Supported: -108}
	TableRowVersions        = ClassVersion{Code: "CLS-008", Label: "a table row", Supported: -109}
	TableColumnVersions     = ClassVersion{Code: "CLS-009", Label: "a table column", Supported: -103}
	TableCellVersions       = ClassVersion{Code: "CLS-010", Label: "a table cell", Supported: -105}
	TextRecordVersions      = ClassVersion{Code: "CLS-011", Label: "a text body", Supported: TextRecordVersion}

	// The image, text-box and container classes have no entry because they
	// have no version word: every gate in them compares against the drawing-object
	// version, which the base class's own ceiling already bounds.

	// The classes nested inside them.
	ComponentRuleVersions               = ClassVersion{Code: "CLS-012", Label: "a usage rule", Supported: 108}
	TextRuleVersions                    = ClassVersion{Code: "CLS-013", Label: "a usage rule stored in a text body", Supported: 104}
	MetadataRecordVersions              = ClassVersion{Code: "CLS-014", Label: "an object's metadata properties", Supported: 105}
	StoredLiveControlPropertiesVersions = ClassVersion{Code: "CLS-015", Label: "the stored form of editable properties", Supported: 101}
	LiveControlPropertiesVersions       = ClassVersion{Code: "CLS-016", Label: "editable properties", Supported: 125}
	ScopedVersions                      = ClassVersion{Code: "CLS-017", Label: "a scoped string", Supported: 104}
	MetadataEntryVersions               = ClassVersion{Code: "CLS-018", Label: "an object reference's metadata", Supported: 102}
	SubscribeVersions                   = ClassVersion{Code: "CLS-019", Label: "a subscription entry", Supported: 101}
	ColorVersions                       = ClassVersion{Code: "CLS-020", Label: "a colour record", Supported: 101}
	ColorSchemeVersions                 = ClassVersion{Code: "CLS-021", Label: "an extended colour record", Supported: 105}
	ObjectMetadataVersions              = ClassVersion{Code: "CLS-022", Label: "an object-metadata record", Supported: 103}
	ParagraphFormatVersions             = ClassVersion{Code: "CLS-023", Label: "a paragraph-value record", Supported: 108}
	ChoiceListVersions                  = ClassVersion{Code: "CLS-024", Label: "a list-items record", Supported: 101}
	FormFieldRecordVersions             = ClassVersion{Code: "CLS-025", Label: "a form-field record", Supported: 102}
	GridContainerVersions               = ClassVersion{Code: "CLS-026", Label: "a grid container", Supported: 102}
	GridStructureVersions               = ClassVersion{Code: "CLS-027", Label: "a grid layout structure", Supported: 102}
	LogicalCellVersions                 = ClassVersion{Code: "CLS-028", Label: "a logical cell", Supported: 112}
	ContainedItemVersions               = ClassVersion{Code: "CLS-029", Label: "a contained reference", Supported: 101}
	DrawingObjectRefVersions            = ClassVersion{Code: "CLS-030", Label: "a drawing-object reference", Supported: 101}
	ContainedObjPropsVersions           = ClassVersion{Code: "CLS-031", Label: "a contained object's properties", Supported: 107}

	RevisionListVersions           = ClassVersion{Code: "CLS-032", Label: "the revision-reference list", Supported: 102}
	RevisionReferenceEntryVersions = ClassVersion{Code: "CLS-033", Label: "a revision-reference entry", Supported: 105}

	// The whole-object families, whose payload is one framed object. These
	// three name the repository column the payload was read from, which is a
	// column the holder of the repository owns and reads for themselves.
	SectionBlobVersions    = ClassVersion{Code: "CLS-034", Label: "SECTION.CONTENT", Supported: 103}
	MessageBlobVersions    = ClassVersion{Code: "CLS-035", Label: "MESSAGE.CONTENT", Supported: 104}
	StyleUseBlobVersions   = ClassVersion{Code: "CLS-036", Label: "STYLE_USE.STYLEBLOB", Supported: 93}
	EncodingSourceVersions = ClassVersion{Code: "CLS-037", Label: "an encoding-source record", Supported: 101}

	// The output-device control objects, chosen by the device's PDLTYPE rather
	// than by anything in the payload.
	PDFDocumentRecordVersions      = ClassVersion{Code: "CLS-038", Label: "a PDF document control object", Supported: 104}
	PDFAControlVersions            = ClassVersion{Code: "CLS-039", Label: "a PDF/A control object", Supported: 104}
	LiveDocumentControlVersions    = ClassVersion{Code: "CLS-040", Label: "a live-document control object", Supported: 103}
	LiveDocumentEncryptionVersions = ClassVersion{Code: "CLS-041", Label: "a live-document XML encryption settings record", Supported: 102}

	// Component's bound is its class version.
	ComponentVersions    = ClassVersion{Code: "CLS-042", Label: "a component record", Supported: 114}
	CompiledCodeVersions = ClassVersion{Code: "CLS-045", Label: "a compiled rule record", Supported: 355}
)
