package pub

// A Function is stored as the identity record followed by the function record:
//
//	u32 version = 0x67                 // a literal, so it is a class signature
//	u32 _, _, _, _, _                  // five scalars
//	u32 argument_count
//	Argument[argument_count]            // each a nested object record
//	u32 has_code
//	<compiled code blob>                // opaque; length not declared
//	u32 0x66, u32 0                     // zero-length block marker
//	String compiled_body                // read when version > 0x66
//	u32 0x42F00757
//
// Everything up to and including the argument list is positional. The blob is not,
// so the tail is located by findTrailingString, which requires the body to end
// exactly where the terminator begins; the body's own header then repeats the
// function's local id.
//
// The function-argument record has no blocks and no version-dependent field
// order. Its version is 0x65, and a higher stored version is refused. Its
// fields lie in this order:
//
//	u32 version = 0x65
//	String argument_name
//	u32 pass_method
//	u32 data_type
//	u32 is_array
//	u32 is_optional
//	String default_value
//	u32 0x42F00757
const (
	functionVersion    uint32 = 0x67
	functionBodyBlock  uint32 = 0x66
	functionArgVersion uint32 = 0x65
	// functionScalarCount is the five u32 fields between the version and the
	// argument count.
	functionScalarCount = 5
	// functionArgScalarBytes is the four u32 fields between an argument's name and
	// its default value.
	functionArgScalarBytes = 16
	// maxFunctionArgumentCount rejects a count that cannot be an argument list.
	// The format imposes no limit; this only stops a misread word from driving a
	// long walk.
	maxFunctionArgumentCount = 256
	// maxFunctionBlobSpan caps how far past the argument list the record tail is
	// looked for. The blob holds the compiled code's constant pool, so it grows
	// with the function's literals; only the marker position is bounded, so a
	// large body is unaffected.
	maxFunctionBlobSpan = 1 << 21
)

// functionRecord is the part of a Function's object record this package reads.
type functionRecord struct {
	// arguments are the declared argument names, in order. They remain separate
	// from ArgumentDetails for compatibility with the existing design-state code
	// contract.
	arguments       []string
	argumentDetails []FunctionArgumentDetails
	// body is the compiled code from the record tail. Empty when the function
	// stores none.
	body       string
	bodyOffset int
	// blobStart and blobEnd bound the compiled code blob, which is where the
	// stored Design source sits.
	blobStart int
	blobEnd   int
}

// The stored code for a pass method is 0 for a reference and 1 for a value.
// The package vocabulary prefixes both with "by-" to match the repository
// function description while preserving the raw code.
var functionArgumentPassMethods = map[uint32]string{
	0: "by-reference",
	1: "by-value",
}

// These labels name the stored data-type codes. The DTD omits formatted-text,
// but code 8 names it in the stored value set, so it remains a known label here
// rather than being collapsed into an unknown code.
var functionArgumentDataTypes = map[uint32]string{
	0:  "string",
	1:  "integer",
	2:  "boolean",
	3:  "float",
	4:  "date",
	5:  "currency",
	6:  "placeholder",
	7:  "tagged-text",
	8:  "formatted-text",
	9:  "unknown",
	10: "none",
}

// readFunctionArgument reads one nested function-argument record and returns
// its decoded metadata. Numeric enum values are retained even when no label is
// known. The two boolean flags are format booleans, so values outside 0 and 1
// reject the record rather than being silently coerced.
func readFunctionArgument(data []byte, offset, bound int) (FunctionArgumentDetails, int, bool) {
	var details FunctionArgumentDetails
	if offset < 0 || bound < offset || bound > len(data) || offset+4 > bound || u32(data, offset) != functionArgVersion {
		return details, 0, false
	}
	name, next, ok := readBoundedEncodedString(data, offset+4, bound)
	if !ok {
		return details, 0, false
	}
	if next+functionArgScalarBytes > bound {
		return details, 0, false
	}
	passMethodCode := u32(data, next)
	dataTypeCode := u32(data, next+4)
	isArrayCode := u32(data, next+8)
	isOptionalCode := u32(data, next+12)
	if isArrayCode > 1 || isOptionalCode > 1 {
		return details, 0, false
	}
	defaultValue, next, ok := readBoundedEncodedString(data, next+functionArgScalarBytes, bound)
	if !ok || next+4 > bound || u32(data, next) != objectTerminator {
		return details, 0, false
	}
	details = FunctionArgumentDetails{
		Name:           name,
		PassMethodCode: passMethodCode,
		PassMethod:     functionArgumentPassMethods[passMethodCode],
		DataTypeCode:   dataTypeCode,
		DataType:       functionArgumentDataTypes[dataTypeCode],
		IsArray:        isArrayCode == 1,
		IsOptional:     isOptionalCode == 1,
		DefaultValue:   defaultValue,
	}
	return details, next + 4, true
}

