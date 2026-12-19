package exstream

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// DocumentReference names one object a document uses, the role that use has,
// and the document path that reaches it.
//
// The role is the one `app content-tree` publishes for the same edge: a
// hierarchy reference takes its role from hierarchy_references.go, and a
// component reference takes the role internal/exstream gives the column or
// relation it came from. A document's reference list is therefore a flattened
// content tree, not a second vocabulary for the same edges.
//
// A data file and a data field are reached through the variables the document
// uses: the layout rows that map those variables are the fields, and the owner
// of a row is the file.
type DocumentReference struct {
	Kind           string `json:"kind"`
	Role           string `json:"role"`
	DXFElement     string `json:"dxf_element,omitempty"`
	DXFReference   string `json:"dxf_reference,omitempty"`
	OI             int64  `json:"oi,omitempty"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
	Name           string `json:"name,omitempty"`
	Status         int64  `json:"status,omitempty"`
	StatusLabel    string `json:"status_label,omitempty"`
	Path           string `json:"path"`

	// DataFile, RecordNum, Seq, Usage, FormatType, Offset, Length and
	// LogicalPath describe a data_field entry: one layout row of the data file
	// that maps the variable this path uses.
	DataFile        string `json:"data_file,omitempty"`
	DataFileOI      int64  `json:"data_file_oi,omitempty"`
	DataFileVersion int64  `json:"data_file_version,omitempty"`
	RecordNum       int64  `json:"record_num,omitempty"`
	Seq             int64  `json:"seq,omitempty"`
	Usage           string `json:"usage,omitempty"`
	FormatType      string `json:"format_type,omitempty"`
	Offset          string `json:"offset,omitempty"`
	Length          string `json:"length,omitempty"`
	LogicalPath     string `json:"logical_path,omitempty"`
}

// The five object families a document reference list answers for.
const (
	documentReferenceVariable  = "variable"
	documentReferenceRule      = "rule"
	documentReferenceFunction  = "function"
	documentReferenceDataFile  = "data_file"
	documentReferenceDataField = "data_field"
)

// DocumentDescriptionWithReferences describes one document with the objects it
// uses. It is DocumentDescription plus the reference list; nothing the plain
// describe returns changes.
func (s Store) DocumentDescriptionWithReferences(ctx context.Context, name, mode string) (DocumentDescription, error) {
	s = s.WithMode(mode)
	description, err := s.DocumentDescription(ctx, name, mode)
	if err != nil {
		return description, err
	}
	references, err := s.documentReferences(ctx, description, mode)
	description.References = references
	return description, err
}

func (s Store) documentReferences(ctx context.Context, description DocumentDescription, mode string) ([]DocumentReference, error) {
	tree := documentReferenceTree(description)
	if err := s.indexDocumentReferenceNames(ctx, &tree, description); err != nil {
		return nil, err
	}
	populateApplicationContentTreeReferences(&tree)

	documentPath := documentReferencePathNode("document", description.Document.Name, description.Document.OI, 0)
	var result []DocumentReference
	// The document rule is not part of the document references block, so it is
	// named here with the role `app content-tree` gives DOCUMENT.RULE_OI.
	if description.Document.Rule.OI != 0 {
		result = append(result, documentReferenceOfObjectRef(documentReferenceRule, "document_rule", description.Document.Rule, documentPath))
	}
	// The document's own variable columns keep the block plain `document
	// describe` already publishes, so both reads name those edges alike.
	result = appendDocumentReferenceBlock(result, description.Document.References, documentPath)
	document := tree.Documents[0]
	for _, page := range document.Pages {
		pagePath := documentPath + "/" + documentReferencePathNode("page", page.Name, page.OI, page.Seq)
		result = appendPageReferenceBlock(result, page.References, pagePath)
		result = appendDocumentComponentReferences(result, page.Components, pagePath)
	}
	result = s.appendSectionReferences(ctx, result, document.Sections, documentPath)
	result = s.appendDataReferences(ctx, result, mode)
	return sortedDocumentReferences(result), nil
}

