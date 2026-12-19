package cli

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func contentSearchTable(result exstream.ContentSearchResult) output.Table {
	rows := make([][]string, 0, len(result.Scopes)+len(result.Matches)+2)
	for _, scope := range result.Scopes {
		rows = append(rows, contentSummaryTableRow("scope", scope.Application.Name, scope.Mode, scope.Accounting, scope.Matches))
	}
	if result.Summary.Unreached != nil {
		unreached := *result.Summary.Unreached
		rows = append(rows, contentSummaryTableRow("unreached", contentUnreachedSummaryLabel, result.Mode, unreached.Accounting, unreached.Matches))
	}
	for _, match := range result.Matches {
		kind := "match"
		if match.Unreached {
			kind = "unreached"
		}
		rows = append(rows, contentItemTableRow(kind, match))
	}
	return contentAggregateTable(rows)
}

// contentUnreachedSummaryLabel stands where a summary row names its application.
// It is a sentence rather than a name because the row reports the opposite: the
// wording that has no application to name.
const contentUnreachedSummaryLabel = "not reached by any application"

func contentExtractTable(result exstream.ContentExtractResult) output.Table {
	rows := [][]string{contentSummaryTableRow("scope", result.Application.Name, result.Mode, result.Accounting, result.TextItems)}
	for _, item := range result.Items {
		rows = append(rows, contentItemTableRow("text", item))
	}
	return contentAggregateTable(rows)
}

// contentEncodingCheckTable renders the encoding check as a summary row
// followed by one row per unmappable character.
//
// It gets its own columns rather than reusing the aggregate table's, because
// the aggregate table is built around a text fragment and the finding here is a
// single character with a count. The summary row carries the coverage fraction,
// which is the number that decides whether an empty finding list means
// anything.
func contentEncodingCheckTable(result exstream.ContentEncodingCheckResult) output.Table {
	summary := []string{
		"summary",
		result.Application.Name,
		result.EncodingName,
		encodingCheckBaseName(result),
		result.Status,
		strconv.FormatFloat(result.CheckedCoverage, 'f', 3, 64),
		strconv.Itoa(result.CharactersChecked),
		strconv.Itoa(result.UnmappableOccurrences),
		// Six empty location and finding cells: the row reports the measurement,
		// not one character.
		"", "", "", "", "", "",
	}
	rows := [][]string{summary}
	for _, character := range result.Unmappable {
		location := character.FirstSeen
		rows = append(rows, []string{
			"unmappable",
			location.Application.Name,
			"", "", "", "", "",
			strconv.Itoa(character.Occurrences),
			character.CodePoint,
			character.Character,
			contentLocationName(location.Document),
			contentLocationName(location.Page),
			contentLocationName(location.Paragraph),
		})
	}
	return output.Table{
		Columns: []string{
			"TYPE", "APPLICATION", "ENCODING", "BASE_ENCODING", "STATUS",
			"CHECKED_COVERAGE", "CHARACTERS", "OCCURRENCES",
			"CODE_POINT", "CHARACTER", "DOCUMENT", "PAGE", "PARAGRAPH",
		},
		Rows: rows,
	}
}

func encodingCheckBaseName(result exstream.ContentEncodingCheckResult) string {
	if result.Encoding == nil {
		return ""
	}
	return result.Encoding.EncodingSource
}

// contentAggregateColumns names the aggregate table's columns in order, with the
// two that identify stored source last. NO_TEXT and MESSAGE are appended rather
// than placed beside the columns they extend: a table or CSV reader that indexes
// by position keeps every column it knew.
var contentAggregateColumns = []string{
	"TYPE", "APPLICATION", "MODE", "DECODED", "PARTIAL", "UNKNOWN", "DOCUMENT",
	"PAGE", "SECTION", "PARAGRAPH", "LIBRARY", "COMPONENT_TYPE", "STATUS",
	"MATCH_START", "MATCH_END", "TEXT", "NO_TEXT", "MESSAGE", "FUNCTION", "RULE",
}

