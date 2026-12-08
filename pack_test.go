package pack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

const testConfig = `{
  "name": "Notes",
  "slug": "notes",
  "version": "1.0.0",
  "identifier": "com.example.notes",
  "icon": "./resources/images/app-icon.png",
  "assets": {"embed": true}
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
		t.Errorf("a server wrote .env (err = %v)", err)
	}
	assertStorage(t, dir)
}

// assertStorage checks that dir holds the storage folders, because the
// framework writes into them and does not make them.
func assertStorage(t *testing.T, dir string) {
	t.Helper()
	for _, folder := range []string{"storage/app", "storage/logs"} {
		if info, err := os.Stat(filepath.Join(dir, folder)); err != nil || !info.IsDir() {
			t.Errorf("%s is not a folder: %v", folder, err)
		}
	}
}

func TestPrepareInDesktopModeEntersTheDataDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "data")
	t.Setenv("APP_BASE_PATH", dir)
	k := &fakeKeychain{secrets: map[string]string{}}
	useKeychain(t, k)

	app, err := prepare(laravel.Options{}, testFiles(), true)
	if err != nil {
		t.Fatal(err)
	}

	if app.DataDir != dir || os.Getenv("APP_BASE_PATH") != dir {
		t.Errorf("DataDir = %q, APP_BASE_PATH = %q, want both %q", app.DataDir, os.Getenv("APP_BASE_PATH"), dir)
	}
	// The two paths can differ and name the same folder: /var is a link to
	// /private/var on macOS, and Windows can give a short name.
	wd, _ := os.Getwd()
	wdInfo, errWd := os.Stat(wd)
	dirInfo, errDir := os.Stat(dir)
	if errWd != nil || errDir != nil || !os.SameFile(wdInfo, dirInfo) {
		t.Errorf("working directory = %q, want %q", wd, dir)
	}
	if string(app.Icon) != "png" {
		t.Errorf("Icon = %q, want the embedded app icon", app.Icon)
	}
	if key := k.secrets["com.example.notes/APP_KEY"]; !strings.HasPrefix(key, "base64:") || os.Getenv("APP_KEY") != key {
		t.Errorf("keychain APP_KEY = %q, APP_KEY = %q, want the same new key in both", key, os.Getenv("APP_KEY"))
	}
	if _, err := os.Stat(filepath.Join(dir, "public", "favicon.ico")); err != nil {
		t.Errorf("public/favicon.ico was not written: %v", err)
	}
	assertStorage(t, dir)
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

func TestPrepareSetsTheEnvDefaultsThatNothingElseSets(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("APP_BASE_PATH", "")
	t.Setenv("LOG_LEVEL", "debug")
	for _, name := range []string{"APP_ENV", "QUEUE_CONNECTION"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("QUEUE_CONNECTION=database\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := testFiles()
	files["laravel-pack.json"] = &fstest.MapFile{Data: []byte(strings.Replace(testConfig, `"name"`,
		`"env": {"APP_ENV": "production", "LOG_LEVEL": "warning", "QUEUE_CONNECTION": "sync"}, "name"`, 1))}

	if _, err := prepare(laravel.Options{}, files, false); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"APP_ENV":   "production", // only the config sets it
		"LOG_LEVEL": "debug",      // the process environment wins
	} {
		if got := os.Getenv(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got, ok := os.LookupEnv("QUEUE_CONNECTION"); ok {
		t.Errorf("QUEUE_CONNECTION = %q in the process environment, want it left to .env", got)
	}
}

func TestTheAppOpensItsWindowForADeepLink(t *testing.T) {
	cfg := config.Config{DeepLink: &config.DeepLink{Scheme: "notes"}}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"notes"}, true},
		{[]string{"notes", "notes://auth/callback?code=1"}, true},
		{[]string{"notes", "migrate"}, false},
		{[]string{"notes", "other://x"}, false},
	} {
		if got := opensWindow(cfg, tc.args); got != tc.want {
			t.Errorf("opensWindow(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
	if opensWindow(config.Config{}, []string{"notes", "notes://x"}) {
		t.Error("an app with no deep link opened its window for a URL")
	}
}
