package exstream

import (
	"context"
)

type storeContentPayloadSource struct {
	store Store
	// discoveryLimit is the owner-inventory bound a repository-wide search
	// declares. Zero uses the published object-list bound.
	discoveryLimit int
	// decodeChunkBytes is the byte bound of one decoded content chunk. Zero uses
	// contentDecodeChunkBytes.
	decodeChunkBytes int
	// decodeChunks counts the decoded chunks a walk on this source ran. Nil
	// counts nothing.
	decodeChunks *int
}

// ResolveContentFonts gives a content source the store's own font read, so a
// snapshot's runs carry the family, size, style and weight of the FONT row they
// name rather than only its OI.
func (source storeContentPayloadSource) ResolveContentFonts(ctx context.Context,
	ois []int64) (map[int64]*DecodedContentFont, error) {
	return source.store.ResolveContentFonts(ctx, ois)
}

// PrefetchContentVariables loads the variables a batch of decoded runs names,
// so that the per-run resolution below answers from the store cache.
func (source storeContentPayloadSource) PrefetchContentVariables(ctx context.Context, ois []int64) error {
	return source.store.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", ois)
}

func (source storeContentPayloadSource) ResolveContentVariable(ctx context.Context, value, mode string) (ObjectRef, error) {
	if oi := parseInt(value); oi != 0 {
		return source.store.lookupObjectRef(ctx, "variable", "E_VARIABLE", "content_text", oi)
	}
	row, err := source.store.selectNamedRow(ctx, "E_VARIABLE", value, mode)
	if err != nil {
		return ObjectRef{}, err
	}
	return ObjectRef{
		Role:           "variable",
		OI:             parseInt(row["OI"]),
		Version:        parseInt(row["VERSION"]),
		DisplayVersion: displayVersion(parseInt(row["VERSION"])),
		Name:           row["NAME"],
		Status:         parseInt(row["VERSION_STATUS"]),
		StatusLabel:    VersionStatusLabel(parseInt(row["VERSION_STATUS"])),
	}, nil
}

func (source storeContentPayloadSource) ContentScopes(ctx context.Context, application, mode string) ([]contentPayloadScope, error) {
	if application != "" {
		app, err := source.store.selectApplication(ctx, application, mode)
		if err != nil {
			return nil, err
		}
		return []contentPayloadScope{contentScope(app, mode)}, nil
	}
	apps, err := source.store.ListApplications(ctx, mode)
	if err != nil {
		return nil, err
	}
	result := make([]contentPayloadScope, 0, len(apps))
	for _, app := range apps {
		result = append(result, contentScope(app, mode))
	}
	return result, nil
}

func contentScope(app ApplicationVersion, mode string) contentPayloadScope {
	return contentPayloadScope{
		Application: ContentObjectLocation{Name: app.Name, OI: app.OI, Version: app.Version},
		Mode:        mode,
	}
}

func (source storeContentPayloadSource) VisitContentPayloads(ctx context.Context, scope contentPayloadScope, visit func(contentPayloadRow) error) error {
	return source.VisitContentPayloadBatches(ctx, scope, func(batch contentPayloadBatch) error {
		for _, row := range batch.rows {
			if err := visit(row); err != nil {
				return err
			}
		}
		return nil
	})
}

func (source storeContentPayloadSource) VisitContentPayloadBatches(ctx context.Context, scope contentPayloadScope,
	visit func(contentPayloadBatch) error) error {

	owners, err := source.contentApplicationOwners(ctx, scope)
	if err != nil {
		return err
	}
	for start := 0; start < len(owners); start += source.store.batchSize() {
		end := min(start+source.store.batchSize(), len(owners))
		batch, err := source.loadContentOwners(ctx, scope, owners[start:end])
		if err != nil {
			return err
		}
		payloadBatch := contentPayloadBatch{}
		if err := batch.visit(func(row contentPayloadRow) error {
			payloadBatch.rows = append(payloadBatch.rows, row)
			return nil
		}, func(location ContentTextLocation) error {
			payloadBatch.compositionCycles = append(payloadBatch.compositionCycles, location)
			return nil
		}); err != nil {
			return err
		}
		if err := visit(payloadBatch); err != nil {
			return err
		}
	}
	return nil
}

// contentDecodeChunkBound is how many payload bytes one decoded chunk covers on
// this source.
func (source storeContentPayloadSource) contentDecodeChunkBound() int {
	if source.decodeChunkBytes > 0 {
		return source.decodeChunkBytes
	}
	return contentDecodeChunkBytes
}