// readFunctionRecord walks a Function's two object records from its catalog row.
func readFunctionRecord(data []byte, row catalogRow, bound int) (functionRecord, bool) {
	limit := len(data)
	if bound > 0 && bound < limit {
		limit = bound
	}
	identityEnd, ok := readIdentityRecord(data, row)
	if !ok {
		return functionRecord{}, false
	}
	if identityEnd+4 > limit || u32(data, identityEnd) != functionVersion {
		return functionRecord{}, false
	}
	offset := identityEnd + 4 + 4*functionScalarCount
	if offset+4 > limit {
		return functionRecord{}, false
	}
	declared := int(u32(data, offset))
	offset += 4
	if declared < 0 || declared > maxFunctionArgumentCount {
		return functionRecord{}, false
	}
	var argumentDetails []FunctionArgumentDetails
	for i := 0; i < declared; i++ {
		details, next, ok := readFunctionArgument(data, offset, limit)
		if !ok {
			return functionRecord{}, false
		}
		argumentDetails = append(argumentDetails, details)
		offset = next
	}
	if offset+4 > limit {
		return functionRecord{}, false
	}
	blobStart := offset + 4 // past the has_code flag
	// The function record stores the compiled code blob, then the zero-length
	// block 0x66, then the body, in that order. Walking the blob therefore yields
	// the block's position outright. The bounded search is the fallback for a
	// record whose blob does not walk, so a function still resolves when the
	// blob is not readable.
	tail, ok := trailingStringAfterBlob(data, blobStart, functionBodyBlock)
	if ok && tail.end > limit {
		ok = false
	}
	if !ok {
		limit := blobStart + maxFunctionBlobSpan
		if bound > blobStart && bound < limit {
			limit = bound
		}
		tail, ok = findTrailingString(data, blobStart, limit, functionBodyBlock)
	}
	if !ok {
		return functionRecord{}, false
	}
	return functionRecord{
		arguments: argumentDetailsToNames(argumentDetails), argumentDetails: argumentDetails,
		body: tail.text, bodyOffset: tail.offset,
		blobStart: blobStart, blobEnd: tail.markerAt,
	}, true
}

func argumentDetailsToNames(details []FunctionArgumentDetails) []string {
	if len(details) == 0 {
		return nil
	}
	names := make([]string, 0, len(details))
	for _, detail := range details {
		names = append(names, detail.Name)
	}
	return names
}

// trailingStringAfterBlob reads the record tail that begins exactly where the
// compiled code blob ends, so nothing is searched for.
func trailingStringAfterBlob(data []byte, blobStart int, levels ...uint32) (trailingString, bool) {
	for _, wide := range [...]bool{false, true} {
		blob, ok := walkCodeBlob(data, blobStart, len(data), wide)
		if !ok {
			continue
		}
		if tail, ok := readTrailingString(data, blob.end, levels...); ok {
			return tail, true
		}
	}
	return trailingString{}, false
}

// readFunctionRecords resolves every Function row in the catalog. A row that does
// not resolve is absent from the result rather than approximated.
func readFunctionRecords(data []byte, catalog *packageCatalog) map[uint32]functionRecord {
	records := map[uint32]functionRecord{}
	for _, row := range catalog.rows {
		if row.typeCode != functionTypeCode {
			continue
		}
		if record, ok := readFunctionRecord(data, row, catalog.recordBounds(row)); ok {
			records[row.localID] = record
		}
	}
	return records
}
