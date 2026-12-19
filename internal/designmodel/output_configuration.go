package designmodel

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/capability"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// These are read facts, never stored defaults or complete stored rows. State
// distinguishes an absent column, SQL NULL, a malformed value and a stored
// value.
type OutputConfigurationNumber struct {
	State     string `json:"state"`
	Stored    string `json:"stored,omitempty"`
	Value     *int64 `json:"value"`
	Effective *int64 `json:"effective"`
}

type OutputConfigurationText struct {
	State string  `json:"state"`
	Value *string `json:"value"`
}

type OutputConfigurationIdentity struct {
	OI      OutputConfigurationNumber `json:"oi"`
	Version OutputConfigurationNumber `json:"version"`
	Name    OutputConfigurationText   `json:"name"`
}

type OutputDeviceConfiguration struct {
	Identity      OutputConfigurationIdentity `json:"identity"`
	PDLType       OutputConfigurationNumber   `json:"pdl_type"`
	Resolution    OutputConfigurationNumber   `json:"resolution"`
	YResolution   OutputConfigurationNumber   `json:"y_resolution"`
	ColorType     OutputConfigurationNumber   `json:"color_type"`
	ImageType     OutputConfigurationNumber   `json:"image_type"`
	SimplexDuplex OutputConfigurationNumber   `json:"simplex_duplex"`
}

type OutputQueueConfiguration struct {
	Identity           OutputConfigurationIdentity `json:"identity"`
	PrinterOI          OutputConfigurationNumber   `json:"printer_oi"`
	QueueType          OutputConfigurationNumber   `json:"queue_type"`
	LocalFile          OutputConfigurationText     `json:"local_file"`
	FileSpec           OutputConfigurationText     `json:"file_spec"`
	FilenameVariableOI OutputConfigurationNumber   `json:"filename_variable_oi"`
	DisablePrint       OutputConfigurationText     `json:"disable_print"`
	ReportFileOI       OutputConfigurationNumber   `json:"report_file_oi"`
	MUPUse             OutputConfigurationNumber   `json:"mup_use"`
	SequentialNSMUP    OutputConfigurationNumber   `json:"sequential_ns_mup"`
}

type OutputConfigurationFinding struct {
	Code     string `json:"code"`
	Field    string `json:"field"`
	Message  string `json:"message"`
	Evidence string `json:"evidence"`
}

// Support is the shared capability word for the operation that carries this
// read, so a consumer reads the same value from the answer and from
// capabilities. Complete reports whether every value and reference this read
// needed was resolved: an unresolved value, or a device or report file the
// queue names but the requested mode does not hold, makes it false. The checks
// that apply to every read rather than to one input are stated in that
// operation's coverage, so this answer stays complete when it resolved its own
// input, and Complete never certifies an Engine run. Findings report repository
// gaps and stored conditions; they carry no severity.
type OutputConfiguration struct {
	Support        string                       `json:"support"`
	Mode           string                       `json:"mode"`
	Complete       bool                         `json:"complete"`
	Queue          *OutputQueueConfiguration    `json:"queue,omitempty"`
	Device         *OutputDeviceConfiguration   `json:"device,omitempty"`
	ReportFileType *OutputConfigurationNumber   `json:"report_file_type,omitempty"`
	Findings       []OutputConfigurationFinding `json:"findings"`
	Unknowns       []string                     `json:"unknowns"`

	// unresolved counts the findings that report an unresolved value or
	// reference of this input, the only case in which Complete is false.
	unresolved int
}

const outputConfigurationEvidence = "output configuration read validation"

// newOutputConfiguration starts an answer that resolved its input. Unknowns
// carries what this input leaves unread, so it stays empty unless a read names
// a remaining trace for the selected queue, device or report file.
func newOutputConfiguration(mode VersionMode) *OutputConfiguration {
	return &OutputConfiguration{
		Support: capability.Supported, Mode: string(mode), Findings: []OutputConfigurationFinding{},
		Unknowns: []string{},
	}
}

func configurationRaw(row rowstore.PhysicalRow, field string) (string, string) {
	value, present := row[field]
	if !present {
		return "missing", ""
	}
	if value == nil {
		return "null", ""
	}
	if bytes, ok := value.([]byte); ok {
		return "value", string(bytes)
	}
	return "value", fmt.Sprint(value)
}

func configurationNumber(row rowstore.PhysicalRow, field string) OutputConfigurationNumber {
	state, text := configurationRaw(row, field)
	result := OutputConfigurationNumber{State: state, Stored: text}
	if state != "value" {
		return result
	}
	value, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		result.State = "malformed"
		return result
	}
	result.Value, result.Effective = &value, &value
	return result
}

