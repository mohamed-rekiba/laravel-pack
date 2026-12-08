//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// private reports whether info is of a real folder that this user owns, and
// that no other user can change.
func private(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return info.IsDir() && info.Mode().Perm()&0o077 == 0 && ok && int(stat.Uid) == os.Getuid()
}

// defaultCargoLinkFolder holds the user ID and not the user name, so the path
// is the same for each builder with the same user ID.
func defaultCargoLinkFolder() string {
	return fmt.Sprintf("/tmp/laravel-pack-%d", os.Getuid())
}
