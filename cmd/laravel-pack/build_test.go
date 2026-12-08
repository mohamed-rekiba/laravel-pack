package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
)

// fakeCommands replaces runCommand for one test. go build writes its -o file,
// and any other command builds the frontend. It returns the commands that ran.
func fakeCommands(t *testing.T) *[]*exec.Cmd {
	t.Helper()
	var ran []*exec.Cmd
	old := runCommand
	runCommand = func(cmd *exec.Cmd) error {
		ran = append(ran, cmd)
		if cmd.Args[0] == "go" {
			out := cmd.Args[slices.Index(cmd.Args, "-o")+1]
			return os.WriteFile(out, []byte("binary for "+envOf(cmd, "GOOS")+"/"+envOf(cmd, "GOARCH")), 0o755)
		}
		if cmd.Args[0] == "cargo" {
			// fakeCargo puts the target folder in the app.
			triple := cmd.Args[slices.Index(cmd.Args, "--target")+1]
			bin := cmd.Args[slices.Index(cmd.Args, "--bin")+1]
			if strings.Contains(triple, "windows") {
				bin += ".exe"
			}
			out := filepath.Join(cmd.Dir, "target", triple, "release", bin)
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			return os.WriteFile(out, []byte("binary for "+triple), 0o755)
		}
		manifest := filepath.Join(cmd.Dir, "public", "build", "manifest.json")
		if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
			return err
		}
		return os.WriteFile(manifest, []byte("{}"), 0o644)
	}
	t.Cleanup(func() { runCommand = old })
	return &ran
}

// setHost makes the CLI act as a computer with goos and arch for one test.
func setHost(t *testing.T, goos, arch string) {
	t.Helper()
	oldOS, oldArch := hostOS, hostArch
	hostOS, hostArch = goos, arch
	t.Cleanup(func() { hostOS, hostArch = oldOS, oldArch })
}

// envOf returns the last value of name in the environment of cmd, as the
// child process sees it.
func envOf(cmd *exec.Cmd, name string) string {
	value := ""
	for _, entry := range cmd.Env {
		if v, ok := strings.CutPrefix(entry, name+"="); ok {
			value = v
		}
	}
	return value
}

// goBuilds returns the go build commands that ran.
func goBuilds(ran []*exec.Cmd) []*exec.Cmd {
	var builds []*exec.Cmd
	for _, cmd := range ran {
		if cmd.Args[0] == "go" {
			builds = append(builds, cmd)
		}
	}
	return builds
}

