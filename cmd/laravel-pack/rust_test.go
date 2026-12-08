package main

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
)

// rustMainSource is the main.rs of a new Laravel for Rust app.
const rustMainSource = `use std::process::ExitCode;

fn main() -> ExitCode {
    app::configure().run()
}
`

// fakeCargo makes cargo metadata report the package in each app folder with
// the dependency dep, or none for nil, and rustup report the installed
// targets. It returns the arguments of each cargo add.
func fakeCargo(t *testing.T, dep *cargoDependency, installed ...string) *[][]string {
	t.Helper()
	oldMetadata, oldTargets, oldAdd, oldLink := cargoMetadata, installedTargets, cargoAdd, cargoLinkFolder
	linkFolder := filepath.Join(t.TempDir(), "laravel-pack-1000")
	cargoLinkFolder = func() string { return linkFolder }
	cargoMetadata = func(dir string) ([]byte, error) {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		deps := []cargoDependency{{Name: "laravel-rust", Req: "^0.2"}}
		if dep != nil {
			deps = append(deps, *dep)
		}
		return json.Marshal(map[string]any{
			"packages": []any{map[string]any{
				"name":          "notes",
				"manifest_path": filepath.Join(abs, "Cargo.toml"),
				"dependencies":  deps,
				"targets": []any{
					map[string]any{"name": "app", "kind": []string{"lib"}},
					map[string]any{"name": "notes", "kind": []string{"bin"}},
				},
			}},
			"target_directory": filepath.Join(abs, "target"),
		})
	}
	installedTargets = func() ([]string, error) { return installed, nil }
	var added [][]string
	cargoAdd = func(_ string, args ...string) error {
		added = append(added, args)
		return nil
	}
	t.Cleanup(func() {
		cargoMetadata, installedTargets, cargoAdd, cargoLinkFolder = oldMetadata, oldTargets, oldAdd, oldLink
	})
	return &added
}

