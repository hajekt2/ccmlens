package exstream

import (
	"io"

	"github.com/hajekt2/ccmlens/internal/jsonstream"
)

// WriteIndentedJSON writes one application report straight to its caller.
//
// The report is the design CLI's largest output, and its bulk sits in four lists
// of independent entries. Rendering the whole snapshot into one buffer and then
// building an indented copy would hold several times the output in memory, so
// the four big lists go out one entry at a time and nothing collects the
// document.
//
// The bytes match the whole-value render, because encoding/json lays out a
// value from that value alone and each entry is one. What this method has to get
// right is the position each entry is handed and the set of members it writes.
//
// The members are in the order the struct declares them, which is the order the
// encoder writes them in, and the four members that carry omitempty go through
// WriteListIfAny so that a report with nothing to report writes no member rather
// than an empty list - two answers a consumer of a stored report reads
// differently. A field added to ApplicationSnapshot has to be added here too.
//
// prefix and indent are what the envelope passes: two spaces each, because the
// payload sits one level inside it. HTML escaping stays at encoding/json's
// default, because the envelope itself is written with that default.
//
// internal/output's IndentedJSONWriter is the hook this method satisfies. This
// package cannot import that one - a repository projection may not depend on the
// presentation package - so the layout lives here and the writer it uses is the
// shared internal/jsonstream.
func (snapshot ApplicationSnapshot) WriteIndentedJSON(w io.Writer, prefix, indent string) error {
	stream := jsonstream.NewWriter(w, prefix, indent, jsonstream.EscapeHTML)
	if err := stream.Member("application", snapshot.Application); err != nil {
		return err
	}
	if err := stream.Member("mode", snapshot.Mode); err != nil {
		return err
	}
	if err := jsonstream.WriteListIfAny(stream, "properties", snapshot.Properties); err != nil {
		return err
	}
	if err := jsonstream.WriteList(stream, "nodes", snapshot.Nodes); err != nil {
		return err
	}
	if err := jsonstream.WriteList(stream, "text_items", snapshot.TextItems); err != nil {
		return err
	}
	if err := jsonstream.WriteListIfAny(stream, "composed_text", snapshot.ComposedText); err != nil {
		return err
	}
	if err := stream.Member("inventories", snapshot.Inventories); err != nil {
		return err
	}
	if err := stream.Member("accounting", snapshot.Accounting); err != nil {
		return err
	}
	if err := jsonstream.WriteListIfAny(stream, "accounting_issues", snapshot.AccountingIssues); err != nil {
		return err
	}
	if err := jsonstream.WriteListIfAny(stream, "lifecycle_findings", snapshot.LifecycleFindings); err != nil {
		return err
	}
	return stream.End()
}
