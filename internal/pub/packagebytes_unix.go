//go:build unix

package pub

import (
	"fmt"
	"os"
	"syscall"
)

// mapPackageFile maps a package file read-only instead of copying it into the
// heap, and returns the release that unmaps it.
//
// A package is the largest thing a package command holds, and it is scanned in
// place: every byte of it is live memory for as long as the parse runs. The
// garbage collector sizes its next cycle against live memory, so a copy of the
// file sets a floor under peak memory for the whole run, and the decode's own
// garbage - several times the file's size - is collected in cycles that big.
// A read-only mapping keeps the same bytes out of the heap: the kernel pages
// them in as the scan reads them.
//
// The bytes are valid only while the file and the mapping are open, so the
// release closes both, and a caller keeps it until the parse that reads the
// bytes has finished. A file this platform cannot map, or one that is empty,
// falls back to a read rather than being refused.
func mapPackageFile(path string) ([]byte, func(), error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read package: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, fmt.Errorf("read package: %w", err)
	}
	read := func() ([]byte, func(), error) {
		_ = file.Close()
		return readPackageFile(path)
	}
	size := info.Size()
	if size <= 0 || size > int64(int(^uint(0)>>1)) {
		return read()
	}
	data, err := syscall.Mmap(int(file.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return read()
	}
	return data, func() {
		_ = syscall.Munmap(data)
		_ = file.Close()
	}, nil
}

// readPackageFile reads the file into the heap, for input a mapping cannot
// serve.
func readPackageFile(path string) ([]byte, func(), error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read package: %w", err)
	}
	return data, func() {}, nil
}
