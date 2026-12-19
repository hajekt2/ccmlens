package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The encoding chain.
//
// An output device names a USER_ENCODING, which names a BASE_ENCODING, which
// either carries a mapping table or carries none. Following that chain answers
// the question an operator actually has - what can this device print.

// UserEncodingDescription describes one user encoding and the coverage of the
// base encoding it resolves to.
func (s Store) UserEncodingDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.SupportObjectDescription(ctx, name, mode, SupportObjectOptions{
		Kind:            "encoding",
		Table:           "USER_ENCODING",
		TypeColumns:     []string{"BASE_ENCODING_OI"},
		PropertyColumns: []string{"BASE_ENCODING_OI", "USAGE_MASK"},
		UsedBy: []SupportObjectUse{
			{Kind: "output_device", Table: "OUTDEV", Column: "USER_ENCODING_OI", Role: "output_device_encoding"},
			{Kind: "data_file", Table: "EX_DATAFILE", Column: "USER_ENCODING_OI", Role: "data_file_encoding"},
		},
	})
	if err != nil || result.Details == nil {
		return result, err
	}
	coverage, err := s.encodingCoverage(ctx, parseInt(result.Columns["BASE_ENCODING_OI"]))
	if err != nil {
		return result, err
	}
	result.Details.EncodingCoverage = coverage
	return result, nil
}

// userEncodingCoverage resolves a USER_ENCODING to its base encoding and
// summarises it. This is the step an output device takes: the device names a
// user encoding, and only the user encoding knows which base encoding backs it.
func (s Store) userEncodingCoverage(ctx context.Context, userEncodingOI int64) (*EncodingCoverage, error) {
	if userEncodingOI == 0 {
		return nil, nil
	}
	exists, err := s.tableExists(ctx, "USER_ENCODING")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.readModel.EncodingRows(ctx, "USER_ENCODING", userEncodingOI)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &EncodingCoverage{Status: "unknown", Reason: "the user encoding this device names is not in USER_ENCODING"}, nil
	}
	encodingSourceOI := parseInt(rows[0].Text("BASE_ENCODING_OI"))
	return s.encodingCoverage(ctx, encodingSourceOI)
}

// resolvedEncoding is a base encoding read from the repository: the summary a
// caller reports and, when the repertoire is known, the set of code points it
// can emit. The set is what a coverage check needs and the summary is not, so
// they travel together rather than the check re-reading the source.
type resolvedEncoding struct {
	Coverage EncodingCoverage
	// Repertoire is nil unless Coverage.Status is `decoded`.
	Repertoire repertoire
}

// encodingCoverage reads one BASE_ENCODING row and summarises what it can emit.
//
// A missing row, a table that fails to read and a row this CLI cannot measure
// are different answers and are reported as such: a built-in converter whose
// name is a standard the repertoire follows from is not a gap in this CLI's
// knowledge, whereas a table that fails to read is.
func (s Store) encodingCoverage(ctx context.Context, encodingSourceOI int64) (*EncodingCoverage, error) {
	resolved, err := s.resolveEncoding(ctx, encodingSourceOI)
	if err != nil || resolved == nil {
		return nil, err
	}
	return &resolved.Coverage, nil
}

// resolveEncoding reads one BASE_ENCODING row into a summary and, where the
// repertoire is known, the predicate a coverage check uses.
func (s Store) resolveEncoding(ctx context.Context, encodingSourceOI int64) (*resolvedEncoding, error) {
	if encodingSourceOI == 0 {
		return nil, nil
	}
	exists, err := s.tableExists(ctx, "BASE_ENCODING")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.readModel.EncodingRows(ctx, "BASE_ENCODING", encodingSourceOI)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &resolvedEncoding{Coverage: EncodingCoverage{Status: "unknown", Reason: "the base encoding this encoding names is not in BASE_ENCODING", EncodingSourceOI: encodingSourceOI}}, nil
	}
	oi, name, converterType := parseInt(rows[0].Text("OI")), rows[0].Text("NAME"), parseInt(rows[0].Text("CONVERTER_TYPE"))
	source, _ := rows[0].Stored("ENCODING_SOURCE").Blob()

	identity := EncodingCoverage{
		EncodingSourceOI:  oi,
		EncodingSource:    name,
		ConverterTypeCode: formatEnumCode(converterType),
		ConverterType:     converterTypeLabels[converterType],
	}
	if converter, ok := builtinConverterFor(name, converterType, len(source) > 0); ok {
		// A built-in converter type, no stored table and a name this CLI can
		// measure: the format's ICU library builds the converter from the row,
		// so the name is the whole identity.
		summary := summariseBuiltinEncoding(converter)
		return &resolvedEncoding{Coverage: withEncodingIdentity(summary, identity), Repertoire: converter}, nil
	}
	if len(source) == 0 {
		identity.Status = "unavailable"
		identity.Reason = "the encoding carries no mapping table because a built-in converter handles it"
		return &resolvedEncoding{Coverage: identity}, nil
	}
	got := payload.ReadEncodingSource(source)
	if got.End != len(source) {
		identity.Status = "unknown"
		identity.Reason = encodingReadReason(got, len(source))
		return &resolvedEncoding{Coverage: identity}, nil
	}
	mapped := make(map[rune]bool, len(got.Mappings))
	for _, m := range got.Mappings {
		mapped[rune(m.Code)] = true
	}
	return &resolvedEncoding{Coverage: withEncodingIdentity(summariseEncoding(got), identity), Repertoire: mappedTableRepertoire(mapped)}, nil
}

// withEncodingIdentity adds the row's own identity to a repertoire summary.
func withEncodingIdentity(summary, identity EncodingCoverage) EncodingCoverage {
	summary.EncodingSourceOI = identity.EncodingSourceOI
	summary.EncodingSource = identity.EncodingSource
	summary.ConverterTypeCode = identity.ConverterTypeCode
	summary.ConverterType = identity.ConverterType
	return summary
}

// encodingReadReason says where the reader stopped, so a failure names the
// field the read could not cross.
func encodingReadReason(got payload.EncodingSource, size int) string {
	if got.Stopped != "" {
		return fmt.Sprintf("the mapping table stopped at %s, %+d bytes from the end", got.Stopped, got.End-size)
	}
	return fmt.Sprintf("the mapping table ended %+d bytes from where it should", got.End-size)
}
