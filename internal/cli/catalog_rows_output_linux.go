package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// An unnamed inode has no source pathname to substitute or rename away with
// plaintext in it. Publication links the open inode into the anchored directory,
// atomically refusing an existing destination. Unsupported filesystems refuse.
func publishPrivateCatalogRows(ctx context.Context, path string, data []byte) (resultErr error) {
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("cannot open private catalog row directory")
	}
	defer directory.Close()
	dirInfo, err := directory.Stat()
	if err != nil || !dirInfo.IsDir() {
		return fmt.Errorf("invalid private catalog row directory")
	}
	fd, err := unix.Openat(int(directory.Fd()), ".", unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("filesystem cannot securely stage private catalog rows")
	}
	f := os.NewFile(uintptr(fd), "private-catalog-rows")
	defer f.Close()
	original, err := f.Stat()
	if err != nil || !original.Mode().IsRegular() || original.Mode().Perm() != 0o600 {
		return fmt.Errorf("cannot establish private catalog row permissions")
	}
	var inode unix.Stat_t
	if err := unix.Fstat(fd, &inode); err != nil {
		return fmt.Errorf("cannot verify private catalog row inode")
	}
	name := filepath.Base(path)
	published, complete := false, false
	defer func() {
		if complete {
			return
		}
		// Clear this same inode on failure, even if a namespace writer moved a
		// just-published link. This is logical cleanup, not physical secure erasure.
		if err := f.Truncate(0); err != nil {
			resultErr = fmt.Errorf("cannot clear failed private catalog row output: %w", resultErr)
		}
		if published {
			var entry unix.Stat_t
			if unix.Fstatat(int(directory.Fd()), name, &entry, unix.AT_SYMLINK_NOFOLLOW) == nil && entry.Dev == inode.Dev && entry.Ino == inode.Ino {
				if err := unix.Unlinkat(int(directory.Fd()), name, 0); err != nil {
					resultErr = fmt.Errorf("cannot remove failed private catalog row output: %w", resultErr)
				}
			}
		}
	}()
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("cannot write private catalog row output")
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("cannot sync private catalog row output")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	parentUnchanged := func() bool {
		current, err := os.Stat(filepath.Dir(path))
		return err == nil && os.SameFile(dirInfo, current)
	}
	if !parentUnchanged() {
		return fmt.Errorf("private catalog row directory changed")
	}
	// /proc/self/fd refers to our open inode, not a caller-writable source name.
	// AT_SYMLINK_FOLLOW follows only that descriptor link. The destination is
	// relative to the already-open directory and linkat never overwrites.
	source := fmt.Sprintf("/proc/self/fd/%d", fd)
	if err := unix.Linkat(unix.AT_FDCWD, source, int(directory.Fd()), name, unix.AT_SYMLINK_FOLLOW); err != nil {
		return fmt.Errorf("cannot publish private catalog row output without overwrite")
	}
	published = true
	if err := ctx.Err(); err != nil {
		return err
	}
	var entry unix.Stat_t
	if err := unix.Fstatat(int(directory.Fd()), name, &entry, unix.AT_SYMLINK_NOFOLLOW); err != nil || entry.Dev != inode.Dev || entry.Ino != inode.Ino || entry.Mode&unix.S_IFMT != unix.S_IFREG || entry.Mode&0o777 != 0o600 || !parentUnchanged() {
		return fmt.Errorf("private catalog row publication identity changed")
	}
	complete = true
	return nil
}