// newRustApp makes a Rust app folder with a Cargo.toml, src/main.rs, an app
// icon, a view, and a file in public/.
func newRustApp(t *testing.T, main string) string {
	t.Helper()
	dir := newApp(t, "notes", 1024, 1024)
	if err := os.Remove(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"Cargo.toml":               "[package]\nname = \"notes\"\n",
		"src/main.rs":              main,
		"resources/views/app.html": "<html></html>",
		"public/favicon.ico":       "icon",
	} {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// rustBuildApp makes a Rust app that init has set up, with the given fields
// added to its config.
func rustBuildApp(t *testing.T, fields string) string {
	t.Helper()
	dir := newRustApp(t, rustMainSource)
	step, err := planRustMain(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := step.apply(io.Discard); err != nil {
		t.Fatal(err)
	}
	config := `{"$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
		"name": "Notes", "slug": "notes", "version": "1.2.0", "identifier": "com.example.notes",
		"icon": "resources/images/app-icon.png"` + fields + `}`
	if err := os.WriteFile(filepath.Join(dir, "laravel-pack.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// unsetEnv unsets name for one test.
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	// t.Setenv puts the old value back after the test.
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func cargoBuilds(ran []*exec.Cmd) []*exec.Cmd {
	var builds []*exec.Cmd
	for _, cmd := range ran {
		if cmd.Args[0] == "cargo" {
			builds = append(builds, cmd)
		}
	}
	return builds
}

func TestInitMakesARustAppReadyToBuild(t *testing.T) {
	setVersion(t, "v0.3.0")
	added := fakeCargo(t, nil)
	dir := newRustApp(t, rustMainSource)

	code, stdout, stderr := runCLI(t, dir, "init", "--desktop")
	if code != 0 {
		t.Fatalf("init = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	if want := [][]string{{"laravel-pack@0.3.0", "--optional"}}; !slices.EqualFunc(*added, want, slices.Equal) {
		t.Errorf("cargo add args = %q, want %q", *added, want)
	}
	main, err := os.ReadFile(filepath.Join(dir, "src", "main.rs"))
	if err != nil {
		t.Fatal(err)
	}
	wantMain := `use std::process::ExitCode;

#[cfg(feature = "laravel-pack")]
mod laravelpack_gen;

#[cfg(feature = "laravel-pack")]
fn main() -> ExitCode {
    laravel_pack::run(app::configure, laravelpack_gen::ASSETS)
}

#[cfg(not(feature = "laravel-pack"))]
fn main() -> ExitCode {
    app::configure().run()
}
`
	if string(main) != wantMain {
		t.Errorf("main.rs = %s\nwant %s", main, wantMain)
	}
	ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(ignore) != "/dist\n/src/laravelpack_gen.rs\n" {
		t.Errorf(".gitignore = %q, want the output folder and the generated file", ignore)
	}
	if _, err := os.Stat(filepath.Join(dir, generate.File)); err == nil {
		t.Error("init wrote the generated file of a Go app")
	}
	if !strings.Contains(stdout, "then run laravel-pack check") || strings.Contains(stdout, "go tool") {
		t.Errorf("stdout = %s, want the CLI command of a Rust app", stdout)
	}

	// A second run finds each change made.
	code, stdout, _ = runCLI(t, dir, "init")
	if code != 0 || strings.Contains(stdout, "change") {
		t.Errorf("second init = %d, %s, want 0 and no change", code, stdout)
	}
}

func TestInitAddsTheCrateFromGitWhenCratesIOHasNoRelease(t *testing.T) {
	setVersion(t, "v0.3.0")
	fakeCargo(t, nil)
	var added [][]string
	cargoAdd = func(_ string, args ...string) error {
		added = append(added, args)
		if args[0] == "laravel-pack@0.3.0" {
			return errors.New("exit status 101: error: the crate `laravel-pack@0.3.0` could not be found in registry index.")
		}
		return nil
	}
	dir := newRustApp(t, rustMainSource)

	code, stdout, stderr := runCLI(t, dir, "init")
	if code != 0 {
		t.Fatalf("init = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	want := [][]string{
		{"laravel-pack@0.3.0", "--optional"},
		{"laravel-pack", "--git", "https://github.com/mohamed-rekiba/laravel-pack", "--tag", "v0.3.0", "--optional"},
	}
	if !slices.EqualFunc(added, want, slices.Equal) {
		t.Errorf("cargo add args = %q, want %q", added, want)
	}
	if !strings.Contains(stdout, "--tag v0.3.0") {
		t.Errorf("stdout = %s, want the git dependency it added", stdout)
	}
}

func TestInitStopsWhenCargoAddFailsForAnotherReason(t *testing.T) {
	setVersion(t, "v0.3.0")
	fakeCargo(t, nil)
	var added [][]string
	cargoAdd = func(_ string, args ...string) error {
		added = append(added, args)
		return errors.New("exit status 101: error: failed to download from the index: network unreachable")
	}
	dir := newRustApp(t, rustMainSource)

	code, _, stderr := runCLI(t, dir, "init")
	if code != 1 || !strings.Contains(stderr, "network unreachable") {
		t.Errorf("init = %d, stderr %s, want 1 and the cargo error", code, stderr)
	}
	if len(added) != 1 {
		t.Errorf("cargo add ran %d times, want once: %q", len(added), added)
	}
}

func TestInitListsTheRustChangesItCannotMake(t *testing.T) {
	setVersion(t, "")
	added := fakeCargo(t, nil)
	dir := newRustApp(t, "fn main() {\n    start();\n}\n")

	code, stdout, _ := runCLI(t, dir, "init")
	if code != 1 {
		t.Errorf("init = %d, want 1", code)
	}
	for _, want := range []string{"cargo add laravel-pack --optional", "src/main.rs: its main is not"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %s, want %q", stdout, want)
		}
	}
	if len(*added) > 0 {
		t.Errorf("a CLI built from source ran cargo add %q", *added)
	}
}

func TestBuildBuildsARustApp(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	unsetEnv(t, "RUSTFLAGS")
	unsetEnv(t, "CARGO_ENCODED_RUSTFLAGS")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
	dir := rustBuildApp(t, `, "window": {}, "assets": {"embed": true}, "publisher": "Example <dev@example.com>", "linux": {"targets": ["binary", "rpm"]}`)

	code, stdout, stderr := runCLI(t, dir, "build")
	if code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	builds := cargoBuilds(*ran)
	if len(builds) != 1 {
		t.Fatalf("cargo builds = %d, want 1", len(builds))
	}
	abs, _ := filepath.Abs(dir)
	args := strings.Join(builds[0].Args, " ")
	for _, want := range []string{
		"cargo build --release --target x86_64-unknown-linux-gnu --bin notes --features laravel-pack,laravel-pack/desktop",
		`profile.release.strip="symbols"`,
		`target.x86_64-unknown-linux-gnu.rustflags=[`,
		`"--remap-path-prefix=` + tomlEscaped(abs) + `=/app"`,
	} {
		if !strings.Contains(args, want) {
			t.Errorf("cargo args = %s\nwant %s", args, want)
		}
	}
	binary, err := os.ReadFile(filepath.Join(dir, "dist", "notes-1.2.0-linux-amd64"))
	if err != nil || string(binary) != "binary for x86_64-unknown-linux-gnu" {
		t.Errorf("binary target = %q, %v, want the cargo binary", binary, err)
	}
	rpm, err := os.ReadFile(filepath.Join(dir, "dist", "notes-1.2.0-1.x86_64.rpm"))
	if err != nil || !strings.Contains(string(rpm), "libwebkit2gtk-4.1.so.0") {
		t.Errorf("the rpm: %v, want it to need WebKitGTK 4.1", err)
	}
	gen, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(generate.RustFile)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`("public/build/manifest.json", include_bytes!(`, `("public/favicon.ico", include_bytes!(`, `("resources/views/app.html", include_bytes!(`} {
		if !strings.Contains(string(gen), want) {
			t.Errorf("generated file = %s\nwant %s", gen, want)
		}
	}
}

func TestBuildShipsTheAssetsFolderNextToARustBinary(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	unsetEnv(t, "RUSTFLAGS")
	unsetEnv(t, "CARGO_ENCODED_RUSTFLAGS")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
	dir := rustBuildApp(t, `, "window": {}, "linux": {"targets": ["binary"]}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	folder := filepath.Join(dir, "dist", "notes-1.2.0-linux-amd64")
	binary, err := os.ReadFile(filepath.Join(folder, "notes"))
	if err != nil || string(binary) != "binary for x86_64-unknown-linux-gnu" {
		t.Errorf("binary = %q, %v, want the cargo binary in the target folder", binary, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "public", "build", "manifest.json")); err != nil {
		t.Errorf("the assets folder is not next to the binary: %v", err)
	}
	gen, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(generate.RustFile)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gen), `("public/`) || !strings.Contains(string(gen), `("resources/views/app.html", include_bytes!(`) {
		t.Errorf("generated file = %s\nwant the views, and no file of the assets folder", gen)
	}
}

// tomlEscaped is path as it shows in a TOML basic string: a backslash of a
// Windows path is doubled.
func tomlEscaped(path string) string {
	return strings.ReplaceAll(path, `\`, `\\`)
}

// fakeHomes gives one test its own home folder and cargo home. It returns
// the cargo home, and the link to it that build makes. Call it after
// fakeCargo, which sets the folder of the link.
func fakeHomes(t *testing.T) (cargoHome, link string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home", "someone"))
	cargoHome = filepath.Join(root, "home", "someone", ".cargo")
	if err := os.MkdirAll(cargoHome, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CARGO_HOME", cargoHome)
	return cargoHome, filepath.Join(cargoLinkFolder(), "cargo")
}

func TestBuildRunsCargoWithACargoHomeOutsideTheHomeFolder(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	unsetEnv(t, "RUSTFLAGS")
	unsetEnv(t, "CARGO_ENCODED_RUSTFLAGS")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
	cargoHome, link := fakeHomes(t)
	dir := rustBuildApp(t, "")

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	cmd := cargoBuilds(*ran)[0]
	if got := envOf(cmd, "CARGO_HOME"); got != link {
		t.Errorf("CARGO_HOME = %q, want the link %q", got, link)
	}
	if target, err := os.Readlink(link); err != nil || target != cargoHome {
		t.Errorf("the link points to %q, %v, want %q", target, err, cargoHome)
	}
	wantPrivateFolder(t, filepath.Dir(link))
	if args := strings.Join(cmd.Args, " "); !strings.Contains(args, `"--remap-path-prefix=`+tomlEscaped(link)+`=/cargo"`) {
		t.Errorf("cargo args = %s\nwant the remap of the link to /cargo", args)
	}

	// A second build uses the same link.
	if code, _, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Errorf("second build = %d, %s, want 0", code, stderr)
	}
}

func TestBuildRefusesAFolderForTheCargoHomeLinkThatOthersCanChange(t *testing.T) {
	cases := map[string]func(t *testing.T, folder string){
		"symlink": func(t *testing.T, folder string) {
			if err := os.MkdirAll(filepath.Dir(folder), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), folder); err != nil {
				t.Fatal(err)
			}
		},
	}
	maps.Copy(cases, folderModesOthersCanChange())
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			ran := fakeCommands(t)
			setHost(t, "linux", "amd64")
			fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
			_, link := fakeHomes(t)
			prepare(t, filepath.Dir(link))
			dir := rustBuildApp(t, "")

			code, _, stderr := runCLI(t, dir, "build")
			if code != 1 || !strings.Contains(stderr, filepath.Dir(link)) {
				t.Errorf("build = %d, %s\nwant 1 and the folder of the link", code, stderr)
			}
			if len(cargoBuilds(*ran)) > 0 {
				t.Error("build ran cargo with a cargo home that others can change")
			}
		})
	}
}

func TestBuildStopsWhenARustBinaryHoldsTheHomeFolder(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
	fakeHomes(t)
	home := os.Getenv("HOME")
	dir := rustBuildApp(t, "")
	old := runCommand
	runCommand = func(cmd *exec.Cmd) error {
		if err := old(cmd); err != nil || cmd.Args[0] != "cargo" {
			return err
		}
		out := filepath.Join(cmd.Dir, "target", "x86_64-unknown-linux-gnu", "release", "notes")
		return os.WriteFile(out, []byte("code\x00"+home+"/src/vendor/lib.rs\x00more"), 0o755)
	}
	t.Cleanup(func() { runCommand = old })

	code, _, stderr := runCLI(t, dir, "build")
	if code != 1 || !strings.Contains(stderr, home+"/src/vendor/lib.rs") {
		t.Errorf("build = %d, %s\nwant 1 and the path that the binary holds", code, stderr)
	}
	if len(cargoBuilds(*ran)) != 1 {
		t.Errorf("cargo builds = %d, want 1", len(cargoBuilds(*ran)))
	}
	if _, err := os.Stat(filepath.Join(dir, "dist", "notes-1.2.0-linux-amd64")); err == nil {
		t.Error("build wrote the binary target that holds the home folder")
	}
}

func TestBuildAddsTheRemapToTheRustflagsOfTheEnvironment(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	t.Setenv("RUSTFLAGS", "-Ctarget-cpu=native")
	unsetEnv(t, "CARGO_ENCODED_RUSTFLAGS")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}, "x86_64-unknown-linux-gnu")
	dir := rustBuildApp(t, "")

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	cmd := cargoBuilds(*ran)[0]
	if flags := envOf(cmd, "CARGO_ENCODED_RUSTFLAGS"); !strings.HasPrefix(flags, "-Ctarget-cpu=native\x1f--remap-path-prefix=") {
		t.Errorf("CARGO_ENCODED_RUSTFLAGS = %q, want the developer's flags and then the remap", flags)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), ".rustflags=") {
		t.Errorf("cargo args = %q, want no rustflags in the config, which cargo would not read", cmd.Args)
	}
}

func TestBuildStopsARustAppBeforeItBuildsAnything(t *testing.T) {
	optional := &cargoDependency{Name: "laravel-pack", Req: "^0.3.0", Optional: true}
	for _, tc := range []struct {
		name, fields, main string
		dep                *cargoDependency
		installed          []string
		want               string
	}{
		{"no runtime", "", "", nil, []string{"x86_64-unknown-linux-gnu"}, "the app does not depend on laravel-pack in Cargo.toml"},
		{"runtime not optional", "", "", &cargoDependency{Name: "laravel-pack"}, []string{"x86_64-unknown-linux-gnu"}, "but not as optional"},
		{"main not changed", "", rustMainSource, optional, []string{"x86_64-unknown-linux-gnu"}, "src/main.rs does not call laravel_pack::run"},
		{"target not installed", "", "", optional, nil, "rustup target add x86_64-unknown-linux-gnu"},
		{"another OS", `, "windows": {}`, "", optional, []string{"x86_64-unknown-linux-gnu"}, "builds for windows only on windows"},
		{"another desktop arch", `, "window": {}, "linux": {"arch": ["arm64"]}`, "", optional, []string{"aarch64-unknown-linux-gnu"}, "builds for arm64 only on a arm64 computer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := fakeCommands(t)
			setHost(t, "linux", "amd64")
			fakeCargo(t, tc.dep, tc.installed...)
			dir := rustBuildApp(t, tc.fields)
			if tc.main != "" {
				if err := os.WriteFile(filepath.Join(dir, "src", "main.rs"), []byte(tc.main), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			code, _, stderr := runCLI(t, dir, "build")
			if code != 1 || !strings.Contains(stderr, tc.want) {
				t.Errorf("build = %d, %s\nwant 1 and %q", code, stderr, tc.want)
			}
			if len(*ran) > 0 {
				t.Errorf("build ran %q before it stopped", (*ran)[0].Args)
			}
		})
	}
}

func TestRustRuntimeWarnings(t *testing.T) {
	for _, tc := range []struct {
		name    string
		dep     *cargoDependency
		version string
		warns   bool
	}{
		{"same release", &cargoDependency{Req: "^0.3.0"}, "v0.3.0", false},
		{"exact release", &cargoDependency{Req: "=0.3.0"}, "v0.3.0", false},
		{"other release", &cargoDependency{Req: "^0.2.0"}, "v0.3.0", true},
		{"local copy", &cargoDependency{Req: "*", Path: "/src/laravel-pack/rust"}, "v0.3.0", false},
		{"git tag of the release", &cargoDependency{Req: "*", Source: "git+https://github.com/mohamed-rekiba/laravel-pack?tag=v0.3.0"}, "v0.3.0", false},
		{"git tag of another release", &cargoDependency{Req: "*", Source: "git+https://github.com/mohamed-rekiba/laravel-pack?tag=v0.2.0"}, "v0.3.0", true},
		{"git branch", &cargoDependency{Req: "*", Source: "git+https://github.com/mohamed-rekiba/laravel-pack?branch=main"}, "v0.3.0", true},
		{"CLI from source", &cargoDependency{Req: "^0.2.0"}, "", false},
		{"no runtime", nil, "v0.3.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			warnings := rustRuntimeWarnings(tc.dep, tc.version)
			if (len(warnings) > 0) != tc.warns {
				t.Errorf("warnings = %q, want a warning: %v", warnings, tc.warns)
			}
		})
	}
}

func TestSetsBuildRustflags(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		toml string
		want bool
	}{
		"build table":  {"[build]\nrustc-wrapper = \"sccache\"\nrustflags = [\"-Cdebuginfo=0\"]\n", true},
		"dotted key":   {"build.rustflags = [\"-Cdebuginfo=0\"]\n", true},
		"target table": {"[build]\njobs = 4\n\n[target.x86_64-unknown-linux-gnu]\nrustflags = [\"-Clink-arg=-fuse-ld=mold\"]\n", false},
	} {
		path := filepath.Join(dir, name+".toml")
		if err := os.WriteFile(path, []byte(tc.toml), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := setsBuildRustflags(path); got != tc.want {
			t.Errorf("%s: setsBuildRustflags = %v, want %v", name, got, tc.want)
		}
	}
}

func TestTheRustFileEmbedsTheAssetsFolderOnlyWhenTheConfigSaysSo(t *testing.T) {
	dir := rustBuildApp(t, `, "window": {}`)
	if err := os.MkdirAll(filepath.Join(dir, "resources", "views"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "resources", "views", "app.html"), []byte("<html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(must(os.ReadFile(filepath.Join(dir, config.File))))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRustSource(dir, cfg); err != nil {
		t.Fatal(err)
	}
	gen := string(must(os.ReadFile(filepath.Join(dir, filepath.FromSlash(generate.RustFile)))))
	if strings.Contains(gen, `"public/`) || !strings.Contains(gen, `("resources/views/app.html", include_bytes!(`) {
		t.Errorf("generated file = %s\nwant the views, and no file of public/", gen)
	}
}

// must returns v, or panics on err. For test setup only.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
