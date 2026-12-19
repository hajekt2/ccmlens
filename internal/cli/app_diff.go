package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/exstream"
)

func repositorySnapshotSelection(ctx context.Context, store exstream.Store, application, mode string, version int64) (exstream.ApplicationSnapshot, error) {
	if version > 0 {
		// ApplicationSnapshotVersion resolves the number against the application's
		// listed histories, so the stored VERSION and its display version both
		// select this snapshot; see 'app versions'.
		return store.ApplicationSnapshotVersion(ctx, application, version)
	}
	return store.ApplicationSnapshot(ctx, application, mode)
}