// appendSectionReferences walks the document tree. Component references are
// resolved per paragraph so each one carries the paragraph and component that
// declare it.
func (s Store) appendSectionReferences(ctx context.Context, result []DocumentReference, sections []ContentTreeSection, parentPath string) []DocumentReference {
	for _, section := range sections {
		sectionPath := parentPath + "/" + documentReferencePathNode("section", section.Section.Name, section.Section.OI, section.Section.Seq)
		result = appendSectionReferenceBlock(result, section.Section.References, sectionPath)
		refsByParagraph := componentRefsByParagraph(section.Section.ComponentRefs)
		for _, paragraph := range section.Paragraphs {
			paragraphPath := sectionPath + "/" + documentReferencePathNode("paragraph", paragraph.Paragraph.Name, paragraph.Paragraph.RefOI, paragraph.Paragraph.Seq)
			result = appendParagraphReferenceBlock(result, paragraph.Paragraph.References, paragraphPath)
			components, err := s.contentComponents(ctx, refsByParagraph[paragraph.Paragraph.RefOI], paragraph.Paragraph.RefOI, 0, 0, map[string]bool{})
			if err != nil {
				// The plain describe already reports component findings for
				// this paragraph; a component read that fails must not fail the
				// reference list.
				continue
			}
			result = appendDocumentComponentReferences(result, components, paragraphPath)
		}
		result = s.appendSectionReferences(ctx, result, section.Sections, sectionPath)
	}
	return result
}

func appendDocumentComponentReferences(result []DocumentReference, components []ContentComponent, parentPath string) []DocumentReference {
	for _, component := range components {
		componentPath := parentPath + "/component:" + fmt.Sprint(component.Seq)
		for _, ref := range component.Refs {
			if !isDocumentReferenceKind(ref.Kind) {
				continue
			}
			result = append(result, documentReferenceOfFinding(ref, componentPath))
		}
		result = appendDocumentComponentReferences(result, component.Children, componentPath)
	}
	return result
}

// appendDataReferences adds the data files and data fields behind every
// variable the document uses. A variable's layout rows name both: the row is
// the field, and the row's owner is the file.
func (s Store) appendDataReferences(ctx context.Context, result []DocumentReference, mode string) []DocumentReference {
	pathsByVariable := map[int64][]string{}
	namesByVariable := map[int64]string{}
	for _, item := range result {
		if item.Kind != documentReferenceVariable || item.OI == 0 {
			continue
		}
		pathsByVariable[item.OI] = append(pathsByVariable[item.OI], item.Path)
		if item.Name != "" {
			namesByVariable[item.OI] = item.Name
		}
	}
	variableOIs := make([]int64, 0, len(pathsByVariable))
	for oi := range pathsByVariable {
		variableOIs = append(variableOIs, oi)
	}
	sort.Slice(variableOIs, func(i, j int) bool { return variableOIs[i] < variableOIs[j] })
	for _, variableOI := range variableOIs {
		paths := sortedUnique(pathsByVariable[variableOI])
		uses, _, err := s.variableDataFileLayoutUses(ctx, variableOI, mode, componentUseBound)
		if err != nil {
			return result
		}
		for _, dataFile := range mergedDataFileUses(uses) {
			for _, path := range paths {
				result = append(result, DocumentReference{
					Kind:            documentReferenceDataFile,
					Role:            "data_file_variable_reference",
					DXFElement:      objectRefDXFElement("data_file"),
					DXFReference:    objectRefDXFReference("data_file"),
					OI:              dataFile.DataFileOI,
					Version:         dataFile.DataFileVersion,
					DisplayVersion:  dataFile.DisplayVersion,
					Name:            dataFile.DataFileName,
					Status:          dataFile.Status,
					StatusLabel:     dataFile.StatusLabel,
					Path:            path,
					DataFile:        dataFile.DataFileName,
					DataFileOI:      dataFile.DataFileOI,
					DataFileVersion: dataFile.DataFileVersion,
				})
			}
		}
		for _, use := range uses {
			for _, path := range paths {
				result = append(result, DocumentReference{
					Kind:            documentReferenceDataField,
					Role:            "data_file_layout_variable",
					DXFElement:      objectRefDXFElement("data_file"),
					DXFReference:    objectRefDXFReference("data_file"),
					OI:              variableOI,
					Name:            namesByVariable[variableOI],
					Path:            path,
					DataFile:        use.DataFileName,
					DataFileOI:      use.DataFileOI,
					DataFileVersion: use.DataFileVersion,
					RecordNum:       use.RecordNum,
					Seq:             use.Seq,
					Usage:           use.Usage,
					FormatType:      use.FormatType,
					Offset:          use.Offset,
					Length:          use.Length,
					LogicalPath:     use.LogicalPath,
				})
			}
		}
	}
	return result
}

