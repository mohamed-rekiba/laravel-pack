package pack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
)

const testConfig = `{
  "name": "Notes",
  "slug": "notes",
  "version": "1.0.0",
  "identifier": "com.example.notes",
  "icon": "./resources/images/app-icon.png"
}`

func testFiles() fstest.MapFS {
	return fstest.MapFS{
		"laravel-pack.json":             {Data: []byte(testConfig)},
		"resources/images/app-icon.png": {Data: []byte("png")},
		"public/favicon.ico":            {Data: []byte("icon")},
		"public/build/manifest.json":    {Data: []byte("{}")},
	}
}

func TestPrepareInEmbedModeWritesPublicToTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("APP_BASE_PATH", "")

	app, err := prepare(laravel.Options{}, testFiles(), false)
	if err != nil {
		t.Fatal(err)
	}

	if want, _ := filepath.EvalSymlinks(dir); evalSymlinks(t, app.DataDir) != want {
		t.Errorf("DataDir = %q, want %q", app.DataDir, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "public", "build", "manifest.json")); err != nil {
		t.Errorf("public/build/manifest.json was not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Errorf("embed mode wrote .env (err = %v)", err)
	}
}

func TestPrepareInDesktopModeEntersTheDataDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "data")
	t.Setenv("APP_BASE_PATH", dir)
	t.Setenv("APP_KEY", "")
	if err := os.Unsetenv("APP_KEY"); err != nil {
		t.Fatal(err)
	}

	app, err := prepare(laravel.Options{}, testFiles(), true)
	if err != nil {
		t.Fatal(err)
	}

	if app.DataDir != dir || os.Getenv("APP_BASE_PATH") != dir {
		t.Errorf("DataDir = %q, APP_BASE_PATH = %q, want both %q", app.DataDir, os.Getenv("APP_BASE_PATH"), dir)
	}
	if wd, _ := os.Getwd(); wd != dir {
		t.Errorf("working directory = %q, want %q", wd, dir)
	}
	if string(app.Icon) != "png" {
		t.Errorf("Icon = %q, want the embedded app icon", app.Icon)
	}
	env, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil || !strings.Contains(string(env), "APP_KEY=base64:") {
		t.Errorf(".env = %q (err = %v), want a new APP_KEY", env, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "public", "favicon.ico")); err != nil {
		t.Errorf("public/favicon.ico was not written: %v", err)
	}
}

func TestPrepareRejectsFilesWithoutAConfig(t *testing.T) {
	files := testFiles()
	delete(files, "laravel-pack.json")

	if _, err := prepare(laravel.Options{}, files, false); err == nil {
		t.Fatal("prepare returned no error without laravel-pack.json")
	}
}

func evalSymlinks(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
