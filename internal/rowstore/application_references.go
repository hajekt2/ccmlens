package rowstore

// ApplicationReferenceRead selects one application's exact declaration set.
// Pairs selects only the narrow E_VARIABLE target projection. No read implies a
// complete stored row or reselects an owner's current version, and none reads a
// relation backwards: a column that references another table is walked
// backwards by the generic relation reader of the kind it names.
type ApplicationReferenceRead struct {
	Table       string
	OI, Version int64
	Graph       bool
	Pairs       [][2]int64
}
