//go:build !linux

package cli

import (
	"context"
	"fmt"
)

func publishPrivateCatalogRows(context.Context, string, []byte) error {
	return fmt.Errorf("private catalog row output requires anchored inode publication and owner-only permissions")
}
