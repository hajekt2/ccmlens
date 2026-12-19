// Package jsonstream writes one JSON object member at a time.
//
// It exists because encoding/json cannot start writing until it has the whole
// value: it marshals a payload into its own buffer and, when the output is
// indented, then builds an indented copy of that buffer. A published document
// that is hundreds of megabytes is therefore resident two or three times over
// while it is being printed, which is memory the caller already spent on the
// data the document describes.
//
// Writing a member at a time does not change the bytes, and that is the whole
// argument for doing it here rather than publishing a second format.
// encoding/json lays out a value from that value alone, never from the document
// around it, so handing it one element at a time with the prefix and indent that
// position in the document gives it produces the bytes the containing value would
// have produced. The positions are encoding/json's own: a member's line carries
// the containing prefix plus one indent, an element of a list one more than that,
// and a closing bracket the prefix again.
//
// What that leaves to get right is small: a nil list is null and an empty one
// is [] - two different answers a consumer reads differently - an optional
// member is absent rather than empty when the caller says it is optional, and
// the one line break the writer must not drop is the one after the document's
// closing brace, because it is part of the published bytes.
//
// It is a separate package because the two CLIs publish documents that have to
// agree. The writer belongs to neither CLI: the design CLI's report payload lives
// in internal/exstream, which may not import the design-owned presentation package
// that writes envelopes, and the design-state contract both CLIs emit lives in
// internal/designstate, which may not import a design-owned package at all. A copy
// of this code in each would be two places where "the bytes are identical to
// encoding/json's" has to be maintained, and the first divergence between them
// would be a changed document.
package jsonstream

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// A document written member by member costs one write per member unless
// something collects the bytes first. 64 KiB is a fraction of the cost of the
// document it streams, and large enough that a large report is a manageable
// number of writes rather than a very large one.
const streamBufferSize = 64 << 10

// HTMLEscaping says whether the writer escapes the characters encoding/json's
// default escapes - <, > and & - as \u003c, \u003e and \u0026.
//
// It is a parameter because the two kinds of published JSON this repository
// writes disagree, and neither is wrong: a payload inside a command's envelope is
// written with encoding/json's default, while the design-state document is
// published unescaped so that the format's stored wording reaches a consumer
// verbatim and a repository document and a compiled-package document that describe
// one wording state it in one byte sequence.
type HTMLEscaping bool

const (
	// EscapeHTML is encoding/json's own behaviour, which is what the envelope
	// around a command's payload is written with.
	EscapeHTML HTMLEscaping = true
	// KeepHTML publishes those characters as themselves.
	KeepHTML HTMLEscaping = false
)

// Writer writes one JSON object, one member at a time.
//
// The zero value is not usable; call NewWriter. A caller must call End to finish
// the object and flush what the writer buffered.
type Writer struct {
	w      *bufio.Writer
	prefix string // the indentation the object's opening brace sits at
	indent string // one level of indentation; empty selects the one-line form
	buf    *bytes.Buffer
	enc    *json.Encoder
	// started records that the opening brace is on the wire with at least one
	// member after it, which is what tells End whether to close a member list or
	// publish an empty object.
	started bool
}

// NewWriter returns a writer for one object at the given prefix and indent - the
// same pair json.Encoder.SetIndent takes, so passing the prefix and indent a
// containing value would have used is what keeps the bytes identical. An empty
// indent writes the one-line form. escaping decides the treatment of <, > and &;
// see HTMLEscaping.
//
// The writer buffers its own writes and flushes them in End. A caller that never
// calls End gets a document that was never closed.
func NewWriter(w io.Writer, prefix, indent string, escaping HTMLEscaping) *Writer {
	buffer := &bytes.Buffer{}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(escaping == EscapeHTML)
	return &Writer{
		w:      bufio.NewWriterSize(w, streamBufferSize),
		prefix: prefix,
		indent: indent,
		buf:    buffer,
		enc:    encoder,
	}
}

// Member writes one member of the object with its value rendered whole. Use it
// for the members that are small beside the document; a member that is a list of
// independent values goes through WriteList, which renders its entries one at a
// time and is the reason this package exists. Rendering a list whole is still
// exact - which is what lets a caller choose on size rather than on shape.
func (wr *Writer) Member(name string, value any) error {
	if err := wr.beforeMember(); err != nil {
		return err
	}
	if err := wr.write(`"` + name + `"` + wr.valueSeparator()); err != nil {
		return err
	}
	return wr.value(wr.prefix+wr.indent, value)
}

// WriteList writes one member whose value is a list, rendering one entry at a
// time. It is a function rather than a method because a method cannot introduce
// the entry's type, and reflection would box every entry on the way past it.
//
// A nil list is null and an empty one is [], which is what encoding/json writes
// for each and what a consumer reads as "this producer looked and found none" as
// opposed to "this producer did not look". Neither is collapsed into the other
// here; a caller that wants an empty list to be no member at all wants
// WriteListIfAny.
func WriteList[T any](wr *Writer, name string, items []T) error {
	if err := wr.beforeMember(); err != nil {
		return err
	}
	if err := wr.write(`"` + name + `"` + wr.valueSeparator()); err != nil {
		return err
	}
	if items == nil {
		return wr.write("null")
	}
	if len(items) == 0 {
		return wr.write("[]")
	}
	if err := wr.write("["); err != nil {
		return err
	}
	element := wr.prefix + wr.indent + wr.indent
	for index := range items {
		if err := wr.beforeElement(element, index > 0); err != nil {
			return err
		}
		if err := wr.value(element, items[index]); err != nil {
			return err
		}
	}
	if err := wr.line(wr.prefix + wr.indent); err != nil {
		return err
	}
	return wr.write("]")
}

