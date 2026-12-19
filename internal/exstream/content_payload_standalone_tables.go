package exstream

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// A standaloneTable reads the CONTENT cell of a table that stores one whole
// record per row.
//
// COMPONENT and LIBRARYCOMPONENT name the class inside their cell with their own
// COMPTYPE column, so those cells enter through the component entry point. Three
// tables that describe standalone objects hold a record no such column names: the
// owner table names the stored class by the class that owns the column, and
// OUTDEV selects it per row by the device's own PDLTYPE, which names the control
// object class the cell stores. The owner table, plus one row column
// where the class varies inside the table, is therefore the selector this decoder
// needs, in the same way COMPTYPE is the selector for a component. Each reader
// below calls the class reader for its cell, and owns the verdict the row
// publishes.
type standaloneTable struct {
	// selector names the row column whose value chooses the class inside the
	// cell. The editable-property and section tables store one class each, so
	// they name no column and their reader is called with zero.
	selector string
	read     func(result *ContentPayloadDecodeResult, content []byte, selector int64)
}

var standaloneTables = map[string]standaloneTable{
	"EDITABLE_PROPERTY": {read: adaptStandaloneEditableProperties},
	"SECTION":           {read: adaptStandaloneSection},
	"OUTDEV":            {selector: "PDLTYPE", read: adaptStandaloneOutputDevice},
}

// decodeRowContentPayload reads one stored CONTENT cell the way its row says to.
// A LIBRARYCOMPONENT names its class in the row's own COMPTYPE column; the three
// standalone tables name their family in the table, and OUTDEV narrows that choice
// again per row by PDLTYPE. One route serves every table and every backend, so no
// kind carries an exception of its own.
func decodeRowContentPayload(table string, row map[string]string) ContentPayloadDecodeResult {
	if decoded, routed := decodeStandaloneTableContent(table, row); routed {
		return decoded
	}
	return NewContentPayloadDecoder().DecodeLibraryComponent(parseInt(row["COMPTYPE"]), []byte(row["CONTENT"]))
}

// decodeStandaloneTableContent decodes one described row's CONTENT cell when its
// owner table names the record family. It reports false for a table whose cell
// the component entry point still selects, which is the caller's cue to keep that
// route's verdict.
func decodeStandaloneTableContent(table string, row map[string]string) (ContentPayloadDecodeResult, bool) {
	family, ok := standaloneTables[table]
	if !ok {
		return ContentPayloadDecodeResult{}, false
	}
	content := []byte(row["CONTENT"])
	result := unreadComponentDecodeShell(content)
	if len(content) > 0 {
		family.read(&result, content, parseInt(row[family.selector]))
	}
	return finalizeContentPayloadDecodeResult(result), true
}

// adaptStandaloneEditableProperties publishes the live-control settings an
// EDITABLE_PROPERTY row stores as its whole cell: the live-properties record,
// class 125 at base 102, that a drawing object with a live property set carries
// inline. One record and one reader, so the row is published through the same
// top-level live block as every other carrier of it, and that block states its
// own coverage there exactly as it does elsewhere.
func adaptStandaloneEditableProperties(result *ContentPayloadDecodeResult, content []byte, _ int64) {
	cursor := payload.New(content)
	props := payload.ReadLiveControlProperties(cursor)
	if cursor.Err() != nil {
		// The cursor's stop names the version the payload carried and the ceiling
		// this build reads, which the bare error does not.
		result.Reason = fmt.Sprintf("editable-props record stopped after byte %d of %d: %s",
			cursor.At(), len(content), standaloneStop(cursor.Err(), cursor.Stop()))
		// A version or block shape this reader does not accept is a header problem;
		// anything else is a cell shorter than the record it declares.
		result.RejectionReason = standaloneRejection(standaloneHeaderRefusal(cursor.Err()))
		return
	}
	if cursor.At() != len(content) {
		result.Reason = fmt.Sprintf("version %d editable-props record ends at byte %d of %d", props.Version, cursor.At(), len(content))
		result.RejectionReason = standaloneRejection(false)
		return
	}
	live := controlLive(&props)
	result.Status = "decoded"
	result.Format = "exstream-editable-props-0x7d"
	result.Reason = ""
	result.RejectionReason = ""
	result.Live = Reported[DecodedContentLive]{Value: live, Status: live.ConfigurationStatus, Reason: live.ConfigurationReason}
}

