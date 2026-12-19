package exstream

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/payload"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// The repository event log.
//
// EVENT_LOG is the repository's own audit trail: who created, copied, updated
// or repaired the database, when, with which build, and what the operation
// reported. The row's DESCRIPTION is a one-line summary; DETAILS is the whole
// report, and it is the only column in the schema that is compressed rather
// than framed.
//
// EVENT_ID_STATUS is the one EVENT_LOG column the catalog declares and whose
// meaning is not established, so it is selected and carried as its raw typed
// value. Nothing here says what a nonzero value would mean.
//
// It is not an eArchive object and needs no reader in internal/payload. The
// format is a little-endian u32 giving the inflated size, then a zlib stream
// whose content is UTF-16LE text, with a byte order mark on some rows and not
// on others. The declared size is checked rather than trusted: it is the one
// cross-check the format offers, and a stream that inflates to a different
// length than its header claims is a truncated or mislabelled row rather than
// a log to show someone.
//
// Why it is worth surfacing at all: a CCM estate that inherits a design
// database usually cannot say where it came from. This column answers that. The
// DBAdmin create and copy logs name the source database, the table count, the
// build, and every error the migration reported, and they are the difference
// between "this repository is a copy of production" as folklore and as a
// record.

// eventDetailsHeaderBytes is the little-endian u32 that precedes the zlib
// stream and declares the inflated size.
const eventDetailsHeaderBytes = 4

// eventDetailsInflateLimit bounds a single decode. The bound is generous enough
// to leave ordinary create logs untouched and small enough that a corrupt header
// cannot ask for an unbounded allocation.
const eventDetailsInflateLimit = 64 << 20

// An EventLogEntry is one EVENT_LOG row.
//
// Timestamps and the user columns are carried as the strings the driver
// returns, because the repository stores local times with no zone and turning
// them into instants would invent information the column does not hold.
type EventLogEntry struct {
	OI             int64  `json:"oi"`
	Product        int64  `json:"product,omitempty"`
	Program        int64  `json:"program,omitempty"`
	ProgramLabel   string `json:"program_label,omitempty"`
	ProgramVersion int64  `json:"program_version,omitempty"`
	EventType      int64  `json:"event_type"`
	EventID        string `json:"event_id,omitempty"`
	// EventIDStatus is EVENT_LOG.EVENT_ID_STATUS as the stored integer, with no
	// label attached. It is a pointer because a stored NULL and a stored zero
	// are different facts and this column has no display value that would make
	// collapsing them harmless.
	EventIDStatus *int64 `json:"event_id_status,omitempty"`
	Description   string `json:"description,omitempty"`
	StartedAt     string `json:"started_at,omitempty"`
	EndedAt       string `json:"ended_at,omitempty"`
	ProductUser   string `json:"product_user,omitempty"`
	WindowsUser   string `json:"windows_user,omitempty"`
	// DetailBytes is the stored size of DETAILS, and Details the decoded text
	// when it was asked for and could be read.
	DetailBytes int64 `json:"detail_bytes,omitempty"`
	// Details carries the decoded text and the reason it was withheld when the
	// row did not provide readable details.
	Details Reported[string] `json:"details,omitzero"`
}

// An EventLog is the result of a repository event-log query.
type EventLog struct {
	Status  string          `json:"status"`
	Reason  string          `json:"reason,omitempty"`
	Rows    int             `json:"rows"`
	Entries []EventLogEntry `json:"entries"`
}

// eventLogProgramLabels names EVENT_LOG.PROGRAM.
//
// The labels come from the descriptions the rows themselves carry, so an
// unlabelled value is reported as its code rather than guessed at.
var eventLogProgramLabels = map[int64]string{
	1: "design-manager",
	7: "dbadmin",
}

// EventLogOptions bounds an event-log query.
type EventLogOptions struct {
	// OI selects one event. Zero lists them.
	OI int64
	// Limit caps a listing. Zero means no cap.
	Limit int
	// WithDetails decodes the DETAILS column. It is off for a listing because
	// a single create log is over a megabyte of text and a listing of them is
	// not what a caller asked for.
	WithDetails bool
}