// WriteListIfAny writes one member whose value is a list, and writes nothing at
// all when the list is empty.
//
// That is what a slice tagged omitempty means, and it is a different rule from
// WriteList's: there an empty list and a nil one are both answers the producer is
// publishing, while here an empty list is no member. Getting this wrong puts a
// member in every document that has no such entries, which a consumer reading a
// stored document sees as a changed contract.
func WriteListIfAny[T any](wr *Writer, name string, items []T) error {
	if len(items) == 0 {
		return nil
	}
	return WriteList(wr, name, items)
}

// WriteListEncoded writes one member whose value is a list of already encoded
// entries, which next produces one at a time and reports io.EOF after the last.
//
// It exists for a list too large to hold. A caller that has written each entry out
// as it produced it - in the bytes encoding/json writes for that entry - hands
// them back here and gets the document the whole value would have produced. One
// entry is copied and indented at a time, so the list costs one entry's worth of
// memory rather than its own, and an entry's layout follows from the entry alone.
//
// The entries are the caller's bytes, so escaping them is the caller's business:
// they must be encoded the way the JSON writer's HTMLEscaping lays them out. An empty
// list is [] here, because next reports that it has no entries; a caller that
// means a nil list writes that member whole with Writer.Member, which writes null
// for it.
//
// A function rather than a method for the reason WriteList is one: it is not
// reflection's job to walk an entry type the caller has already encoded.
func WriteListEncoded(wr *Writer, name string, next func() ([]byte, error)) error {
	if err := wr.beforeMember(); err != nil {
		return err
	}
	if err := wr.write(`"` + name + `"` + wr.valueSeparator()); err != nil {
		return err
	}
	entry, err := next()
	if errors.Is(err, io.EOF) {
		return wr.write("[]")
	}
	if err != nil {
		return err
	}
	if err := wr.write("["); err != nil {
		return err
	}
	element := wr.prefix + wr.indent + wr.indent
	for index := 0; ; index++ {
		if err := wr.beforeElement(element, index > 0); err != nil {
			return err
		}
		if err := wr.writeEncoded(element, entry); err != nil {
			return err
		}
		entry, err = next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if err := wr.line(wr.prefix + wr.indent); err != nil {
		return err
	}
	return wr.write("]")
}

// End closes the object and flushes what the writer buffered.
func (wr *Writer) End() error {
	if !wr.started {
		if err := wr.write("{}"); err != nil {
			return err
		}
		return wr.w.Flush()
	}
	if err := wr.line(wr.prefix); err != nil {
		return err
	}
	if err := wr.write("}"); err != nil {
		return err
	}
	return wr.w.Flush()
}

// beforeMember writes the brace that opens the object, or the comma that closes
// the previous member, and then the line the new member begins on.
func (wr *Writer) beforeMember() error {
	if wr.started {
		if err := wr.write(","); err != nil {
			return err
		}
	} else {
		if err := wr.write("{"); err != nil {
			return err
		}
		wr.started = true
	}
	return wr.line(wr.prefix + wr.indent)
}

// beforeElement starts one entry's line, preceded by the comma that closes the
// entry before it. The object's own brace belongs to the member that holds the
// list, so an entry never writes it.
func (wr *Writer) beforeElement(pad string, comma bool) error {
	if comma {
		if err := wr.write(","); err != nil {
			return err
		}
	}
	return wr.line(pad)
}

// line begins a line at the given indentation. The one-line form has none.
func (wr *Writer) line(pad string) error {
	if wr.indent == "" {
		return nil
	}
	_, err := wr.w.WriteString("\n" + pad)
	return err
}

// valueSeparator is what sits between a member name and its value.
func (wr *Writer) valueSeparator() string {
	if wr.indent == "" {
		return ":"
	}
	return ": "
}

// value renders one value laid out as though its first line began at prefix. The
// newline json.Encoder appends after every value is dropped: the JSON writer owns the
// line breaks, and a break between two entries that encoding/json would not have
// written is a changed byte.
func (wr *Writer) value(prefix string, value any) error {
	wr.buf.Reset()
	wr.enc.SetIndent(prefix, wr.indent)
	if err := wr.enc.Encode(value); err != nil {
		return err
	}
	encoded := wr.buf.Bytes()
	_, err := wr.w.Write(encoded[:len(encoded)-1])
	return err
}

// writeEncoded copies one already encoded value, indented so that its first line
// begins at prefix - the layout json.Encoder.SetIndent gives a value written from
// scratch. The one-line form has no layout to give it, and encoding/json's own
// indent is not the one-line form: it keeps its line breaks and drops only the
// padding.
func (wr *Writer) writeEncoded(prefix string, encoded []byte) error {
	if wr.indent == "" {
		_, err := wr.w.Write(encoded)
		return err
	}
	wr.buf.Reset()
	if err := json.Indent(wr.buf, encoded, prefix, wr.indent); err != nil {
		return err
	}
	_, err := wr.w.Write(wr.buf.Bytes())
	return err
}

func (wr *Writer) write(text string) error {
	_, err := wr.w.WriteString(text)
	return err
}