func configurationText(row rowstore.PhysicalRow, field string) OutputConfigurationText {
	state, text := configurationRaw(row, field)
	result := OutputConfigurationText{State: state}
	if state == "value" {
		result.Value = &text
	}
	return result
}

func configurationIdentity(row rowstore.PhysicalRow) OutputConfigurationIdentity {
	return OutputConfigurationIdentity{
		OI: configurationNumber(row, "OI"), Version: configurationNumber(row, "VERSION"), Name: configurationText(row, "NAME"),
	}
}

func configurationNullDefault(number OutputConfigurationNumber, value int64) OutputConfigurationNumber {
	if number.State == "null" {
		number.Effective = &value
	}
	return number
}

func outputDeviceConfiguration(row rowstore.PhysicalRow) *OutputDeviceConfiguration {
	device := &OutputDeviceConfiguration{
		Identity: configurationIdentity(row), PDLType: configurationNumber(row, "PDLTYPE"),
		Resolution: configurationNumber(row, "RESOLUTION"), YResolution: configurationNumber(row, "YRESOLUTION"),
		ColorType: configurationNumber(row, "COLORTYPE"), ImageType: configurationNumber(row, "IMAGETYPE"),
		SimplexDuplex: configurationNumber(row, "SIMPLEXDUPLEX"),
	}
	// Read defaults apply where a column is present but empty. A missing column
	// is not SQL NULL and takes no read default.
	if device.YResolution.State == "null" {
		device.YResolution.Effective = device.Resolution.Effective
	}
	if device.SimplexDuplex.State == "null" {
		state, duplex := configurationRaw(row, "DUPLEX")
		if state == "value" {
			var logical int64
			switch duplex {
			case "0", "false":
			case "-1", "1", "true":
				logical = 1
			default:
				logical = -1
			}
			if logical >= 0 {
				device.SimplexDuplex.Effective = &logical
			}
		}
	}
	pdl, color := device.PDLType.Effective, device.ColorType.Effective
	if pdl == nil || color == nil {
		device.ImageType.Effective = nil
		return device
	}
	image := device.ImageType.Value
	if device.ImageType.State == "null" {
		value := int64(1)
		switch {
		case *pdl == 1 && *color == 5:
			value = 7
		case *pdl == 1:
			value = 4
		case *pdl == 3:
			value = 3
		case *pdl == 6 || *pdl == 17:
			value = 17
		case *color == 5:
			value = 2
		}
		device.ImageType.Effective = &value
	} else if image != nil && *pdl == 1 && *color != 5 && uint32(*image)-5 > 1 {
		value := int64(4)
		device.ImageType.Effective = &value
	}
	return device
}

func (model *Model) OutputDeviceConfiguration(ctx context.Context, name string, mode VersionMode) (*OutputConfiguration, LoadStats, error) {
	header, stats, err := model.OutputDeviceDescription(ctx, name, mode)
	if err != nil || header == nil {
		return nil, stats, err
	}
	result := newOutputConfiguration(mode)
	result.Device = outputDeviceConfiguration(header.ReadFields())
	result.checkDevice()
	result.Complete = result.unresolved == 0
	return result, stats, nil
}

