package database

import (
	"runtime"
	"strings"
)

// NormalizeFilePathCase applies the host filesystem's path-case policy.
func NormalizeFilePathCase(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
