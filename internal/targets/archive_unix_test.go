//go:build !windows

package targets

import "testing"

// Windows has no file modes, so this holds on Linux and macOS only.
func TestReadTreeKeepsTheFileModes(t *testing.T) {
	root := t.TempDir()
	if err := WriteTree(root, archiveFiles); err != nil {
		t.Fatal(err)
	}
	files, err := ReadTree(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Mode != 0o644 || files[1].Mode != 0o755 {
		t.Errorf("ReadTree = %+v, want modes 0644 and 0755", files)
	}
}