// mergedDataFileUses keeps one identity per data file a variable is mapped
// from, at the version the layout row names.
func mergedDataFileUses(uses []VariableDataFileLayoutUse) []VariableDataFileLayoutUse {
	seen := map[string]bool{}
	var result []VariableDataFileLayoutUse
	for _, use := range uses {
		key := fmt.Sprintf("%d:%d", use.DataFileOI, use.DataFileVersion)
		if use.DataFileOI == 0 || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, use)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].DataFileOI != result[j].DataFileOI {
			return result[i].DataFileOI < result[j].DataFileOI
		}
		return result[i].DataFileVersion < result[j].DataFileVersion
	})
	return result
}

func appendDocumentReferenceBlock(result []DocumentReference, refs *DocumentReferences, path string) []DocumentReference {
	if refs == nil {
		return result
	}
	for _, ref := range []*ObjectRef{refs.PaperTypeVariable, refs.MessageIncludeVariable, refs.ParagraphIncludeVariable, refs.IDVariable} {
		result = appendDocumentReferenceRef(result, documentReferenceVariable, ref, path)
	}
	return result
}

func appendPageReferenceBlock(result []DocumentReference, refs *DocumentPageReferences, path string) []DocumentReference {
	if refs == nil {
		return result
	}
	for _, ref := range []*ObjectRef{refs.PaperTypeVariable, refs.IDVariable, refs.HyperlinkVariable, refs.AccessibilityLanguageVariable, refs.WeightVariable} {
		result = appendDocumentReferenceRef(result, documentReferenceVariable, ref, path)
	}
	result = appendDocumentReferenceRef(result, documentReferenceRule, refs.Rule, path)
	for _, ref := range []*ObjectRef{refs.InitFunction, refs.ValidateFunction} {
		result = appendDocumentReferenceRef(result, documentReferenceFunction, ref, path)
	}
	return result
}

func appendParagraphReferenceBlock(result []DocumentReference, refs *SectionParagraphReferences, path string) []DocumentReference {
	if refs == nil {
		return result
	}
	for _, ref := range []*ObjectRef{refs.PaperTypeVariable, refs.IDVariable, refs.HyperlinkVariable, refs.AccessibilityLanguageVariable} {
		result = appendDocumentReferenceRef(result, documentReferenceVariable, ref, path)
	}
	result = appendDocumentReferenceRef(result, documentReferenceRule, refs.Rule, path)
	for _, ref := range []*ObjectRef{refs.InitFunction, refs.ValidateFunction} {
		result = appendDocumentReferenceRef(result, documentReferenceFunction, ref, path)
	}
	return result
}

func appendSectionReferenceBlock(result []DocumentReference, refs *DocumentSectionReferences, path string) []DocumentReference {
	if refs == nil {
		return result
	}
	return appendDocumentReferenceRef(result, documentReferenceRule, refs.Rule, path)
}

func appendDocumentReferenceRef(result []DocumentReference, kind string, ref *ObjectRef, path string) []DocumentReference {
	if ref == nil || ref.OI == 0 {
		return result
	}
	return append(result, documentReferenceOfObjectRef(kind, ref.Role, *ref, path))
}

func documentReferenceOfObjectRef(kind, role string, ref ObjectRef, path string) DocumentReference {
	return DocumentReference{
		Kind:           kind,
		Role:           role,
		DXFElement:     firstNonEmpty(ref.DXFElement, objectRefDXFElement(kind)),
		DXFReference:   firstNonEmpty(ref.DXFReference, objectRefDXFReference(kind)),
		OI:             ref.OI,
		Version:        ref.Version,
		DisplayVersion: ref.DisplayVersion,
		Name:           ref.Name,
		Status:         ref.Status,
		StatusLabel:    ref.StatusLabel,
		Path:           path,
	}
}

func documentReferenceOfFinding(ref ComponentFinding, path string) DocumentReference {
	return DocumentReference{
		Kind:           ref.Kind,
		Role:           ref.Role,
		DXFElement:     ref.DXFElement,
		DXFReference:   ref.DXFReference,
		OI:             ref.OI,
		Version:        ref.Version,
		DisplayVersion: displayVersion(ref.Version),
		Name:           ref.Name,
		Status:         ref.Status,
		StatusLabel:    ref.StatusLabel,
		Path:           path,
	}
}

func isDocumentReferenceKind(kind string) bool {
	switch kind {
	case documentReferenceVariable, documentReferenceRule, documentReferenceFunction:
		return true
	default:
		return false
	}
}

