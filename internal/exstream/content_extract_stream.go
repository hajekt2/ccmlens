package exstream

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/hajekt2/ccmlens/internal/jsonstream"
)

// A content extract's answer names how many items it holds before it lists them,
// so the count has to be known while the items are still being found. Collecting
// the text to count it costs as much resident memory as the document itself, and
// one more copy while the answer is being encoded.
//
// The items are therefore written to a spool as they are decoded, one encoded
// item per line, and the document is written from the spool. The pass that finds
// them holds one batch of decoded text and one item at a time, and the spool
// holds the item bytes this answer prints anyway.

// spoolBufferSize is how much of the spool one read or write holds. The entries
// are read one at a time as the document is written, so this is the buffer that
// carries them; 256 KiB is a few thousand small items in one syscall pair and a
// fraction of the largest item a document holds.
const spoolBufferSize = 256 << 10

// A ContentItemSpool holds one extract's items while the answer that counts them
// is prepared. Items go in as they are decoded and come back out as encoded JSON
// in the same order.
//
// It is a file rather than a buffer on purpose: the point is that the document
// does not have to be resident, and a spool of its own bytes is the same space
// the document needs anyway.
//
// The spool holds decoded design text, which is the answer's own wording and not
// something to leave behind, so it is unlinked as soon as it is opened wherever the
// platform allows that: an unnamed file cannot outlive the process, whatever ends
// it. Windows cannot unlink a file that is open, so there the name is removed by
// Close, which is the one platform where a killed process leaves the file behind.
type ContentItemSpool struct {
	file   *os.File
	writer *bufio.Writer
	reader *bufio.Reader
	// path is the file's name while it is still reachable by name.
	path string
}

// NewContentItemSpool starts a spool in the platform's temporary directory. A
// caller must Close it.
func NewContentItemSpool() (*ContentItemSpool, error) {
	file, err := os.CreateTemp("", "content-extract-*.items")
	if err != nil {
		return nil, err
	}
	spool := &ContentItemSpool{file: file, writer: bufio.NewWriterSize(file, spoolBufferSize), path: file.Name()}
	if err := os.Remove(spool.path); err == nil {
		spool.path = ""
	}
	return spool, nil
}

// Add appends one item in the bytes encoding/json writes for it, on a line of its
// own. A line is the separator because an item is one value: text inside an item
// is JSON-escaped, so no newline of the design's wording can end it early.
func (spool *ContentItemSpool) Add(item ContentTextItem) error {
	encoded, err := json.Marshal(item)
	if err != nil {
		return err
	}
	if _, err := spool.writer.Write(encoded); err != nil {
		return err
	}
	return spool.writer.WriteByte('\n')
}

// Finish flushes what Add buffered and rewinds the spool for reading, so a caller
// can learn that the spool cannot hold the answer before it writes the first byte
// of that answer. A temp file that opens is not a temp file that takes the
// matches: a filesystem with a size limit or no space left fails a write or the
// flush, and an answer already printing from that spool would be cut short
// mid-document. NextEncoded finishes a spool that has not been finished, so the
// call is also the one place that rewind happens.
func (spool *ContentItemSpool) Finish() error {
	if spool.reader != nil {
		return nil
	}
	if err := spool.writer.Flush(); err != nil {
		return err
	}
	if _, err := spool.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	spool.reader = bufio.NewReaderSize(spool.file, spoolBufferSize)
	return nil
}

// NextEncoded returns the next item's encoded form, or io.EOF after the last.
//
// The first read finishes the spool: it flushes what Add buffered and rewinds the
// file, so a caller may add everything first and read it back afterwards, which is
// the order an answer needs: the count and the accounting precede the list.
func (spool *ContentItemSpool) NextEncoded() ([]byte, error) {
	if err := spool.Finish(); err != nil {
		return nil, err
	}
	line, err := spool.reader.ReadBytes('\n')
	if errors.Is(err, io.EOF) && len(line) == 0 {
		return nil, io.EOF
	}
	if err != nil {
		return nil, err
	}
	return line[:len(line)-1], nil
}

// Close closes the spool's file and removes its name where the platform could not
// unlink it while it was open.
func (spool *ContentItemSpool) Close() error {
	err := spool.file.Close()
	if spool.path != "" {
		if removeErr := os.Remove(spool.path); err == nil {
			err = removeErr
		}
	}
	return err
}

// WithItemSpool is the answer that names text_items counting what spool holds,
// with the items themselves left to be written from the spool.
func (result ContentExtractResult) WithItemSpool(spool *ContentItemSpool) ContentExtractResult {
	result.spool = spool
	return result
}

// WriteIndentedJSON writes the answer one member at a time, so that the document
// reaches its caller while the next item is still being read: the items are the
// answer, and rendering them whole is the copy the JSON writer exists to avoid.
//
// The bytes are encoding/json's for the same value - the members are written in
// the order the type declares them, and each item is indented from itself alone.
func (result ContentExtractResult) WriteIndentedJSON(w io.Writer, prefix, indent string) error {
	stream := jsonstream.NewWriter(w, prefix, indent, jsonstream.EscapeHTML)
	if err := stream.Member("application", result.Application); err != nil {
		return err
	}
	if err := stream.Member("mode", result.Mode); err != nil {
		return err
	}
	if err := stream.Member("accounting", result.Accounting); err != nil {
		return err
	}
	if err := stream.Member("text_items", result.TextItems); err != nil {
		return err
	}
	if err := result.writeItems(stream); err != nil {
		return err
	}
	return stream.End()
}

// writeItems writes the items member from the spool when the answer was produced
// into one and from the slice otherwise.
//
// A nil list is null, which is what encoding/json writes for a slice the producer
// left nil and what a consumer reads as "none". An application with no decoded
// text has one: its items member is null rather than a list, and a spooled answer
// that counted nothing says the same.
func (result ContentExtractResult) writeItems(stream *jsonstream.Writer) error {
	if spool := result.spool; spool != nil {
		if result.TextItems == 0 {
			return stream.Member("items", nil)
		}
		return jsonstream.WriteListEncoded(stream, "items", spool.NextEncoded)
	}
	if result.Items == nil {
		return stream.Member("items", nil)
	}
	return jsonstream.WriteList(stream, "items", result.Items)
}
