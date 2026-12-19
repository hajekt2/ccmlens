package payload

import "fmt"

// The OUTDEV family: an output device's control-object blob.
//
// OUTDEV.CONTENT is not a drawing object and not one of the blob families. It
// is a nested archive stream: a sixteen-bit lead-in, and then one control
// object chosen by the device's page description language.
//
// # The lead-in is sixteen bits, not thirty-two
//
// The lead-in is the half word 0xfc19, stored whether or not a control object
// follows. The payload of a device that produces XML or HTML holds the lead-in
// and no object.
// Read as a half word it is -999, the sentinel that selects whether the object
// carries its own version word. A half-word lead-in also places every field at
// an odd byte offset relative to the archive's word grid, so the 0x42f00757
// terminator never falls on a four-byte boundary in this payload.
//
// # The class is chosen by the row, not by the bytes
//
// The three control objects all declare class base 100 and two of them store
// the same version, so nothing inside the payload says which one it is. The
// discriminator is the device's own PDLTYPE column:
//
//	PDL 4, 16, 999   the PDF document control object
//	PDL 20, 29       the PDF/A control object
//	PDL 19, 28       the live-document control object
//	PDL 6, 17        the ink-jet data station
//	anything else    the lead-in and nothing after it
//
// This is the same arrangement as COMPONENT, whose COMPTYPE column selects the
// derived class, so the PDL is passed in the way a component type is.
// A PDL with no reader fails closed with the class named rather than being
// tried against the readers there are.
//
// # What the two PDF classes share
//
// The PDF/A object's block 102 stores the PDF document object's plain fields
// followed by the PDF document object's block 102. One record is read from two
// places.
//
// # The password buffers are consumed, not carried
//
// The record holds a sixteen-byte key gated on a flag and two sixty-five byte
// buffers. Sixty-five is sixty-four characters and a terminator, and the key is
// the width of an RC4 document key. This decoder reads those bytes to stay in
// step and records only whether each is set.

// OutputDeviceControlTag is the half-word lead-in every control-object blob
// begins with, and OutputDeviceControlTagBytes its width.
const (
	OutputDeviceControlTag      int16 = -999
	OutputDeviceControlTagBytes       = 2
)

// The class bases the three control objects use. All three are 100, so the
// first block ordinal is 102 in each.
const (
	PDFDocumentRecordBase      int32 = 100
	PDFAControlBase            int32 = 100
	LiveDocumentControlBase    int32 = 100
	LiveDocumentEncryptionBase int32 = 100
)

// An OutputDeviceControlKind names the control object a device's PDL selects.
type OutputDeviceControlKind string

// The control objects a PDL can select. Empty means the PDL selects none: the
// payload holds the lead-in and nothing after it.
const (
	OutputDeviceControlNone         OutputDeviceControlKind = ""
	OutputDeviceControlPDFDocument  OutputDeviceControlKind = "pdf-document"
	OutputDeviceControlPDFA         OutputDeviceControlKind = "pdf-a"
	OutputDeviceControlLiveDocument OutputDeviceControlKind = "live-document"
	OutputDeviceControlInkJet       OutputDeviceControlKind = "ink-jet-data-station"
)

// OutputDeviceControlClass reports which control object a PDL selects.
func OutputDeviceControlClass(pdlType int32) OutputDeviceControlKind {
	switch pdlType {
	case 4, 16, 999:
		return OutputDeviceControlPDFDocument
	case 20, 29:
		return OutputDeviceControlPDFA
	case 19, 28:
		return OutputDeviceControlLiveDocument
	case 6, 17:
		return OutputDeviceControlInkJet
	default:
		return OutputDeviceControlNone
	}
}

// An OutputDeviceControl is one whole OUTDEV.CONTENT value.
type OutputDeviceControl struct {
	// Kind is the class the row's PDL selected, before any of it was read.
	Kind OutputDeviceControlKind
	// Version is the control object's own version word, absent when the
	// payload holds nothing but the lead-in.
	Version Version
	// Exactly one of these is set, and none is when the payload is the lead-in
	// alone.
	PDFDocument  *PDFDocumentRecord
	PDFA         *PDFAControl
	LiveDocument *LiveDocumentControl
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset after the object's terminator, which for this family
	// is the end of the payload.
	End int
}

