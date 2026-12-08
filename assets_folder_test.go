package pack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
)

// folderFiles are the embedded files of a server that does not embed its
// assets folder, with assetsDir as assets.dir.
func folderFiles(assetsDir string) fstest.MapFS {
	return fstest.MapFS{"laravel-pack.json": {Data: []byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "assets": {"dir": "` + assetsDir + `"}}`)}}
}

// writeFolder writes an assets folder at dir, with a manifest and a file.
func writeFolder(t *testing.T, dir string) {
	t.Helper()
	for name, data := range map[string]string{"build/manifest.json": "{}", "favicon.ico": "icon"} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// useExecutable makes the binary of the app path, for one test.
func useExecutable(t *testing.T, path string) {
	t.Helper()
	old := executable
	executable = func() (string, error) { return path, nil }
	t.Cleanup(func() { executable = old })
}

func TestPrepareCopiesTheFolderNextToTheBinary(t *testing.T) {
	for _, tc := range []struct{ name, assetsDir, binary, folder string }{
		{"default", "public", "bin/notes", "bin/public"},
		{"assets.dir", "web", "bin/notes", "bin/web"},
		{"macOS app bundle", "public", "Notes.app/Contents/MacOS/notes", "Notes.app/Contents/Resources/public"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			data := filepath.Join(root, "data")
			t.Chdir(t.TempDir())
			t.Setenv("APP_BASE_PATH", data)
			t.Setenv("LARAVEL_PACK_ASSETS", "")
			useExecutable(t, filepath.Join(root, filepath.FromSlash(tc.binary)))
			writeFolder(t, filepath.Join(root, filepath.FromSlash(tc.folder)))

			if _, err := prepare(laravel.Options{}, folderFiles(tc.assetsDir), false); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(data, "public", "favicon.ico")); err != nil || string(got) != "icon" {
				t.Errorf("public/favicon.ico = %q, %v, want the file of the folder", got, err)
			}
		})
	}
}

func TestPrepareTakesTheFolderThatTheEnvironmentNames(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	t.Chdir(t.TempDir())
	t.Setenv("APP_BASE_PATH", data)
	t.Setenv("LARAVEL_PACK_ASSETS", filepath.Join(root, "shared", "assets"))
	useExecutable(t, filepath.Join(root, "bin", "notes"))
	writeFolder(t, filepath.Join(root, "shared", "assets"))

	if _, err := prepare(laravel.Options{}, folderFiles("public"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, "public", "build", "manifest.json")); err != nil {
		t.Errorf("the manifest was not copied: %v", err)
	}
}

func TestPrepareUsesTheFolderInPlaceWhenItIsTheAppsPublicFolder(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("APP_BASE_PATH", "")
	t.Setenv("LARAVEL_PACK_ASSETS", "")
	useExecutable(t, filepath.Join(root, "notes"))
	writeFolder(t, filepath.Join(root, "public"))
	before, _ := os.Stat(filepath.Join(root, "public", "favicon.ico"))

	if _, err := prepare(laravel.Options{}, folderFiles("public"), false); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(filepath.Join(root, "public", "favicon.ico")); !after.ModTime().Equal(before.ModTime()) {
		t.Error("prepare wrote the folder over itself")
	}
}

func TestPrepareStopsWhenTheFolderIsMissing(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	t.Setenv("APP_BASE_PATH", filepath.Join(root, "data"))
	t.Setenv("LARAVEL_PACK_ASSETS", "")
	useExecutable(t, filepath.Join(root, "bin", "notes"))

	_, err := prepare(laravel.Options{}, folderFiles("public"), false)
	want := filepath.Join(root, "bin", "public")
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "LARAVEL_PACK_ASSETS") {
		t.Errorf("err = %v, want one that names %s and LARAVEL_PACK_ASSETS", err, want)
	}
}

func TestARelativeFolderInTheEnvironmentIsFromTheStartFolder(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	t.Chdir(root)
	t.Setenv("APP_BASE_PATH", data)
	t.Setenv("LARAVEL_PACK_ASSETS", "shared")
	useExecutable(t, filepath.Join(root, "bin", "notes"))
	useKeychain(t, &fakeKeychain{secrets: map[string]string{}})
	writeFolder(t, filepath.Join(root, "shared"))
	files := folderFiles("public")
	files["laravel-pack.json"].Data = []byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "icon.png", "window": {}}`)
	files["icon.png"] = &fstest.MapFile{Data: []byte("png")}

	// A desktop app enters its data folder before it reads the assets.
	if _, err := prepare(laravel.Options{}, files, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, "public", "favicon.ico")); err != nil {
		t.Errorf("the folder was not copied: %v", err)
	}
}
