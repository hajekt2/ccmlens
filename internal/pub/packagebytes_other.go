//go:build !unix

package pub

import (
	"fmt"
	"os"
)

// mapPackageFile reads a package file into the heap on the platforms without a
// read-only mapping. The bytes are the same; only the memory the read costs
// differs, and every caller sees one entry point.
func mapPackageFile(path string) ([]byte, func(), error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read package: %w", err)
	}
	return data, func() {}, nil
}