// A PDFDocumentSettings is the PDF document control record.
//
// The PDF document control stores it as its plain fields plus its block 102;
// the PDF/A control stores the same record inside its own block 102.
type PDFDocumentSettings struct {
	// Word is the first field. No export names it, so it is carried rather than
	// labelled.
	Word int32
	// Flags is the second field, reported as the raw stored word.
	Flags int32
	// Security is the word that gates the document key.
	Security int32
	// HasSecurityKey reports a non-zero sixteen-byte document key, and
	// PasswordsSet reports the two sixty-five byte buffers in stored order. The
	// bytes themselves are deliberately not carried; see the file comment.
	HasSecurityKey bool
	PasswordsSet   [2]bool
	// Opaque is the twenty-byte field stored as a raw run. Its fields are not
	// named, so it is carried whole.
	Opaque []byte
	// Strings are the two unnamed strings that close the record.
	Strings [2]string
}

// A PDFDocumentRecord is one PDF document control record.
type PDFDocumentRecord struct {
	Settings PDFDocumentSettings
	// Trailing is the single word of block 103.
	Trailing int32
}

// A PDFAControl is one PDF/A control object.
// The four leading strings are the destination profile name, output condition
// id, info subject and info keywords, in that stored order.
type PDFAControl struct {
	DestinationProfileName string
	OutputConditionID      string
	InfoSubject            string
	InfoKeywords           string
	// ProfileBytes is the length of the embedded destination profile. The
	// profile itself is an ICC blob rather than archive structure, so its
	// length is carried and its bytes are stepped over.
	ProfileBytes int
	Settings     PDFDocumentSettings
	Trailing     int32
}

// A LiveDocumentControl is one live-document control object.
type LiveDocumentControl struct {
	// Discarded is the word after the version, reported as stored.
	Discarded int32
	// Value is the plain word stored at every version. From version 103 the
	// encryption settings record follows the block.
	Value int32
	// Setting is the single word of block 102.
	Setting int32
	// Encryption is present from version 103.
	Encryption *LiveDocumentEncryption
}

// LiveDocumentFolder is the folder selector of the live-document encryption
// settings.
type LiveDocumentFolder int32

const (
	LiveDocumentFolderContent            LiveDocumentFolder = 1
	LiveDocumentFolderObjects            LiveDocumentFolder = 2
	LiveDocumentFolderSettings           LiveDocumentFolder = 3
	LiveDocumentFolderData               LiveDocumentFolder = 4
	LiveDocumentFolderDocumentProperties LiveDocumentFolder = 5
	LiveDocumentFolderDLF                LiveDocumentFolder = 6
)

// A LiveDocumentEncryption is one live-document XML encryption settings record.
type LiveDocumentEncryption struct {
	Version Version
	// Folders are the four per-folder settings in stored order: the Data,
	// Content, document-properties, and DLF settings. Objects and Settings have
	// no stored setting in this record.
	Folders [4]int32
}

// Setting returns the stored raw setting for a live-document folder.
//
// Only Content, Data, document-properties, and DLF have stored words; Objects
// and Settings are valid folder values but have no stored setting in this
// record. The raw setting remains an integer because value 1 is the only
// established encrypted value, not a complete label table.
func (e LiveDocumentEncryption) Setting(folder LiveDocumentFolder) (int32, bool) {
	switch folder {
	case LiveDocumentFolderContent:
		return e.Folders[1], true
	case LiveDocumentFolderData:
		return e.Folders[0], true
	case LiveDocumentFolderDocumentProperties:
		return e.Folders[2], true
	case LiveDocumentFolderDLF:
		return e.Folders[3], true
	default:
		return 0, false
	}
}

// liveDocumentEncryptionFrom is the first live-document control version that stores
// the encryption settings record after its block.
const liveDocumentEncryptionFrom int32 = 103

