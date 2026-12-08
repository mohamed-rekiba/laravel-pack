//go:build !windows

package main

import (
	"os"
	"testing"
)

// wantPrivateFolder fails t when no mode of 0700 keeps other users out of
// dir.
func wantPrivateFolder(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the folder %s: %v, %v, want mode 0700", dir, info, err)
	}
}

// folderModesOthersCanChange is a folder that other users can write to.
func folderModesOthersCanChange() map[string]func(t *testing.T, folder string) {
	return map[string]func(t *testing.T, folder string){
		"open mode": func(t *testing.T, folder string) {
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(folder, 0o777); err != nil {
				t.Fatal(err)
			}
		},
	}
}
