package rowstore

import "context"

// PaperLanguageReader retains physical scalar spelling and unknown columns for
// read projections, never complete stored rows. Description selection is strict
// when requested; locale name lookup is deliberately latest-only.
type PaperLanguageReader interface {
	ReadPaperLanguageDescription(context.Context, string, string, any, bool) (PhysicalRow, uint64, error)
	ReadLocaleName(context.Context, string, int64) (PhysicalRow, uint64, error)
	ReadPaperLanguageUses(context.Context, PaperLanguageUsesRequest) ([]PhysicalRow, uint64, error)
}

// PaperLanguageUsesRequest retains exact polymorphic owner versions. Approval
// is applied in the statement before Limit cuts, so a bound can never hide a
// row the mode admits while showing one it rejects. Missing and NULL owners
// stay visible. Limit caps the returned rows and zero returns every row; a
// caller that publishes a bounded list asks for one row more than it publishes.
type PaperLanguageUsesRequest struct {
	Column                         string
	ReferenceOI                    int64
	Frames, HasPaperType, Approved bool
	RequiredScalars                bool
	OwnerTables                    map[string]string
	Limit                          int
}