// adaptStandaloneSection publishes the one member of the archive SECTION.CONTENT
// carries. The section record carries the section's editable-property
// reference and nothing else, so the cell's only value is that reference; the
// SECTION row keeps the same reference in a relational column, and publishing the
// archive's own word lets a reader see the two agree instead of picking one.
// payload.DecodeSectionArchive is the reader for a stored section archive, so
// a cell it rejects is refused for the reason that reader gives, with nothing
// claimed.
func adaptStandaloneSection(result *ContentPayloadDecodeResult, content []byte, _ int64) {
	archive, err := payload.DecodeSectionArchive(content)
	if err != nil {
		// The reader names what it found; only whether it was a cell that stopped
		// short or a class and version it did not recognise is this route's call.
		result.Reason = err.Error()
		result.RejectionReason = standaloneRejection(standaloneHeaderRefusal(err))
		return
	}
	result.Status = "decoded"
	result.Format = "exstream-section-archive-0x67"
	result.Reason = ""
	result.RejectionReason = ""
	result.Section = &DecodedContentSection{EditablePropertyOI: int64(archive.EditablePropertyOI)}
}

// DecodedContentSection is the archive a SECTION row's CONTENT cell carries.
//
// The cell is thirty-six bytes: a version word, an empty Compatibility block, and
// the PropertyReference block holding the one word below. It has no plain fields,
// which is why a section's own settings stay in its relational columns and this
// block reports the reference with nothing invented around it.
type DecodedContentSection struct {
	// EditablePropertyOI is the editable property the section owns, as the
	// archive itself names it.
	EditablePropertyOI int64 `json:"editable_property_oi"`
}

// adaptStandaloneOutputDevice publishes the control object OUTDEV.CONTENT holds
// after its lead-in. The row's PDLTYPE chooses the class: PDL 4, 16, and 999
// store a PDF document control object, 20 and 29 a PDF/A control object, 19 and 28
// a live-document control object, and any other PDL stores the lead-in alone,
// which is a complete cell with no settings to publish. A PDL that selects a
// class this package has not decoded, and a cell the reader
// could not cross, are refused with what the reader measured.
func adaptStandaloneOutputDevice(result *ContentPayloadDecodeResult, content []byte, pdlType int64) {
	got := payload.ReadOutputDeviceControl(content, int32(pdlType))
	if got.Stopped != "" {
		result.Reason = fmt.Sprintf("PDLTYPE %d: %s over %d bytes", pdlType, got.Stopped, len(content))
		result.RejectionReason = outputDeviceRejection(content, pdlType)
		return
	}
	control := &DecodedContentDeviceControl{PDLType: pdlType, Kind: string(got.Kind)}
	switch {
	case got.PDFDocument != nil:
		control.Version = int64(got.Version)
		control.PDFSettings = decodedPDFDeviceSettings(got.PDFDocument.Settings)
		control.Raw = decodedPDFDeviceRaw(got.PDFDocument.Settings.Word, got.PDFDocument.Settings.Flags, got.PDFDocument.Trailing)
	case got.PDFA != nil:
		control.Version = int64(got.Version)
		control.PDFSettings = decodedPDFDeviceSettings(got.PDFA.Settings)
		control.PDFA = &DecodedContentPDFADeviceSettings{
			DestinationProfileName: got.PDFA.DestinationProfileName,
			OutputConditionID:      got.PDFA.OutputConditionID,
			InfoSubject:            got.PDFA.InfoSubject,
			InfoKeywords:           got.PDFA.InfoKeywords,
			ProfileBytes:           int64(got.PDFA.ProfileBytes),
		}
		control.Raw = decodedPDFDeviceRaw(got.PDFA.Settings.Word, got.PDFA.Settings.Flags, got.PDFA.Trailing)
	case got.LiveDocument != nil:
		control.Version = int64(got.Version)
		control.LiveDocument = decodedLiveDocumentDeviceSettings(got.LiveDocument)
		control.Raw = singleRawList([]int64{int64(got.LiveDocument.Discarded), int64(got.LiveDocument.Value)})
	}
	result.Status = "decoded"
	result.Format = "exstream-output-device-control-0xfc19"
	result.Reason = ""
	result.RejectionReason = ""
	result.DeviceControl = control
}

