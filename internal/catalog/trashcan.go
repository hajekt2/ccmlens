package catalog

// TrashcanFolderOI is the FOLDER_OI of a row in the Trashcan.
const TrashcanFolderOI int32 = 2000000001

// VERSION_STATUS 1000-1500 marks a Trashcan version: 1000 plus the prior
// status. A Trashcan version whose prior status is above 500 stores 901.
const (
	// TrashcanStatusOffset is the amount a Trashcan VERSION_STATUS adds to the
	// prior status.
	TrashcanStatusOffset int32 = 1000
	// TrashcanDeletedStatusMax is the highest VERSION_STATUS that stores the
	// offset: 1000 plus prior status 500.
	TrashcanDeletedStatusMax int32 = 1500
)
