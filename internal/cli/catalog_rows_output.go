package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
)

// Private publication requires an unnamed inode and anchored directory
// operations. Other hosts refuse.
func catalogRowsDestination(path string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("private catalog row output requires anchored inode publication and owner-only permissions")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("catalog row destination must be a new regular file")
	}
	return nil
}

// Count the bytes writePayload actually serializes, including envelope, escaping,
// base64, continuation and trailing newline. The estimate is not this guarantee.
type catalogRowsBuffer struct {
	bytes.Buffer
	ctx context.Context
	max int64
}

func (b *catalogRowsBuffer) Write(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > b.max-int64(b.Len()) {
		return 0, fmt.Errorf("encoded catalog row page exceeds --max-page-bytes; reduce --limit or raise the bound")
	}
	return b.Buffer.Write(p)
}
func publishCatalogRows(ctx context.Context, out io.Writer, path string, data CatalogRowsExport, info version.Info, max int64) error {
	b := &catalogRowsBuffer{ctx: ctx, max: max}
	if err := writePayload(b, "json", KindDBRows, data, output.Table{}, info); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if path == "" {
		n, err := out.Write(b.Bytes())
		if err == nil && n != b.Len() {
			return io.ErrShortWrite
		}
		return err
	}
	if err := catalogRowsDestination(path); err != nil {
		return err
	}
	return publishPrivateCatalogRows(ctx, path, b.Bytes())
}
