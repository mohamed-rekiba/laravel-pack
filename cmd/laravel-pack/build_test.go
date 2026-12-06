package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	return dir
}

func TestBuildMakesEachBinaryTarget(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "linux": {"arch": ["amd64", "arm64"]}, "windows": {}, "macos": {}`)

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
			t.Errorf("CGO_ENABLED = %q for %s, want 0 in embed mode", envOf(cmd, "CGO_ENABLED"), envOf(cmd, "GOOS"))
		}
	}
}

func TestBuildSetsTheFlagsOfDesktopMode(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "mode": "desktop", "linux": {}, "windows": {}, "macos": {"targets": ["binary"]}`)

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

func TestBuildWarnsAboutTargetsItDoesNotBuildYet(t *testing.T) {
	fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, `, "linux": {"targets": ["binary", "tar.gz"]}`)

	code, _, stderr := runCLI(t, dir, "build")
	if code != 0 {
		t.Fatalf("build = %d, want 0: %s", code, stderr)
	}
	if !strings.Contains(stderr, `linux.targets: this version of the CLI does not build "tar.gz" yet`) {
		t.Errorf("stderr = %q, want a warning about tar.gz", stderr)
	}
}

func TestBuildBuildsThisComputerWhenTheConfigNamesNoPlatform(t *testing.T) {
	fakeCommands(t)
	setHost(t, "windows", "arm64")
	dir := buildApp(t, "")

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
	dir := buildApp(t, `, "linux": {}, "windows": {}`)

	if code, _, stderr := runCLI(t, dir, "build", "--platform", "windows", "--skip-assets"); code != 1 {
		t.Fatalf("build without a frontend build = %d, want 1: %s", code, stderr)
	} else if !strings.Contains(stderr, "public/build/manifest.json is not there") {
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
			fields: `, "mode": "desktop", "linux": {}`, host: "darwin",
			want: "desktop mode builds for Linux only on Linux",
		},
		{
			name:   "desktop Linux for another architecture",
			fields: `, "mode": "desktop", "linux": {"arch": ["arm64"]}`, host: "linux",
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

func TestBuildSendsAnAppOnTheOldModulePathToInit(t *testing.T) {
	ran := fakeCommands(t)
	setHost(t, "linux", "amd64")
	dir := buildApp(t, "")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(oldMainSource), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runCLI(t, dir, "build")
	want := "main.go imports github.com/mohamed-rekiba/laravel-pack-go, the module path before 0.3.0: run go tool laravel-pack init"
	if code != 1 || !strings.Contains(stderr, want) {
		t.Errorf("build = %d, stderr = %q, want 1 and %q", code, stderr, want)
	}
	if len(*ran) > 0 {
		t.Errorf("%d commands ran, want none", len(*ran))
	}
}
