package pack

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestWritePublicCopiesAssetsExceptTheHotFile(t *testing.T) {
	dir := t.TempDir()
	assets := fstest.MapFS{
		"favicon.ico":           {Data: []byte("icon")},
		"build/manifest.json":   {Data: []byte(`{"app.tsx":{"file":"assets/app-1.js"}}`)},
		"build/assets/app-1.js": {Data: []byte("console.log(1)")},
		"hot":                   {Data: []byte("http://localhost:5173")},
	}

	if err := writePublic(assets, dir); err != nil {
		t.Fatal(err)
	}

	for name, file := range assets {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if name == "hot" {
			if !os.IsNotExist(err) {
				t.Errorf("hot was written, want it skipped (err = %v)", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(file.Data) {
			t.Errorf("%s = %q, want %q", name, got, file.Data)
		}
	}
}

func TestWritePublicReplacesStaleFiles(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "build", "manifest.json")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writePublic(fstest.MapFS{"build/manifest.json": {Data: []byte("new")}}, dir); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(stale); string(got) != "new" {
		t.Errorf("manifest = %q, want %q", got, "new")
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "build", ".tmp-*")); len(leftovers) > 0 {
		t.Errorf("temp files left behind: %v", leftovers)
	}
}

func TestWritePublicRejectsAssetsWithoutAManifest(t *testing.T) {
	dir := t.TempDir()

	if err := writePublic(fstest.MapFS{"favicon.ico": {Data: []byte("icon")}}, dir); err == nil {
		t.Fatal("writePublic returned no error for assets without a manifest")
	}
	if _, err := os.Stat(filepath.Join(dir, "favicon.ico")); !os.IsNotExist(err) {
		t.Errorf("favicon.ico was written before the manifest check (err = %v)", err)
	}
}