// buildApp makes an app that calls pack.Run, with the given fields added to
// its config.
func buildApp(t *testing.T, fields string) string {
	t.Helper()
	dir := newApp(t, "notes", 1024, 1024)
	src, err := useRuntime([]byte(mainSource))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	config := `{"$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
		"name": "Notes", "slug": "notes", "version": "1.2.0", "identifier": "com.example.notes",
		"icon": "resources/images/app-icon.png"` + fields + `}`
	if err := os.WriteFile(filepath.Join(dir, "laravel-pack.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	writeAssets(t, dir)
	return dir
}

// writeAssets writes a built assets folder at public in dir, as npm run build
// would.
func writeAssets(t *testing.T, dir string) {
	t.Helper()
	for name, data := range map[string]string{"public/build/manifest.json": "{}", "public/favicon.ico": "icon"} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// archiveNames lists the file names in a tar.gz or zip archive.
func archiveNames(path string) ([]string, error) {
	var names []string
	if strings.HasSuffix(path, ".zip") {
		r, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = r.Close() }()
		for _, f := range r.File {
			names = append(names, f.Name)
		}
		return names, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		names = append(names, h.Name)
	}
}

func TestBuildShipsTheAssetsFolderNextToTheBinary(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	sourceDate(t)
	dir := buildApp(t, `, "linux": {"targets": ["binary", "tar.gz"]}, "windows": {"targets": ["exe", "zip"]}, "macos": {"targets": ["binary", "zip"]}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	dist := filepath.Join(dir, "dist")
	for _, name := range []string{
		"notes-1.2.0-linux-amd64/notes", "notes-1.2.0-linux-amd64/public/build/manifest.json", "notes-1.2.0-linux-amd64/public/favicon.ico",
		"notes-1.2.0-windows-amd64/notes.exe", "notes-1.2.0-windows-amd64/public/favicon.ico",
		"notes-1.2.0-macos-arm64/notes", "notes-1.2.0-macos-arm64/public/favicon.ico",
	} {
		if _, err := os.Stat(filepath.Join(dist, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for archive, want := range map[string]string{
		"notes-1.2.0-linux-amd64.tar.gz": "notes-1.2.0-linux-amd64/public/favicon.ico",
		"notes-1.2.0-windows-amd64.zip":  "notes-1.2.0-windows-amd64/public/favicon.ico",
		"notes-1.2.0-macos-arm64.zip":    "notes-1.2.0-macos-arm64/public/favicon.ico",
	} {
		names, err := archiveNames(filepath.Join(dist, archive))
		if err != nil || !slices.Contains(names, want) {
			t.Errorf("%s = %v, %v, want it to hold %s", archive, names, err, want)
		}
	}
	sums, err := os.ReadFile(filepath.Join(dist, "SHA256SUMS"))
	if err != nil || !strings.Contains(string(sums), "  notes-1.2.0-linux-amd64/notes\n") || !strings.Contains(string(sums), "  notes-1.2.0-windows-amd64/notes.exe\n") {
		t.Errorf("SHA256SUMS = %s, %v, want the binary in each folder", sums, err)
	}
}

func TestBuildReplacesABinaryOfAnEarlierBuildWithTheFolder(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "assets": {"embed": true}`)
	if code, _, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("first build = %d: %s", code, stderr)
	}

	path := filepath.Join(dir, config.File)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Replace(raw, []byte(`"embed": true`), []byte(`"embed": false`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("second build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	sums, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "  notes-1.2.0-linux-amd64/notes\n"; !strings.Contains(string(sums), want) || strings.Contains(string(sums), "  notes-1.2.0-linux-amd64\n") {
		t.Errorf("SHA256SUMS = %q, want the binary in the folder, and no line for the folder", sums)
	}
}

func TestBuildMakesEachBinaryTarget(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "assets": {"embed": true}, "linux": {"arch": ["amd64", "arm64"]}, "windows": {}, "macos": {}`)

	code, stdout, stderr := runCLI(t, dir, "build")
	if code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	if strings.Join((*ran)[0].Args, " ") != "npm run build" {
		t.Errorf("first command = %q, want npm run build", (*ran)[0].Args)
	}
	want := []string{"notes-1.2.0-linux-amd64", "notes-1.2.0-linux-arm64", "notes-1.2.0-macos-arm64", "notes-1.2.0-windows-amd64.exe"}
	sums, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, name := range want {
		data, err := os.ReadFile(filepath.Join(dir, "dist", name))
		if err != nil {
			t.Fatalf("target %s: %v", name, err)
		}
		lines = append(lines, fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name))
	}
	if string(sums) != strings.Join(lines, "") {
		t.Errorf("SHA256SUMS = %q, want %q", sums, strings.Join(lines, ""))
	}
	if _, err := os.Stat(filepath.Join(dir, generate.File)); err != nil {
		t.Errorf("the generated file: %v", err)
	}

	for _, cmd := range goBuilds(*ran) {
		args := strings.Join(cmd.Args, " ")
		for _, flag := range []string{"build -trimpath", "-tags laravelpack -ldflags -s -w -buildid= -B none -o"} {
			if !strings.Contains(args, flag) {
				t.Errorf("go build args = %q, want %q", args, flag)
			}
		}
		if envOf(cmd, "CGO_ENABLED") != "0" {
			t.Errorf("CGO_ENABLED = %q for %s, want 0 in a server", envOf(cmd, "CGO_ENABLED"), envOf(cmd, "GOOS"))
		}
	}
}

func TestBuildSetsTheFlagsOfDesktopMode(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "window": {}, "linux": {}, "windows": {}, "macos": {"targets": ["binary"]}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	for _, cmd := range goBuilds(*ran) {
		args := strings.Join(cmd.Args, " ")
		if !strings.Contains(args, "-tags laravelpack,production") {
			t.Errorf("%s args = %q, want the production tag of Wails", envOf(cmd, "GOOS"), args)
		}
		switch envOf(cmd, "GOOS") {
		case "linux":
			if envOf(cmd, "CGO_ENABLED") != "1" || !strings.Contains(envOf(cmd, "CGO_CFLAGS"), "-Wno-deprecated-declarations") {
				t.Errorf("linux env: CGO_ENABLED=%q CGO_CFLAGS=%q, want CGO on and the X11 warnings off", envOf(cmd, "CGO_ENABLED"), envOf(cmd, "CGO_CFLAGS"))
			}
		case "windows":
			if !strings.Contains(args, "-H=windowsgui") {
				t.Errorf("windows args = %q, want -H=windowsgui", args)
			}
		case "darwin":
			if !strings.Contains(args, "-tags laravelpack,production,purego") || envOf(cmd, "CGO_ENABLED") != "0" {
				t.Errorf("darwin args = %q, CGO_ENABLED=%q, want the purego tag and CGO off", args, envOf(cmd, "CGO_ENABLED"))
			}
		}
	}
	if len(goBuilds(*ran)) != 3 {
		t.Errorf("go build ran %d times, want 3", len(goBuilds(*ran)))
	}
}

// sourceDate makes the archives and the packages of one test use a fixed time.
func sourceDate(t *testing.T) {
	t.Helper()
	t.Setenv("SOURCE_DATE_EPOCH", "1767312000")
}

func TestBuildMakesTheArchivesAndThePackages(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	sourceDate(t)
	dir := buildApp(t, `, "assets": {"embed": true}, "publisher": "Example <dev@example.com>",
		"linux": {"targets": ["binary", "tar.gz", "deb", "rpm"]},
		"windows": {"targets": ["exe", "zip"]},
		"macos": {"targets": ["zip"]}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	sums, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"notes-1.2.0-1.x86_64.rpm",
		"notes-1.2.0-linux-amd64",
		"notes-1.2.0-linux-amd64.tar.gz",
		"notes-1.2.0-macos-arm64.zip",
		"notes-1.2.0-windows-amd64.exe",
		"notes-1.2.0-windows-amd64.zip",
		"notes_1.2.0_amd64.deb",
	}
	var names []string
	for line := range strings.Lines(string(sums)) {
		names = append(names, strings.Fields(line)[1])
	}
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("SHA256SUMS names = %q, want %q", names, want)
	}
	for _, name := range want {
		if _, err := os.Stat(filepath.Join(dir, "dist", name)); err != nil {
			t.Errorf("target %s: %v", name, err)
		}
	}
}

func TestBuildMakesTheSameBytesTwice(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	sourceDate(t)
	dir := buildApp(t, `, "window": {}, "publisher": "Example <dev@example.com>",
		"linux": {"targets": ["tar.gz", "deb", "rpm"]},
		"windows": {"targets": ["zip"]},
		"macos": {"targets": ["app", "zip"]}`)

	var sums [2][]byte
	for i := range sums {
		if code, _, stderr := runCLI(t, dir, "build"); code != 0 {
			t.Fatalf("build %d = %d: %s", i, code, stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
		if err != nil {
			t.Fatal(err)
		}
		sums[i] = data
	}
	if !bytes.Equal(sums[0], sums[1]) {
		t.Errorf("two builds differ:\n%s\n%s", sums[0], sums[1])
	}
}

// setHome makes dir the home folder of one test. os.UserHomeDir reads HOME,
// and USERPROFILE on Windows.
func setHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

func TestBuildStopsWhenAGoBinaryHoldsTheHomeFolder(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	home := filepath.Join(t.TempDir(), "home", "someone")
	setHome(t, home)
	dir := buildApp(t, "")
	old := runCommand
	runCommand = func(cmd *exec.Cmd) error {
		if err := old(cmd); err != nil || cmd.Args[0] != "go" {
			return err
		}
		out := cmd.Args[slices.Index(cmd.Args, "-o")+1]
		return os.WriteFile(out, []byte("dep\t=> "+home+"/src/runtime\n"), 0o755)
	}
	t.Cleanup(func() { runCommand = old })

	code, _, stderr := runCLI(t, dir, "build")
	if code != 1 || !strings.Contains(stderr, home+"/src/runtime") {
		t.Errorf("build = %d, %s\nwant 1 and the path that the binary holds", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "dist", "notes-1.2.0-linux-amd64")); err == nil {
		t.Error("build wrote the binary target that holds the home folder")
	}
}

func TestBuildLinksTheWindowsResourcesAndThenRemovesThem(t *testing.T) {
	fakeCommands(t)
	fake := runCommand
	var seen []string
	runCommand = func(cmd *exec.Cmd) error {
		if cmd.Args[0] == "go" {
			found, _ := filepath.Glob(filepath.Join(cmd.Dir, "*.syso"))
			for _, f := range found {
				seen = append(seen, envOf(cmd, "GOOS")+" "+filepath.Base(f))
			}
		}
		return fake(cmd)
	}
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "linux": {}, "windows": {"arch": ["amd64", "arm64"]}`)

	if code, _, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d: %s", code, stderr)
	}
	want := "windows laravelpack_windows_amd64.syso,windows laravelpack_windows_arm64.syso"
	if strings.Join(seen, ",") != want {
		t.Errorf("go build saw %q, want %q", seen, want)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.syso")); len(left) > 0 {
		t.Errorf("after the build, %q is there", left)
	}
}

func TestBuildRunsTheSignCommands(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	sourceDate(t)
	dir := buildApp(t, `, "window": {},
		"windows": {"targets": ["exe", "zip"], "sign": ["signtool", "sign", "{file}"]},
		"macos": {"targets": ["app", "zip"], "sign": ["sign-mac", "--app={file}"]}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var signed []string
	for _, cmd := range *ran {
		switch cmd.Args[0] {
		case "signtool":
			signed = append(signed, "signtool "+filepath.Base(cmd.Args[2]))
		case "sign-mac":
			signed = append(signed, "sign-mac "+filepath.Base(strings.TrimPrefix(cmd.Args[1], "--app=")))
		}
	}
	want := "signtool notes-1.2.0-windows-amd64.exe,sign-mac Notes-1.2.0-macos-arm64.app"
	if strings.Join(signed, ",") != want {
		t.Errorf("signed %q, want %q", signed, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "dist", "Notes-1.2.0-macos-arm64.app", "Contents", "Info.plist")); err != nil {
		t.Errorf("the app bundle: %v", err)
	}
	sums, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sums), ".app\n") || !strings.Contains(string(sums), "notes-1.2.0-macos-arm64.zip") {
		t.Errorf("SHA256SUMS = %q, want the zip and no line for the app bundle folder", sums)
	}
}

func TestBuildStopsWhenTheGPGKeyIsNotThere(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	t.Setenv("LARAVEL_PACK_GPG_KEY", filepath.Join(t.TempDir(), "missing.asc"))
	dir := buildApp(t, `, "publisher": "Example <dev@example.com>", "linux": {"targets": ["deb"]}`)

	code, _, stderr := runCLI(t, dir, "build")
	if code != 1 || !strings.Contains(stderr, "LARAVEL_PACK_GPG_KEY") {
		t.Errorf("build = %d, stderr = %q, want 1 and the key setting named", code, stderr)
	}
}

func TestBuildBuildsThisComputerWhenTheConfigNamesNoPlatform(t *testing.T) {
	fakeCommands(t)
	setHost(t, "windows", "arm64")
	dir := buildApp(t, `, "assets": {"embed": true}`)

	if code, stdout, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "dist", "notes-1.2.0-windows-arm64.exe")); err != nil {
		t.Error(err)
	}
}