// pdfDocumentPasswordsFrom is the version above which the record's password
// buffers are stored unconditionally. At or below it they are present only when
// the security word is non-zero.
const pdfDocumentPasswordsFrom int32 = 103

// The fixed-width raw members of the PDF document control record.
const (
	pdfSecurityKeyBytes = 0x10
	pdfPasswordBytes    = 0x41
	pdfOpaqueBytes      = 0x14
)

// ReadOutputDeviceControl reads one OUTDEV.CONTENT value for a device whose
// PDLTYPE is pdlType.
//
// An empty value and a value holding only the lead-in are both well formed: the
// first is a device that never had a control object, the second one whose PDL
// selects none. Both return a result with no object and End at the payload's
// end, because there is nothing there that failed to parse.
func ReadOutputDeviceControl(data []byte, pdlType int32) OutputDeviceControl {
	return readOutputDeviceControl(New(data), data, pdlType)
}

func readOutputDeviceControl(c *Cursor, data []byte, pdlType int32) OutputDeviceControl {
	out := OutputDeviceControl{Kind: OutputDeviceControlClass(pdlType)}
	if len(data) == 0 {
		return out
	}
	if int16(c.U16()) != OutputDeviceControlTag {
		out.Stopped = "control blob lead-in"
		return out
	}
	if c.Remaining() == 0 {
		// The lead-in and nothing after it. A PDL that selects a class and
		// still stores no object is a contradiction worth naming rather than
		// reporting as read.
		if out.Kind != OutputDeviceControlNone {
			out.Stopped = string(out.Kind) + " object is missing"
			return out
		}
		out.End = c.At()
		return out
	}
	switch out.Kind {
	case OutputDeviceControlPDFDocument:
		out.PDFDocument = readPDFDocumentRecord(c, &out)
	case OutputDeviceControlPDFA:
		out.PDFA = readPDFAControl(c, &out)
	case OutputDeviceControlLiveDocument:
		out.LiveDocument = readLiveDocumentControl(c, &out)
	default:
		// Either a PDL whose class has no reader, or one that selects no class at all
		// and yet stores bytes. Neither may be read with a reader picked by trying them.
		out.Stopped = fmt.Sprintf("no implemented reader for PDL %d", pdlType)
		return out
	}
	return finishOutputDeviceControl(c, out, len(data))
}

// finishOutputDeviceControl settles whether a reader consumed the payload
// exactly, on the same terms as a component read.
func finishOutputDeviceControl(c *Cursor, out OutputDeviceControl, size int) OutputDeviceControl {
	switch {
	case c.Err() != nil:
		// A named stop from the cursor wins over the class being read: a
		// version ceiling names both the class and the version it carried, and
		// "pdf-a object" would bury that.
		if stop := c.Stop(); stop != "" {
			out.Stopped = stop
		} else {
			out.Stopped = string(out.Kind) + " object"
		}
	case c.At() != size:
		out.Stopped = "the reader did not reach the end of the payload"
	default:
		out.End = c.At()
	}
	return out
}

// readPDFDocumentRecord reads a PDF document control record.
func readPDFDocumentRecord(c *Cursor, out *OutputDeviceControl) *PDFDocumentRecord {
	obj := ReadObject(c, PDFDocumentRecordBase)
	RequireVersion(c, PDFDocumentRecordVersions, obj.Version)
	out.Version = obj.Version
	value := &PDFDocumentRecord{}
	value.Settings = readPDFSecurityRun(c, obj.Version)
	if end, present := obj.BlockBody(SizeVariable); present {
		readPDFDocumentTail(c, &value.Settings)
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present {
		value.Trailing = c.I32()
		obj.EndBlock(end)
	}
	obj.End()
	return value
}

// readPDFAControl reads a PDF/A control object.
func readPDFAControl(c *Cursor, out *OutputDeviceControl) *PDFAControl {
	obj := ReadObject(c, PDFAControlBase)
	RequireVersion(c, PDFAControlVersions, obj.Version)
	out.Version = obj.Version
	value := &PDFAControl{}
	value.DestinationProfileName = c.Text()
	value.OutputConditionID = c.Text()
	value.InfoSubject = c.Text()
	value.InfoKeywords = c.Text()
	length := c.I32()
	if c.Err() != nil {
		return value
	}
	if length < 0 || int64(length) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return value
	}
	value.ProfileBytes = int(length)
	c.Skip(int(length))
	if end, present := obj.BlockBody(SizeVariable); present {
		value.Settings = readPDFSecurityRun(c, obj.Version)
		readPDFDocumentTail(c, &value.Settings)
		obj.EndBlock(end)
	}
	if end, present := obj.BlockBody(SizeVariable); present {
		value.Trailing = c.I32()
		obj.EndBlock(end)
	}
	obj.End()
	return value
}