// standaloneHeaderRefusal reports whether a shared-reader failure says the payload
// names a version, a class, or a block shape this reader does not accept, as
// opposed to a cell that stops short of the record it declares.
func standaloneHeaderRefusal(err error) bool {
	return errors.Is(err, payload.ErrVersion) || errors.Is(err, payload.ErrMismatch)
}

// standaloneRejection puts one standalone refusal in the published diagnostic
// taxonomy. A cell whose declared class and version the reader does not accept is
// an unrecognised header; a cell whose accepted class stopped short of its last
// byte is a length that does not match. The reason text carries the cause the
// reader measured, which is finer than this taxonomy goes.
func standaloneRejection(declinedClass bool) ContentDecodeRejectionReason {
	if declinedClass {
		return ContentDecodeRejectionUnrecognizedHeader
	}
	return ContentDecodeRejectionEnvelopeLengthMismatch
}

// outputDeviceRejection classifies a control object the reader could not cross.
// A lead-in that is not the tag every control blob starts with is a payload this
// route does not recognise. A PDL that selects no class, or selects
// the ink-jet station this package has no reader for, is a selector with no supported
// family, which is what the unsupported-type label records for a COMPTYPE.
// Anything else is a class this package can read whose record stopped short.
func outputDeviceRejection(content []byte, pdlType int64) ContentDecodeRejectionReason {
	if len(content) < payload.OutputDeviceControlTagBytes ||
		int16(binary.LittleEndian.Uint16(content)) != payload.OutputDeviceControlTag {
		return ContentDecodeRejectionUnrecognizedHeader
	}
	switch payload.OutputDeviceControlClass(int32(pdlType)) {
	case payload.OutputDeviceControlNone, payload.OutputDeviceControlInkJet:
		return ContentDecodeRejectionUnsupportedComponentType
	default:
		return ContentDecodeRejectionEnvelopeLengthMismatch
	}
}