// documentReferenceTree is the document's own content tree, without the
// application walk: the shared population step then names every hierarchy edge
// the document reaches with the role `app content-tree` uses.
func documentReferenceTree(description DocumentDescription) ApplicationContentTree {
	document := ContentTreeDocument{
		Document: description.Document,
		Pages:    description.Pages,
		Sections: documentReferenceSections(description.Sections),
	}
	return ApplicationContentTree{Mode: description.Mode, Documents: []ContentTreeDocument{document}}
}

func documentReferenceSections(sections []DocumentSection) []ContentTreeSection {
	result := make([]ContentTreeSection, 0, len(sections))
	for _, section := range sections {
		item := ContentTreeSection{Section: section}
		for _, paragraph := range section.Paragraphs {
			item.Paragraphs = append(item.Paragraphs, ContentTreeParagraph{Paragraph: paragraph})
		}
		item.Sections = documentReferenceSections(section.Sections)
		result = append(result, item)
	}
	return result
}

// indexDocumentReferenceNames loads the objects the document's hierarchy names,
// so the population step can publish a name beside every reference it sets.
func (s Store) indexDocumentReferenceNames(ctx context.Context, tree *ApplicationContentTree, description DocumentDescription) error {
	uniqueRefs := newContentTreeUniqueRefs()
	addStringRef(uniqueRefs, "rule", description.Document.RuleOI)
	addStringRef(uniqueRefs, "message", description.Document.BackPageOI)
	for _, name := range []string{"paper_type_variable_oi", "message_selection_variable_oi", "paragraph_selection_variable_oi", "id_variable_oi"} {
		addStringRef(uniqueRefs, "variable", documentPropertyValue(description.Document, name))
	}
	for _, page := range description.Pages {
		addPageSupportRefs(uniqueRefs, page)
		addContentComponentSummary(&ContentTreeSummary{}, uniqueRefs, page.Components)
	}
	addDocumentSectionSupportRefs(uniqueRefs, description.Sections)
	var err error
	if tree.ReferencedVariables, err = s.resolveOIs(ctx, "variable", "E_VARIABLE", uniqueRefs.variableOIs()); err != nil {
		return err
	}
	if tree.ReferencedRules, err = s.resolveOIs(ctx, "rule", "LIBRARYRULE", uniqueRefs.ruleOIs()); err != nil {
		return err
	}
	if tree.ReferencedFunctions, err = s.resolveOIs(ctx, "function", "EFUNCTION", uniqueRefs.functionOIs()); err != nil {
		return err
	}
	return nil
}

func addDocumentSectionSupportRefs(uniqueRefs *contentTreeUniqueRefs, sections []DocumentSection) {
	for _, section := range sections {
		addSectionSupportRefs(uniqueRefs, section)
		for _, finding := range section.ComponentFindings {
			uniqueRefs.add(finding)
		}
		addDocumentSectionSupportRefs(uniqueRefs, section.Sections)
	}
}

func documentReferencePathNode(kind, name string, oi, seq int64) string {
	label := name
	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("oi=%d", oi)
	}
	node := kind + ":" + label
	if seq != 0 {
		node += fmt.Sprintf("#%d", seq)
	}
	return node
}

func sortedUnique(paths []string) []string {
	result := append([]string(nil), paths...)
	sort.Strings(result)
	unique := result[:0]
	for _, path := range result {
		if len(unique) > 0 && unique[len(unique)-1] == path {
			continue
		}
		unique = append(unique, path)
	}
	return unique
}

func sortedDocumentReferences(items []DocumentReference) []DocumentReference {
	sort.SliceStable(items, func(i, j int) bool {
		left, right := items[i], items[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.Path != right.Path {
			return left.Path < right.Path
		}
		if left.Role != right.Role {
			return left.Role < right.Role
		}
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		if left.DataFileOI != right.DataFileOI {
			return left.DataFileOI < right.DataFileOI
		}
		if left.DataFileVersion != right.DataFileVersion {
			return left.DataFileVersion < right.DataFileVersion
		}
		if left.RecordNum != right.RecordNum {
			return left.RecordNum < right.RecordNum
		}
		return left.Seq < right.Seq
	})
	return uniqueDocumentReferences(items)
}

// uniqueDocumentReferences keeps one entry per (kind, role, object, path, data
// row), so a repeated traversal cannot repeat a line a reader already has.
func uniqueDocumentReferences(items []DocumentReference) []DocumentReference {
	seen := make(map[string]bool, len(items))
	result := items[:0]
	for _, item := range items {
		key := fmt.Sprintf("%s|%s|%d|%s|%d|%d|%d|%d", item.Kind, item.Role, item.OI, item.Path, item.DataFileOI, item.DataFileVersion, item.RecordNum, item.Seq)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}