func TestBuildBuildsOnlyThePlatformOfTheFlag(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "assets": {"embed": true}, "linux": {}, "windows": {}`)
	if err := os.Remove(filepath.Join(dir, "public", "build", "manifest.json")); err != nil {
		t.Fatal(err)
	}

	if code, _, stderr := runCLI(t, dir, "build", "--platform", "windows", "--skip-assets"); code != 1 {
		t.Fatalf("build without a frontend build = %d, want 1: %s", code, stderr)
	} else if !strings.Contains(stderr, filepath.FromSlash("public/build/manifest.json")+" is not there") {
		t.Errorf("stderr = %q, want the missing manifest named", stderr)
	}

	if code, _, stderr := runCLI(t, dir, "build"); code != 0 {
		t.Fatalf("build = %d, want 0: %s", code, stderr)
	}
	*ran = nil
	code, _, stderr := runCLI(t, dir, "build", "--platform", "windows")
	if code != 0 {
		t.Fatalf("build --platform windows = %d, want 0: %s", code, stderr)
	}
	if builds := goBuilds(*ran); len(builds) != 1 || envOf(builds[0], "GOOS") != "windows" {
		t.Errorf("go build ran for %d platforms, want windows only", len(builds))
	}
	sums, err := os.ReadFile(filepath.Join(dir, "dist", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes-1.2.0-linux-amd64", "notes-1.2.0-windows-amd64.exe"} {
		if !strings.Contains(string(sums), "  "+name+"\n") {
			t.Errorf("SHA256SUMS = %q, want a line for %s", sums, name)
		}
	}
}

func TestBuildStopsBeforeItBuildsAnything(t *testing.T) {
	for _, test := range []struct {
		name, fields, host, args, want string
		before                         func(dir string) error
	}{
		{
			name:   "desktop Linux on macOS",
			fields: `, "window": {}, "linux": {}`, host: "darwin",
			want: "a desktop app builds for Linux only on Linux",
		},
		{
			name:   "desktop Linux for another architecture",
			fields: `, "window": {}, "linux": {"arch": ["arm64"]}`, host: "linux",
			want: "linux.arch: arm64 needs a C compiler for arm64 in CC",
		},
		{
			name: "a platform the config does not name", fields: `, "linux": {}`, host: "linux",
			args: "--platform macos", want: `names no macos platform`,
		},
		{
			name: "an unknown platform", fields: "", host: "linux",
			args: "--platform bsd", want: `--platform is linux, windows, or macos, not "bsd"`,
		},
		{
			name: "the Vite dev server runs", fields: "", host: "linux",
			want: "public/hot is there, so the Vite dev server runs",
			before: func(dir string) error {
				if err := os.MkdirAll(filepath.Join(dir, "public"), 0o755); err != nil {
					return err
				}
				return os.WriteFile(filepath.Join(dir, "public", "hot"), []byte("http://localhost:5173"), 0o644)
			},
		},
		{
			name: "the Vite dev server runs, with --skip-assets", fields: "", host: "linux",
			args: "--skip-assets", want: "public/hot is there",
			before: func(dir string) error {
				if err := os.MkdirAll(filepath.Join(dir, "public", "build"), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(dir, "public", "build", "manifest.json"), []byte("{}"), 0o644); err != nil {
					return err
				}
				return os.WriteFile(filepath.Join(dir, "public", "hot"), []byte("http://localhost:5173"), 0o644)
			},
		},
		{
			name: "the app has its own .syso file", fields: `, "windows": {}`, host: "linux",
			want: "rsrc_windows_amd64.syso: the CLI writes the Windows resources itself",
			before: func(dir string) error {
				return os.WriteFile(filepath.Join(dir, "rsrc_windows_amd64.syso"), []byte("coff"), 0o644)
			},
		},
		{
			name: "main.go calls laravel.Run", fields: "", host: "linux",
			want: "main.go does not call pack.Run: run go tool laravel-pack init",
			before: func(dir string) error {
				return os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSource), 0o644)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ran := fakeCommands(t)
			setHost(t, test.host, "amd64")
			t.Setenv("CC", "")
			dir := buildApp(t, test.fields)
			if test.before != nil {
				if err := test.before(dir); err != nil {
					t.Fatal(err)
				}
			}

			code, _, stderr := runCLI(t, dir, append([]string{"build"}, strings.Fields(test.args)...)...)
			if code != 1 || !strings.Contains(stderr, test.want) {
				t.Errorf("build = %d, stderr = %q, want 1 and %q", code, stderr, test.want)
			}
			if len(*ran) > 0 {
				t.Errorf("%d commands ran, want none", len(*ran))
			}
		})
	}
}

func TestThePackagedDesktopEntryOpensTheDeepLink(t *testing.T) {
	pk := &packer{cfg: config.Config{Identifier: "dev.example.notes", Name: "Notes", Slug: "notes", Linux: &config.Linux{}, DeepLink: &config.DeepLink{Scheme: "notes"}}}
	entry := string(pk.desktopEntry())
	if !strings.Contains(entry, "MimeType=x-scheme-handler/notes;") || !strings.Contains(entry, "%u") {
		t.Errorf("entry = %s, want the notes scheme in MimeType and %%u in Exec", entry)
	}
}