// standaloneStop prefers the stop a cursor records over the bare sentinel it
// failed on, because the stop names the version and the ceiling that disagreed.
func standaloneStop(err error, stop string) string {
	if stop != "" {
		return stop
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// DecodedContentDeviceControl is the control object an OUTDEV row carries behind
// the lead-in every control blob starts with.
//
// Only the class the device's PDL selects is published, and a cell whose PDL
// selects no class publishes no settings block: that is all such a device
// stores. The reader also carries the shared PDF record's twenty-byte
// member and its two closing strings; they have no established names, so this
// projection leaves them out rather than publishing an unlabelled value a reader
// cannot check.
type DecodedContentDeviceControl struct {
	// PDLType is the stored page description language that selected this class.
	PDLType int64 `json:"pdl_type"`
	// Kind is the class the device's PDL selects: pdf-document, pdf-a, or
	// live-document. It is empty for a PDL that stores the lead-in alone, because
	// such a device stores no class; a PDL naming a class this
	// package has not decoded is refused before anything is published.
	Kind string `json:"kind,omitempty"`
	// Version is the control object's own version word, absent when the cell
	// holds nothing after the lead-in.
	Version int64 `json:"version,omitempty"`
	// PDFSettings is the record the PDF document and PDF/A control classes both
	// store, so it is published once.
	PDFSettings *DecodedContentPDFDeviceSettings `json:"pdf_settings,omitempty"`
	// PDFA holds the members a PDF/A control object stores around that record, in
	// stored order.
	PDFA *DecodedContentPDFADeviceSettings `json:"pdf_a,omitempty"`
	// LiveDocument holds the live-document control object's settings.
	LiveDocument *DecodedContentLiveDocumentDeviceSettings `json:"live_document,omitempty"`
	// Raw carries the record's scalars whose individual names are not established.
	// See DecodedContentRaw for the compatibility-policy exemption.
	Raw *DecodedContentRaw `json:"raw,omitempty"`
}

// DecodedContentPDFDeviceSettings is the PDF document control record the two PDF
// device classes share.
//
// The document key and the two password buffers are published as present or
// absent only: they are the device's secret, and a repository audit needs to know
// a device carries them rather than to read them.
type DecodedContentPDFDeviceSettings struct {
	// SecurityCode is the stored security word. It gates the document key.
	SecurityCode int64 `json:"security_code"`
	// SecurityKeySet reports a non-zero sixteen-byte document key.
	SecurityKeySet bool `json:"security_key_set"`
	// PasswordsSet lists the two password buffers in the order the record stores
	// them, each as present or absent. No established name distinguishes which
	// buffer is which, so they stay an ordered pair of flags rather than two claims
	// about an open and an edit password.
	PasswordsSet []bool `json:"passwords_set"`
}

// DecodedContentPDFADeviceSettings holds what a PDF/A control object stores around
// the shared record. The four strings are stored in this order; the
// destination profile is an ICC blob rather than archive structure, so its length
// is published and its bytes are stepped over.
type DecodedContentPDFADeviceSettings struct {
	DestinationProfileName string `json:"destination_profile_name,omitempty"`
	OutputConditionID      string `json:"output_condition_id,omitempty"`
	InfoSubject            string `json:"info_subject,omitempty"`
	InfoKeywords           string `json:"info_keywords,omitempty"`
	ProfileBytes           int64  `json:"profile_bytes,omitempty"`
}

// DecodedContentLiveDocumentDeviceSettings is the live-document control object
// a live-document device stores. Setting is the single word of its block 102;
// Encryption is the settings object that replaces the plain word at version 103.
type DecodedContentLiveDocumentDeviceSettings struct {
	Setting    int64                            `json:"setting"`
	Encryption *DecodedContentLiveDocEncryption `json:"encryption,omitempty"`
}

// DecodedContentLiveDocEncryption is one live-document encryption settings record.
// Each word is a stored encryption setting for the corresponding content folder.
// Value 1 is established as encrypted; the remaining words are published as
// stored and given no wider label.
type DecodedContentLiveDocEncryption struct {
	Version            int64 `json:"version"`
	Data               int64 `json:"data"`
	Content            int64 `json:"content"`
	DocumentProperties int64 `json:"document_properties"`
	DLF                int64 `json:"dlf"`
}

func decodedPDFDeviceSettings(settings payload.PDFDocumentSettings) *DecodedContentPDFDeviceSettings {
	return &DecodedContentPDFDeviceSettings{
		SecurityCode:   int64(settings.Security),
		SecurityKeySet: settings.HasSecurityKey,
		PasswordsSet:   []bool{settings.PasswordsSet[0], settings.PasswordsSet[1]},
	}
}

// decodedPDFDeviceRaw preserves the shared record's two leading words and the one
// word of its block 103, whose individual names are not established.
func decodedPDFDeviceRaw(word, flags, trailing int32) *DecodedContentRaw {
	return singleRawList([]int64{int64(word), int64(flags), int64(trailing)})
}

func decodedLiveDocumentDeviceSettings(control *payload.LiveDocumentControl) *DecodedContentLiveDocumentDeviceSettings {
	out := &DecodedContentLiveDocumentDeviceSettings{Setting: int64(control.Setting)}
	if control.Encryption == nil {
		return out
	}
	encryption := control.Encryption
	out.Encryption = &DecodedContentLiveDocEncryption{Version: int64(encryption.Version)}
	folders := []struct {
		enum payload.LiveDocumentFolder
		set  *int64
	}{
		{payload.LiveDocumentFolderData, &out.Encryption.Data},
		{payload.LiveDocumentFolderContent, &out.Encryption.Content},
		{payload.LiveDocumentFolderDocumentProperties, &out.Encryption.DocumentProperties},
		{payload.LiveDocumentFolderDLF, &out.Encryption.DLF},
	}
	for _, folder := range folders {
		setting, ok := encryption.Setting(folder.enum)
		if !ok {
			continue
		}
		*folder.set = int64(setting)
	}
	return out
}
