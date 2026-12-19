package exstream

import (
	"io"

	"github.com/hajekt2/ccmlens/internal/jsonstream"
)

// A content search's answer lists every match it returns, and each match carries
// the whole fragment it landed in, so a large --limit can repeat much more
// fragment text than the matches themselves. Those matches are found one at a
// time as the repository is walked, and holding them until the document is
// written is what a large --limit costs in memory.
//
// The matches are therefore written to a spool as they are found, and the
// document is written from that spool. The pass that finds them holds one match at
// a time, and the spool holds the match bytes this answer prints anyway.

// WithMatchSpool is the answer that counted the matches a spool holds, with the
// matches themselves left to be written from the spool.
func (result ContentSearchResult) WithMatchSpool(spool *ContentItemSpool) ContentSearchResult {
	result.spool = spool
	return result
}

// WriteIndentedJSON writes the answer one member at a time, so that the document
// reaches its caller while the next match is still being read: the matches are
// the answer, and rendering them whole is the copy the JSON writer exists to avoid.
//
// The bytes are encoding/json's for the same value - the members are written in
// the order the type declares them, an optional member is left out when it is
// empty the way its tag says, and each match is indented from itself alone.
func (result ContentSearchResult) WriteIndentedJSON(w io.Writer, prefix, indent string) error {
	stream := jsonstream.NewWriter(w, prefix, indent, jsonstream.EscapeHTML)
	if result.Pattern != "" {
		if err := stream.Member("pattern", result.Pattern); err != nil {
			return err
		}
	}
	if result.Variable != "" {
		if err := stream.Member("variable", result.Variable); err != nil {
			return err
		}
	}
	if result.VariableOI != 0 {
		if err := stream.Member("variable_oi", result.VariableOI); err != nil {
			return err
		}
	}
	if result.VariableName != "" {
		if err := stream.Member("variable_name", result.VariableName); err != nil {
			return err
		}
	}
	if err := stream.Member("match_mode", result.MatchMode); err != nil {
		return err
	}
	if result.App != "" {
		if err := stream.Member("app", result.App); err != nil {
			return err
		}
	}
	if err := stream.Member("mode", result.Mode); err != nil {
		return err
	}
	if err := stream.Member("limit", result.Limit); err != nil {
		return err
	}
	if err := stream.Member("summary", result.Summary); err != nil {
		return err
	}
	if err := jsonstream.WriteList(stream, "scopes", result.Scopes); err != nil {
		return err
	}
	if err := result.writeMatches(stream); err != nil {
		return err
	}
	return stream.End()
}

// writeMatches writes the matches member from the spool when the answer was
// produced into one and from the slice otherwise.
//
// A search that returned no match names a null list, which is what encoding/json
// writes for the slice the producer left nil and what a consumer reads as "this
// search looked and found none". A spooled answer that counted none says the same
// rather than the empty list its spool would otherwise write.
func (result ContentSearchResult) writeMatches(stream *jsonstream.Writer) error {
	if spool := result.spool; spool != nil {
		if result.Summary.ReturnedMatches == 0 {
			return stream.Member("matches", nil)
		}
		return jsonstream.WriteListEncoded(stream, "matches", spool.NextEncoded)
	}
	if result.Matches == nil {
		return stream.Member("matches", nil)
	}
	return jsonstream.WriteList(stream, "matches", result.Matches)
}
