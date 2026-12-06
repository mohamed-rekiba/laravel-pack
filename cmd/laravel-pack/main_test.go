package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// setVersion makes the CLI report version for one test.
func setVersion(t *testing.T, version string) {
	t.Helper()
	old := moduleVersion
	moduleVersion = func() string { return version }
	t.Cleanup(func() { moduleVersion = old })
}

// mainSource is the main.go of a new Laravel for Go app.
const mainSource = `package main

import (
	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options())
}
`

// TestMain keeps go mod tidy off the network in every test.
func TestMain(m *testing.M) {
	tidy = func(string, io.Writer, io.Writer) error { return nil }
	os.Exit(m.Run())
}

// newApp makes an app folder with the given name, holding main.go and an app
// icon of the given size. A size of 0 means no icon.
func newApp(t *testing.T, name string, width, height int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if width == 0 {
		return dir
	}
	icon := filepath.Join(dir, "resources", "images", "app-icon.png")
	if err := os.MkdirAll(filepath.Dir(icon), 0o755); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(icon, data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runCLI(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, dir, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestInitPinsTheSchemaOfTheCLI(t *testing.T) {
	setVersion(t, "v0.3.0")
	dir := newApp(t, "Notes App", 512, 512)

	if code, _, stderr := runCLI(t, dir, "init", "--mode", "desktop"); code != 0 {
		t.Fatalf("init exit = %d, stderr = %s", code, stderr)
	}

	raw, err := os.ReadFile(filepath.Join(dir, config.File))
	if err != nil {
		t.Fatal(err)
	}
	var got starter
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := starter{
		Schema:     config.SchemaURL("v0.3.0"),
		Name:       "Notes App",
		Slug:       "notes-app",
		Version:    "0.1.0",
		Identifier: "com.example.notes-app",
		Icon:       "resources/images/app-icon.png",
		Mode:       config.Desktop,
	}
	if got != want {
		t.Errorf("config = %+v, want %+v", got, want)
	}
	if !strings.Contains(got.Schema, "/download/v0.3.0/") {
		t.Errorf("$schema = %s, want the schema of v0.3.0", got.Schema)
	}

	if code, _, stderr := runCLI(t, dir, "check"); code != 0 || stderr != "" {
		t.Errorf("check after init: exit = %d, stderr = %s, want 0 and no warning", code, stderr)
	}
}

func TestInitUsesTheLatestSchemaForABuildFromSource(t *testing.T) {
	setVersion(t, "")
	dir := newApp(t, "notes", 512, 512)

	if code, _, stderr := runCLI(t, dir, "init"); code != 0 {
		t.Fatalf("init exit = %d, stderr = %s", code, stderr)
	}

	raw, err := os.ReadFile(filepath.Join(dir, config.File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "/releases/latest/download/laravel-pack.schema.json") {
		t.Errorf("config = %s, want the schema of the latest release", raw)
	}
}

func TestInitStopsOnAConfigThatIsNotValid(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	path := filepath.Join(dir, config.File)
	if err := os.WriteFile(path, []byte(`{"name": "Mine"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runCLI(t, dir, "init")

	if code != 1 || !strings.Contains(stderr, "slug:") {
		t.Errorf("init exit = %d, stderr = %s, want 1 and the field that is wrong", code, stderr)
	}
	if raw, _ := os.ReadFile(path); string(raw) != `{"name": "Mine"}` {
		t.Errorf("config = %s, want it unchanged", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "laravelpack_gen.go")); err == nil {
		t.Error("init wrote the generated file, want no change")
	}
}

func TestInitMakesTheAppReadyToBuild(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/node_modules"), 0o644); err != nil {
		t.Fatal(err)
	}
	tidied := 0
	old := tidy
	tidy = func(string, io.Writer, io.Writer) error { tidied++; return nil }
	t.Cleanup(func() { tidy = old })

	code, stdout, stderr := runCLI(t, dir, "init", "--mode", "desktop")

	if code != 0 {
		t.Fatalf("init exit = %d, stdout = %s, stderr = %s", code, stdout, stderr)
	}
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if main := read("main.go"); !strings.Contains(main, "pack.Run(bootstrap.Options())") || strings.Contains(main, "go.laravel.com") {
		t.Errorf("main.go = %s, want pack.Run and no import of the framework", main)
	}
	if gen := read("laravelpack_gen.go"); !strings.Contains(gen, "desktop.Enable()") {
		t.Errorf("laravelpack_gen.go = %s, want desktop mode", gen)
	}
	if ignore := read(".gitignore"); ignore != "/node_modules\n/dist\n" {
		t.Errorf(".gitignore = %q, want /dist added on its own line", ignore)
	}
	if tidied != 1 {
		t.Errorf("go mod tidy ran %d times, want once", tidied)
	}

	code, stdout, _ = runCLI(t, dir, "init")

	if code != 0 || strings.Contains(stdout, "change") || strings.Contains(stdout, "write") || tidied != 1 {
		t.Errorf("second init: exit = %d, tidy runs = %d, stdout = %s, want no change", code, tidied, stdout)
	}
}

func TestInitWritesAPlaceholderIcon(t *testing.T) {
	dir := newApp(t, "notes", 0, 0)

	if code, stdout, stderr := runCLI(t, dir, "init"); code != 0 {
		t.Fatalf("init exit = %d, stdout = %s, stderr = %s", code, stdout, stderr)
	}

	if code, _, stderr := runCLI(t, dir, "check"); code != 0 {
		t.Errorf("check exit = %d, stderr = %s, want the placeholder icon to pass", code, stderr)
	}
}

func TestInitDryRunChangesNothing(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)

	code, stdout, _ := runCLI(t, dir, "init", "--dry-run")

	if code != 0 || !strings.Contains(stdout, "change  main.go") || !strings.Contains(stdout, "Dry run") {
		t.Errorf("init --dry-run exit = %d, stdout = %s, want the planned changes", code, stdout)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("the app holds %d entries, want main.go and resources only", len(entries))
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "main.go")); string(raw) != mainSource {
		t.Errorf("main.go = %s, want it unchanged", raw)
	}
}

func TestInitListsWhatItCannotChange(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, _ := runCLI(t, dir, "init")

	if code != 1 || !strings.Contains(stdout, "Left to do") || !strings.Contains(stdout, "pack.Run(options)") {
		t.Errorf("init exit = %d, stdout = %s, want 1 and the manual step for main.go", code, stdout)
	}
}

func TestCheckWarnsWhenTheSchemaPinsAnotherRelease(t *testing.T) {
	setVersion(t, "v0.1.0")
	dir := newApp(t, "notes", 512, 512)
	if code, _, _ := runCLI(t, dir, "init"); code != 0 {
		t.Fatal("init failed")
	}

	setVersion(t, "v0.2.0")
	code, _, stderr := runCLI(t, dir, "check")

	if code != 0 {
		t.Errorf("check exit = %d, want 0: a warning does not stop a build", code)
	}
	if !strings.Contains(stderr, "schema of v0.1.0, but this CLI is v0.2.0") || !strings.Contains(stderr, config.SchemaURL("v0.2.0")) {
		t.Errorf("stderr = %s, want a warning that names both versions and the new URL", stderr)
	}
}

func TestSchemaWarnings(t *testing.T) {
	for _, tt := range []struct {
		name, schema, cli string
		warns             bool
	}{
		{"not set", "", "v0.1.0", true},
		{"the same release", config.SchemaURL("v0.1.0"), "v0.1.0", false},
		{"another release", config.SchemaURL("v0.1.0"), "v0.2.0", true},
		{"the latest release", config.SchemaURL(""), "v0.2.0", false},
		{"a build from source", config.SchemaURL("v0.1.0"), "", false},
		{"another URL", "https://example.com/schema.json", "v0.2.0", false},
		{"the old repository", "https://github.com/mohamed-rekiba/laravel-pack-go/releases/download/v0.2.0/laravel-pack.schema.json", "v0.3.0", true},
		{"the old repository, from source", "https://github.com/mohamed-rekiba/laravel-pack-go/releases/latest/download/laravel-pack.schema.json", "", true},
	} {
		if got := len(schemaWarnings(tt.schema, tt.cli)) > 0; got != tt.warns {
			t.Errorf("%s: warns = %v, want %v", tt.name, got, tt.warns)
		}
	}
}

func TestCheckRefusesAnIconThatIsNotSquare(t *testing.T) {
	dir := newApp(t, "notes", 1024, 512)
	if code, _, _ := runCLI(t, dir, "init"); code != 0 {
		t.Fatal("init failed")
	}

	code, _, stderr := runCLI(t, dir, "check")

	if code != 1 || !strings.Contains(stderr, "must be square") {
		t.Errorf("check exit = %d, stderr = %s, want 1 and must be square", code, stderr)
	}
}

func TestCheckNamesTheFieldOfAnError(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	raw := `{"name": "Notes", "slug": "Notes!", "version": "1.0.0", "identifier": "com.example.notes",
		"icon": "resources/images/app-icon.png"}`
	if err := os.WriteFile(filepath.Join(dir, config.File), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runCLI(t, dir, "check")

	if code != 1 || !strings.Contains(stderr, "slug:") {
		t.Errorf("check exit = %d, stderr = %s, want 1 and an error on slug", code, stderr)
	}
}

func TestCheckWithNoConfig(t *testing.T) {
	code, _, stderr := runCLI(t, t.TempDir(), "check")

	if code != 1 || !strings.Contains(stderr, "laravel-pack init") {
		t.Errorf("check exit = %d, stderr = %s, want 1 and a hint to run init", code, stderr)
	}
}

func TestSlugOf(t *testing.T) {
	for folder, want := range map[string]string{
		"notes":     "notes",
		"Notes App": "notes-app",
		"lv_go":     "lv-go",
		"2048":      "app-2048",
		"!!!":       "app",
	} {
		if got := slugOf(folder); got != want {
			t.Errorf("slugOf(%q) = %q, want %q", folder, got, want)
		}
	}
}

// oldMainSource is the main.go of an app that uses laravel-pack before 0.3.0,
// when the module path was github.com/mohamed-rekiba/laravel-pack-go.
const oldMainSource = `package main

import (
	pack "github.com/mohamed-rekiba/laravel-pack-go"

	"app/bootstrap"
)

func main() {
	pack.Run(bootstrap.Options())
}
`

func TestInitMovesMainToTheNewModulePath(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(oldMainSource), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, dir, "init")
	if code != 0 {
		t.Fatalf("init exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `pack "github.com/mohamed-rekiba/laravel-pack"`+"\n") || strings.Contains(string(src), "laravel-pack-go") {
		t.Errorf("main.go = %s, want the import of github.com/mohamed-rekiba/laravel-pack", src)
	}
	if !strings.Contains(stdout, "change  main.go: it imports github.com/mohamed-rekiba/laravel-pack") {
		t.Errorf("stdout = %s, want the change of main.go named", stdout)
	}
}

func TestInitMovesMainOffBothTheOldPathAndLaravelRun(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	src := strings.Replace(mainSource, "\t\"app/bootstrap\"\n", "\t\"app/bootstrap\"\n\t_ \"github.com/mohamed-rekiba/laravel-pack-go/desktop\"\n", 1)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runCLI(t, dir, "init")
	if code != 0 {
		t.Fatalf("init exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	got, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"github.com/mohamed-rekiba/laravel-pack/desktop"`, `pack "github.com/mohamed-rekiba/laravel-pack"`, "pack.Run(bootstrap.Options())"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("main.go = %s, want %s", got, want)
		}
	}
	if !strings.Contains(stdout, "change  main.go: it imports github.com/mohamed-rekiba/laravel-pack, and it calls pack.Run in place of laravel.Run") {
		t.Errorf("stdout = %s, want both changes of main.go named", stdout)
	}
}

func TestRuntimeWarnings(t *testing.T) {
	const required = "module app\n\ngo 1.27\n\nrequire (\n\tgithub.com/mohamed-rekiba/laravel-pack v0.3.0\n\tgo.laravel.com v0.2.0\n)\n"
	for _, tt := range []struct {
		name, goMod, cli string
		warns            bool
	}{
		{"the same release", required, "v0.3.0", false},
		{"another release", required, "v0.4.0", true},
		{"a build of the CLI from source", required, "", false},
		{"a pseudo-version of the CLI", required, "v0.4.1-0.20261206000000-abcdef123456", false},
		{"a single require line", "module app\n\nrequire github.com/mohamed-rekiba/laravel-pack v0.2.0\n", "v0.3.0", true},
		{"a local copy", required + "\nreplace github.com/mohamed-rekiba/laravel-pack => ../laravel-pack\n", "v0.4.0", false},
		{"no runtime library", "module app\n\nrequire go.laravel.com v0.2.0\n", "v0.4.0", false},
	} {
		got := runtimeWarnings([]byte(tt.goMod), tt.cli)
		if (len(got) > 0) != tt.warns {
			t.Errorf("%s: warnings = %q, want a warning: %v", tt.name, got, tt.warns)
		}
	}
}

func TestCheckWarnsWhenTheRuntimeLibraryIsAnotherRelease(t *testing.T) {
	setVersion(t, "v0.4.0")
	dir := newApp(t, "notes", 512, 512)
	if code, _, _ := runCLI(t, dir, "init"); code != 0 {
		t.Fatal("init failed")
	}
	goMod := "module app\n\nrequire github.com/mohamed-rekiba/laravel-pack v0.3.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runCLI(t, dir, "check")

	want := "go.mod requires github.com/mohamed-rekiba/laravel-pack v0.3.0, but this CLI is v0.4.0"
	if code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("check = %d, stderr = %s, want 0 and %q", code, stderr, want)
	}
}
