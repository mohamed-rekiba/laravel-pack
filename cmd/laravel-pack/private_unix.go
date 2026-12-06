//go:build !windows

package main

import (
	"os"
	"syscall"
)

// private reports whether info is of a real folder that this user owns, and
// that no other user can change.
func private(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return info.IsDir() && info.Mode().Perm()&0o077 == 0 && ok && int(stat.Uid) == os.Getuid()
}