// readPDFSecurityRun reads the first half of the PDF document control record:
// two words, the security flag, the key it gates, and the two password buffers.
//
// version is the enclosing object's, because the buffers are gated on it. At
// or below pdfDocumentPasswordsFrom the buffers are present only when the
// security word is non-zero.
func readPDFSecurityRun(c *Cursor, version Version) PDFDocumentSettings {
	var out PDFDocumentSettings
	out.Word = c.I32()
	out.Flags = c.I32()
	out.Security = c.I32()
	if c.Err() != nil {
		return out
	}
	if out.Security != 0 {
		out.HasSecurityKey = anySet(c.Bytes(pdfSecurityKeyBytes))
	}
	if out.Security != 0 || abs32(int32(version)) > pdfDocumentPasswordsFrom {
		out.PasswordsSet[0] = anySet(c.Bytes(pdfPasswordBytes))
		out.PasswordsSet[1] = anySet(c.Bytes(pdfPasswordBytes))
	}
	return out
}

// readPDFDocumentTail reads the second half of the record: the twenty opaque
// bytes and the two strings.
func readPDFDocumentTail(c *Cursor, out *PDFDocumentSettings) {
	if body := c.Bytes(pdfOpaqueBytes); body != nil {
		out.Opaque = append([]byte(nil), body...)
	}
	out.Strings[0] = c.Text()
	out.Strings[1] = c.Text()
}

// readLiveDocumentControl reads a live-document control object.
//
// Its shape is the one exception in this family: the record stores a nested
// object after its block rather than before it, so the block list is walked by
// hand and End is left to consume the terminator once the nested object has
// closed its own.
func readLiveDocumentControl(c *Cursor, out *OutputDeviceControl) *LiveDocumentControl {
	obj := ReadObject(c, LiveDocumentControlBase)
	RequireVersion(c, LiveDocumentControlVersions, obj.Version)
	out.Version = obj.Version
	value := &LiveDocumentControl{}
	value.Discarded = c.I32()
	value.Value = c.I32()
	if _, present := obj.Block(4); present {
		value.Setting = c.I32()
	}
	obj.MarkTail()
	if abs32(int32(obj.Version)) >= liveDocumentEncryptionFrom {
		value.Encryption = readLiveDocumentEncryption(c)
	}
	obj.End()
	return value
}

// readLiveDocumentEncryption reads a live-document XML encryption settings
// record.
func readLiveDocumentEncryption(c *Cursor) *LiveDocumentEncryption {
	obj := ReadObject(c, LiveDocumentEncryptionBase)
	RequireVersion(c, LiveDocumentEncryptionVersions, obj.Version)
	out := &LiveDocumentEncryption{Version: obj.Version}
	for i := 0; i < 3; i++ {
		out.Folders[i] = c.I32()
	}
	if _, present := obj.Block(4); present {
		out.Folders[3] = c.I32()
	}
	obj.End()
	return out
}

// anySet reports whether a raw fixed-width member holds anything, and is how a
// buffer this decoder must not carry still yields the one fact worth reporting.
// A nil slice is a failed read, which is not a set field.
func anySet(body []byte) bool {
	for _, b := range body {
		if b != 0 {
			return true
		}
	}
	return false
}
