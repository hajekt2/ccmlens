package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Reading the rows of the objects a document scope added from its reference
// lists.
//
// The scope adds an object when a scoped document's reference list names it and
// the application's own closure does not carry it. That object's version, name,
// and oi come from the reference list, and everything else the contract states
// about it comes from the same indexed reads the whole-application document
// makes - just for this smaller population, so a scoped document states the same
// objects `document describe --references` names with the same fields filled.
//
// One family is deliberately reduced. A data file the document merely maps is
// carried with its identity, format, and paths, and its mapping body is declared
// unavailable: the body is the file's own layout, hundreds to thousands of rows,
// and it is not the document's data-file inventory. Saying so on the object is
// the contract's answer to a field a producer knows it did not carry.

// scopeDataFileBodyReason explains the one reduced field of an added data file.
const scopeDataFileBodyReason = "this data file is carried because a scoped document's variable is one of its fields, " +
	"so its identity, format, and paths are stated; its mapping body is the file's own layout rather than the document's " +
	"data-file inventory, and reading it for every file the document maps is what the document scope exists to avoid"

// CompleteScopeReads fills the reads a document scope needs for the objects it
// added from its reference lists.
//
// It is one call because the five reads are one answer: an object added by a
// reference is stated from the same population reads the whole-application
// document uses, narrowed to that object. A caller that skipped one would publish
// an object the reference list names and declare it unread.
func (s Store) CompleteScopeReads(ctx context.Context, scope DesignStateScope,
	depth designstate.Depth, reads DesignStateReads) (DesignStateReads, error) {

	if len(scope.ReferencedObjects) == 0 {
		return reads, nil
	}
	var variableVersions []VariableVersion
	var dataFileVersions []DataFileVersion
	var objectVersions []RepositoryObjectVersion
	for _, added := range scope.ReferencedObjects {
		object := designStateRepositoryObjectVersion(added.Kind, added.OI, added.Version, nil)
		if object.Table != "" {
			objectVersions = append(objectVersions, object)
		}
		switch added.Kind {
		case "variable":
			variableVersions = append(variableVersions, VariableVersion{OI: added.OI, Version: added.Version})
		case "data_file":
			if added.Version != 0 {
				dataFileVersions = append(dataFileVersions, DataFileVersion{OI: added.OI, Version: added.Version})
			}
		}
	}

	if len(variableVersions) > 0 && s.readModel != nil {
		settings, _, err := VariableSettingsByVersion(ctx, s.readModel, variableVersions)
		if err != nil {
			return reads, err
		}
		if reads.VariableSettings == nil {
			reads.VariableSettings = map[VariableVersion]VariableSettings{}
		}
		for version, value := range settings {
			if _, taken := reads.VariableSettings[version]; !taken {
				reads.VariableSettings[version] = value
			}
		}
	}
	if len(dataFileVersions) > 0 {
		settings, err := s.DataFileSettingsByVersion(ctx, dataFileVersions)
		if err != nil {
			return reads, err
		}
		if reads.DataFiles == nil {
			reads.DataFiles = map[DataFileVersion]DataFileSettings{}
		}
		for version, value := range settings {
			if _, taken := reads.DataFiles[version]; !taken {
				reads.DataFiles[version] = value
			}
		}
	}
	reduceAddedDataFileBodies(scope, &reads)
	if len(objectVersions) > 0 {
		edits, err := s.LastEditByObject(ctx, objectVersions)
		if err != nil {
			return reads, err
		}
		if reads.LastEdits.ByObject == nil {
			reads.LastEdits.ByObject = map[RepositoryObjectVersion]string{}
		}
		if reads.LastEdits.TablesWithoutColumn == nil {
			reads.LastEdits.TablesWithoutColumn = map[string]bool{}
		}
		for object, value := range edits.ByObject {
			if _, taken := reads.LastEdits.ByObject[object]; !taken {
				reads.LastEdits.ByObject[object] = value
			}
		}
		for table, value := range edits.TablesWithoutColumn {
			reads.LastEdits.TablesWithoutColumn[table] = value
		}
		if depth.Detailed() {
			codes, err := s.CodeByObject(ctx, objectVersions)
			if err != nil {
				return reads, err
			}
			if reads.Codes == nil {
				reads.Codes = map[RepositoryObjectVersion]RepositoryCode{}
			}
			for object, value := range codes {
				if _, taken := reads.Codes[object]; !taken {
					reads.Codes[object] = value
				}
			}
		}
	}
	return reads, nil
}

// reduceAddedDataFileBodies states the one reduced field of a data file the
// scope added from a reference list.
//
// The row is still read, so the object states its identity, format, and paths;
// the mapping body is dropped and declared, because it is the file's own layout
// rather than the document's data-file inventory. A row that was not read at all
// already declares the whole data_file member on the object, which is the wider
// statement and is left alone.
func reduceAddedDataFileBodies(scope DesignStateScope, reads *DesignStateReads) {
	for _, added := range scope.ReferencedObjects {
		if added.Kind != "data_file" || !added.BodyUnavailable {
			continue
		}
		version := DataFileVersion{OI: added.OI, Version: added.Version}
		value, read := reads.DataFiles[version]
		if !read {
			continue
		}
		value.Mappings = nil
		value.Unavailable = append(value.Unavailable,
			DataFileFieldUnavailable{Path: "data_file.mappings", Reason: scopeDataFileBodyReason})
		reads.DataFiles[version] = value
	}
}

// ReadScopedDesignState reads one application snapshot and restricts it to the
// named documents, in one call.
//
// The order is the point. The whole-application reads run first, because the
// scope's variable-settings edge has to see what a scoped variable's own row
// calls, and the scope is then resolved from those reads. The objects the
// reference lists add are read last, narrowed to what the reference lists named,
// so the cost of a scope stays proportional to the scope and the object list
// equals the published reference list.
func (s Store) ReadScopedDesignState(ctx context.Context, snapshot ApplicationSnapshot,
	depth designstate.Depth, documents []string) (DesignStateScope, DesignStateReads, error) {

	reads, err := ReadDesignState(ctx, s, snapshot, depth)
	if err != nil {
		return DesignStateScope{}, DesignStateReads{}, err
	}
	scope, err := ScopeSnapshotToDocuments(ctx, s, snapshot, reads, documents)
	if err != nil {
		return DesignStateScope{}, DesignStateReads{}, err
	}
	reads, err = s.CompleteScopeReads(ctx, scope, depth, reads)
	if err != nil {
		return DesignStateScope{}, DesignStateReads{}, fmt.Errorf("read the objects document %s references: %w",
			scopeDocumentNames(scope), err)
	}
	return scope, reads, nil
}

// scopeDocumentNames composes a scope's documents for an error message.
func scopeDocumentNames(scope DesignStateScope) string {
	names := make([]string, 0, len(scope.Documents))
	for _, document := range scope.Documents {
		name := document.Name
		if name == "" {
			name = "oi " + strconv.FormatInt(document.OI, 10)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return fmt.Sprintf("%q", names)
}
