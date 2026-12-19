package pub

import "strings"

// A package stores each formula, function, and rule twice: as compiled
// JavaScript, and as the original Exstream Design source the author typed. The
// source is the field immediately before the step table at the end of the
// compiled code blob the object record carries; see codeblob.go for the blob's
// layout.
//
// The stored source keeps comments, indentation, declared local types, and
// literal spellings such as TRUE and FALSE, none of which survive compilation.
// It is therefore preferred over reconstructing a body from the compiled form.
//
// Rules built with the condition editor rather than typed as logic have no
// stored source. That is expected, not a decoding failure.

// storedSourceAt reads the blob that starts exactly at offset. The blob sits
// immediately after its has_code flag, so a Function's record gives its position
// outright and nothing is searched for.
func storedSourceAt(data []byte, offset, limit, expectedEnd int) string {
	for _, wide := range [...]bool{false, true} {
		if blob, ok := walkCodeBlob(data, offset, limit, wide); ok && blob.end == expectedEnd {
			return sourceOf(blob)
		}
	}
	return ""
}

// storedSource walks the compiled code blob inside an object's own region and
// returns the Design source the blob declares.
//
// expectedEnd is where the record already knows the blob has to finish, or 0 when
// the record carries plain fields after it. A blob that ends anywhere else is
// rejected outright rather than preferred against another candidate.
func storedSource(data []byte, start, limit, expectedEnd int) string {
	blob, ok := findCodeBlob(data, start, limit)
	if !ok {
		return ""
	}
	if expectedEnd != 0 && blob.end != expectedEnd {
		return ""
	}
	return sourceOf(blob)
}

func sourceOf(blob codeBlob) string {
	return normalizeStoredSource(blob.source)
}

// normalizeStoredSource converts the stored CRLF line endings to LF and drops
// the trailing whitespace stored after it. The body is otherwise verbatim.
func normalizeStoredSource(text string) string {
	if text == "" {
		return ""
	}
	return strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), " \t\r\n")
}

// attachStoredSources binds each code body to the Design source stored with it,
// walking only the region of the object record that holds the compiled code blob.
//
// Each kind supplies the tightest bound its own record proves. A Function record
// declares both ends: the blob sits immediately after the has_code flag, so the
// position is read rather than searched for. A Rule's blob runs to
// the end of its plain region, so the walk has to land there. A Variable stores
// further plain fields after the blob, so there is no exact right bound; the walk
// being the only one in the region is what stands in for it, and the blob repeats
// the variable's own name.
func attachStoredSources(objects []PackageObject, data []byte, records codeRecords) {
	for index := range objects {
		object := &objects[index]
		if object.LocalID == nil || object.Code == nil {
			continue
		}
		localID := *object.LocalID
		switch object.Code.Kind {
		case formulaKind:
			record := records.variables[localID]
			object.Code.SourceText = storedSource(data, record.plainStart, record.plainEnd, 0)
		case functionKind:
			record := records.functions[localID]
			object.Code.SourceText = storedSourceAt(data, record.blobStart, record.blobEnd, record.blobEnd)
		case ruleKind:
			record := records.rules[localID]
			object.Code.SourceText = storedSource(data, record.plainStart, record.plainEnd, record.plainEnd)
		}
	}
}