// contentAggregateTable drops the last two columns, and the cells under them,
// from an answer that names no function or rule. `content extract` and a search
// that reads no stored source have nothing those columns could hold, so they
// render the table without that pair; only an answer with matches from a body
// gains the pair. The rendered rows say which, so no command, mode or flag
// chooses.
func contentAggregateTable(rows [][]string) output.Table {
	columns := contentAggregateColumns
	if !contentRowsNameCodeOwner(rows) {
		columns = append([]string(nil), contentAggregateColumns[:len(contentAggregateColumns)-2]...)
		kept := make([][]string, 0, len(rows))
		for _, row := range rows {
			kept = append(kept, row[:len(columns)])
		}
		rows = kept
	}
	return output.Table{Columns: columns, Rows: rows}
}

// contentRowsNameCodeOwner reports whether a rendered row names the function or
// rule whose stored source a match read. Those cells are the row's last pair,
// so their presence shows that source was read.
func contentRowsNameCodeOwner(rows [][]string) bool {
	last := len(contentAggregateColumns) - 1
	for _, row := range rows {
		if len(row) > last && (row[last-1] != "" || row[last] != "") {
			return true
		}
	}
	return false
}

func contentSummaryTableRow(kind, application, mode string, accounting exstream.ContentPayloadAccounting, count int) []string {
	return []string{
		kind,
		application,
		mode,
		strconv.Itoa(accounting.Decoded),
		strconv.Itoa(accounting.Partial),
		strconv.Itoa(accounting.Unknown),
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"",
		"payload_rows=" + strconv.Itoa(accounting.PayloadRows) + "; items=" + strconv.Itoa(count),
		strconv.Itoa(accounting.DecodedNoText),
		"",
		"",
		"",
	}
}

func contentItemTableRow(kind string, item exstream.ContentTextItem) []string {
	location := item.Location
	application := location.Application.Name
	if item.Unreached {
		application = contentUnreachedSummaryLabel
	}
	return []string{
		kind,
		application,
		"",
		"",
		"",
		"",
		contentLocationName(location.Document),
		contentLocationName(location.Page),
		contentSectionPath(location.Sections),
		contentLocationName(location.Paragraph),
		contentObjectPath(location.Libraries),
		strconv.FormatInt(item.ComponentType, 10),
		item.DecodeStatus,
		contentMatchOffset(item.MatchStart),
		contentMatchOffset(item.MatchEnd),
		item.Fragment.Text,
		"",
		contentLocationName(location.Message),
		contentCodeOwnerName(location.Function),
		contentCodeOwnerName(location.Rule),
	}
}

func contentObjectPath(locations []exstream.ContentObjectLocation) string {
	parts := make([]string, 0, len(locations))
	for _, location := range locations {
		parts = append(parts, location.Name)
	}
	return strings.Join(parts, "/")
}

func contentMatchOffset(offset *int) string {
	if offset == nil {
		return ""
	}
	return strconv.Itoa(*offset)
}

func contentLocationName(location *exstream.ContentObjectLocation) string {
	if location == nil {
		return ""
	}
	return location.Name
}

// contentCodeOwnerName names a function or a rule a match reads. The rule an
// owner carries inline stores no name, and its OI is the handle `object describe
// --kind rule` takes, so the column falls back to the number: a row would
// otherwise show wording with nothing saying where it came from.
func contentCodeOwnerName(location *exstream.ContentObjectLocation) string {
	if location == nil {
		return ""
	}
	if location.Name != "" {
		return location.Name
	}
	return strconv.FormatInt(location.OI, 10)
}

func contentSectionPath(sections []exstream.ContentObjectLocation) string {
	parts := make([]string, 0, len(sections))
	for _, section := range sections {
		parts = append(parts, section.Name)
	}
	return strings.Join(parts, "/")
}
