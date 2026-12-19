package exstream

import "github.com/hajekt2/ccmlens/internal/designmodel"

// The source interpreter is shared with FUNCTION model reads; codeNameReference
// is the package-local name for its reference type.
type codeNameReference designmodel.CodeNameReference

func modelCodeReferences(references []codeNameReference) []designmodel.CodeNameReference {
	result := make([]designmodel.CodeNameReference, len(references))
	for i, reference := range references {
		result[i] = designmodel.CodeNameReference(reference)
	}
	return result
}

func fixupCodeNames(source string, variables, functions []codeNameReference, preserveValue bool) (string, error) {
	return designmodel.FixupCodeNames(source, modelCodeReferences(variables), modelCodeReferences(functions), preserveValue)
}
