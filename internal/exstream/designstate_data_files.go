package exstream

import (
	"github.com/hajekt2/ccmlens/internal/designstate"
)

// DesignStateDataFileVersions lists the data-file rows this document names.
// Direct application data files are part of snapshotInventories alongside
// files reached through queues and metadata, so this one list covers both
// routes and preserves the version the graph resolved.
func DesignStateDataFileVersions(snapshot ApplicationSnapshot) []DataFileVersion {
	var files []DataFileVersion
	for _, item := range snapshot.Inventories.Resources {
		if item.Kind != "data_file" || item.OI == 0 || item.Name == "" {
			continue
		}
		files = append(files, DataFileVersion{OI: item.OI, Version: item.Version})
	}
	return files
}

// addDataFile fills the shared data-file group from the batched population
// read. A row returned with no mappings still sets dataFileRead: an empty
// mapping list is a repository fact, while a missing row is an unread group.
func (p *designStateProjection) addDataFile(object *designStateObject,
	item SnapshotInventoryItem) {
	if object.object.Identity.ObjectType != designstate.ObjectTypeDataFile || object.dataFileRead {
		return
	}
	stored, read := p.dataFileSettings[DataFileVersion{OI: item.OI, Version: item.Version}]
	if !read {
		return
	}
	object.dataFileRead = true
	object.object.DataFile = p.designStateDataFile(stored)
	for _, unavailable := range stored.Unavailable {
		state := designstate.NotDecoded
		if unavailable.Partial {
			state = designstate.Partial
		}
		object.dataFileUnavailable = append(object.dataFileUnavailable, designstate.FieldAvailability{
			Path: unavailable.Path, State: state, Reason: unavailable.Reason,
		})
	}
}

func (p *designStateProjection) designStateDataFile(stored DataFileSettings) *designstate.DataFile {
	file := &designstate.DataFile{
		FileType:    stored.FileType,
		Format:      stored.Format,
		Datasource:  stored.Datasource,
		SourcePath:  stored.SourcePath,
		DatamapPath: stored.DatamapPath,
		RootPath:    stored.RootPath,
		Encoding:    stored.Encoding,
		Delimiter:   stored.Delimiter,
	}
	for _, mapping := range stored.Mappings {
		projected := designstate.DataFileMapping{
			Path: mapping.Path, Attribute: mapping.Attribute, Layout: mapping.Layout, Begin: mapping.Begin, Length: mapping.Length,
		}
		if mapping.VariableOI != 0 {
			projected.Variable = refPointer(p.reference(designstate.ObjectTypeVariable,
				mapping.VariableOI, mapping.VariableName, "objects[].data_file.mappings[].variable.name"))
		}
		file.Mappings = append(file.Mappings, projected)
	}
	return file
}
