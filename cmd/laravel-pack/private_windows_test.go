package main

import (
	"os"
	"testing"
)

// wantPrivateFolder fails t when dir is not a real folder. Build does not
// check the access list of a folder on Windows: see private.
func wantPrivateFolder(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Errorf("the folder %s: %v, %v, want a folder", dir, info, err)
	}
}

// folderModesOthersCanChange is empty: Windows has no file modes.
func folderModesOthersCanChange() map[string]func(t *testing.T, folder string) {
	return nil
}