// EventLogEntries reads the repository event log.
func (s Store) EventLogEntries(ctx context.Context, opts EventLogOptions) (EventLog, error) {
	result := EventLog{Status: "decoded", Entries: []EventLogEntry{}}
	exists, err := s.tableExists(ctx, "EVENT_LOG")
	if err != nil {
		return result, err
	}
	if !exists {
		result.Status = "unavailable"
		result.Reason = "the repository has no EVENT_LOG table"
		return result, nil
	}

	err = s.readModel.VisitEvents(ctx, rowstore.EventRead{OI: opts.OI, Limit: opts.Limit}, func(row designmodel.ScalarReadRow) error {
		entry := EventLogEntry{
			OI: parseInt(row.Text("OI")), Product: parseInt(row.Text("PRODUCT")),
			Program: parseInt(row.Text("PROGRAM")), ProgramVersion: parseInt(row.Text("PROGRAM_VERSION")),
			EventType: parseInt(row.Text("EVENT_TYPE")), EventID: strings.TrimSpace(row.Text("EVENT_ID")),
			EventIDStatus: recordedInt(row.Text("EVENT_ID_STATUS")), Description: strings.TrimSpace(row.Text("DESCRIPTION")),
			StartedAt: strings.TrimSpace(row.Text("EVENT_TS_START")), EndedAt: strings.TrimSpace(row.Text("EVENT_TS_END")),
			ProductUser: strings.TrimSpace(row.Text("PRODUCT_USER")), WindowsUser: strings.TrimSpace(row.Text("WINDOWS_USER")),
			DetailBytes: parseInt(row.Text("DETAIL_BYTES")),
		}
		entry.ProgramLabel = eventLogProgramLabels[entry.Program]
		if opts.WithDetails {
			details, _ := row.Stored("DETAILS").Blob()
			applyEventDetails(&entry, details)
		}
		result.Entries = append(result.Entries, entry)
		return nil
	})
	if err != nil {
		return result, err
	}
	result.Rows = len(result.Entries)
	return result, nil
}

// applyEventDetails decodes one row's DETAILS into the entry.
func applyEventDetails(entry *EventLogEntry, details []byte) {
	if len(details) == 0 {
		entry.Details = Reported[string]{Status: "unavailable", Reason: "the event carries no details"}
		return
	}
	text, err := DecodeEventDetails(details)
	if err != nil {
		entry.Details = ReportedUnknown[string](err.Error())
		return
	}
	entry.Details = ReportedDecoded(text)
}

// DecodeEventDetails decodes one EVENT_LOG.DETAILS value.
//
// It fails closed on every disagreement it can see rather than returning what
// inflated so far: a declared length that does not match the stream, a stream
// that does not inflate, and text that is not valid UTF-16LE are each a reason
// to say the row was not read rather than to show a caller a partial log and
// let them decide.
func DecodeEventDetails(blob []byte) (string, error) {
	if len(blob) < eventDetailsHeaderBytes {
		return "", fmt.Errorf("event details are shorter than the %d-byte inflated-size header", eventDetailsHeaderBytes)
	}
	declared := binary.LittleEndian.Uint32(blob[:eventDetailsHeaderBytes])
	if declared > eventDetailsInflateLimit {
		return "", fmt.Errorf("event details declare %d inflated bytes, past the %d-byte bound", declared, eventDetailsInflateLimit)
	}
	reader, err := zlib.NewReader(bytes.NewReader(blob[eventDetailsHeaderBytes:]))
	if err != nil {
		return "", fmt.Errorf("event details are not a zlib stream: %w", err)
	}
	defer reader.Close()
	// One byte past the declared size, so a stream that inflates longer than
	// its header says is caught rather than silently truncated to it.
	inflated, err := io.ReadAll(io.LimitReader(reader, int64(declared)+1))
	if err != nil {
		return "", fmt.Errorf("event details did not inflate: %w", err)
	}
	if uint32(len(inflated)) != declared {
		return "", fmt.Errorf("event details inflated to %d bytes against a declared %d", len(inflated), declared)
	}
	text, ok := payload.DecodeUTF16(inflated)
	if !ok {
		return "", fmt.Errorf("event details are not valid UTF-16LE")
	}
	// The file emits a byte order mark on some rows and not on others, and it
	// is a marker rather than content either way.
	return strings.TrimPrefix(text, "\ufeff"), nil
}
