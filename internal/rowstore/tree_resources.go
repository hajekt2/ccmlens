package rowstore

// TreeResourceRead selects one traversal batch. It adds no visibility,
// deduplication or cap. Owners retain exact versions and polymorphic TN
// spelling. Columns is used only for scalar references; TargetColumn names a
// catalog relation column. These reads never supply complete stored rows.
type TreeResourceRead struct {
	Table, TargetColumn string
	Direction           TreeResourceDirection
	Owners              []ComponentInventoryOwner
	IDs                 []int64
	Columns             []string
}

type TreeResourceDirection uint8

const (
	TreeResourceRelation TreeResourceDirection = iota
	TreeResourceMetadata
	TreeResourceColumns
	TreeResourceReverse
	TreeResourceOwnerOI
)