func (model *Model) OutputQueueConfiguration(ctx context.Context, name string, mode VersionMode) (*OutputConfiguration, LoadStats, error) {
	row, stats, err := model.OutputQueueDescription(ctx, name, mode)
	if err != nil || row == nil {
		return nil, stats, err
	}
	result := newOutputConfiguration(mode)
	queue := &OutputQueueConfiguration{
		Identity: configurationIdentity(row), PrinterOI: configurationNullDefault(configurationNumber(row, "PRINTER_OI"), 0),
		QueueType: configurationNullDefault(configurationNumber(row, "QUEUETYPE"), 0),
		LocalFile: configurationText(row, "LOCALFILE"), FileSpec: configurationText(row, "FILESPEC"),
		FilenameVariableOI: configurationNullDefault(configurationNumber(row, "FILENAMEVAR_OI"), 0),
		DisablePrint:       configurationText(row, "DISABLEPRINT"),
		ReportFileOI:       configurationNullDefault(configurationNumber(row, "REPORTFILE_OI"), 0),
		MUPUse:             configurationNullDefault(configurationNumber(row, "MUPUSE"), 0),
		SequentialNSMUP:    configurationNullDefault(configurationNumber(row, "SEQ_NS_MUP"), 1),
	}
	result.Queue = queue
	result.checkText("OUTPUT_QUEUE.NAME", queue.Identity.Name)
	for _, field := range []struct {
		name  string
		value OutputConfigurationText
	}{
		{"LOCALFILE", queue.LocalFile}, {"FILESPEC", queue.FileSpec}, {"DISABLEPRINT", queue.DisablePrint},
	} {
		result.checkText("OUTPUT_QUEUE."+field.name, field.value)
	}
	for _, field := range []struct {
		name  string
		value OutputConfigurationNumber
	}{
		{"PRINTER_OI", queue.PrinterOI}, {"QUEUETYPE", queue.QueueType}, {"FILENAMEVAR_OI", queue.FilenameVariableOI},
		{"REPORTFILE_OI", queue.ReportFileOI}, {"MUPUSE", queue.MUPUse}, {"SEQ_NS_MUP", queue.SequentialNSMUP},
	} {
		result.checkNumber("OUTPUT_QUEUE."+field.name, field.value)
	}
	printer := queue.PrinterOI.Effective
	if printer == nil || *printer == 0 {
		result.finding("device-not-configured", "OUTPUT_QUEUE.PRINTER_OI", "No device OI is stored for this queue.", "the stored queue PRINTER_OI column")
	} else {
		header, read, err := model.OutputDeviceDescription(ctx, strconv.FormatInt(*printer, 10), mode)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		if header == nil {
			result.gap("device-not-found", "OUTPUT_QUEUE.PRINTER_OI", "The referenced device was not found in the requested repository mode.", "the referenced device row")
		} else {
			result.Device = outputDeviceConfiguration(header.ReadFields())
			result.checkDevice()
		}
	}
	if report := queue.ReportFileOI.Effective; report != nil && *report != 0 {
		header, read, err := model.DataFileDescription(ctx, strconv.FormatInt(*report, 10), mode)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		if header == nil {
			result.gap("report-not-found", "OUTPUT_QUEUE.REPORTFILE_OI", "The referenced report data file was not found in the requested repository mode.", "the referenced report file row")
		} else {
			fileType := configurationNumber(header.ReadFields(), "FILETYPE")
			result.ReportFileType = &fileType
			result.checkNumber("EX_DATAFILE.FILETYPE", fileType)
		}
	}
	result.checkQueueReport()
	result.Complete = result.unresolved == 0
	return result, stats, nil
}

func (result *OutputConfiguration) finding(code, field, message, evidence string) {
	result.Findings = append(result.Findings, OutputConfigurationFinding{Code: code, Field: field, Message: message, Evidence: outputConfigurationEvidence + ": " + evidence})
}

// gap records a finding that reports an unresolved value or reference of this
// input, so the answer is not complete.
func (result *OutputConfiguration) gap(code, field, message, evidence string) {
	result.finding(code, field, message, evidence)
	result.unresolved++
}

func (result *OutputConfiguration) checkNumber(field string, value OutputConfigurationNumber) {
	if value.Effective == nil {
		result.gap("unresolved-value", field, "Stored value is "+value.State+"; no effective integer is established.", "the stored column supplies no value")
	}
}

// checkText reports a text column the selected repository does not store: its
// value is unknown for this input. A stored SQL NULL or a blank string is a
// known fact, so only an absent column makes the answer incomplete.
func (result *OutputConfiguration) checkText(field string, value OutputConfigurationText) {
	if value.State == "missing" {
		result.gap("unresolved-value", field, "Stored value is missing; no stored text is established.", "the stored column supplies no value")
	}
}

func (result *OutputConfiguration) checkDevice() {
	device := result.Device
	result.checkText("OUTDEV.NAME", device.Identity.Name)
	for _, field := range []struct {
		name  string
		value OutputConfigurationNumber
	}{
		{"PDLTYPE", device.PDLType}, {"RESOLUTION", device.Resolution}, {"YRESOLUTION", device.YResolution},
		{"COLORTYPE", device.ColorType}, {"IMAGETYPE", device.ImageType}, {"SIMPLEXDUPLEX", device.SimplexDuplex},
	} {
		result.checkNumber("OUTDEV."+field.name, field.value)
	}
}

func (result *OutputConfiguration) checkQueueReport() {
	if result.Device == nil || result.ReportFileType == nil {
		return
	}
	queueType, pdl, reportType := result.Queue.QueueType.Effective, result.Device.PDLType.Effective, result.ReportFileType.Effective
	if queueType == nil || pdl == nil || reportType == nil || *queueType == 1 || *reportType != 11 {
		return
	}
	switch *pdl {
	case 4, 16, 20, 29, 999:
		return
	}
	result.finding("report-file-type-11-with-non-pdf-device", "OUTPUT_QUEUE.REPORTFILE_OI", "The queue stores report FILETYPE 11 with a device outside the PDF family and a queue type other than 1.", "the stored queue type and report file type")
}
