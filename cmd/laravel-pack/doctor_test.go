package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeMachine makes this computer a Linux amd64 computer for one test. It
// has each command on PATH and the headers of each library, except the ones
// that missing names.
func fakeMachine(t *testing.T, missing ...string) {
	t.Helper()
	setHost(t, "linux", "amd64")
	unsetEnv(t, "CC")
	unsetEnv(t, gpgKeyEnv)
	oldLook, oldPkg := lookPath, pkgConfig
	lookPath = func(command string) (string, error) {
		if slices.Contains(missing, command) {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + command, nil
	}
	pkgConfig = func(module string) error {
		if slices.Contains(missing, module) {
			return errors.New("exit status 1")
		}
		return nil
	}
	t.Cleanup(func() { lookPath, pkgConfig = oldLook, oldPkg })
}

func TestDoctorPassesAReadyGoApp(t *testing.T) {
	ran := fakeCommands(t)
	fakeMachine(t)
	dir := buildApp(t, `, "mode": "desktop", "linux": {}`)

	code, stdout, _ := runCLI(t, dir, "doctor")
	if code != 0 {
		t.Fatalf("doctor = %d\n%s", code, stdout)
	}
	for _, want := range []string{
		"ok      go\n",
		"ok      laravel-pack.json and the app icon\n",
		"ok      npm, for assets.command\n",
		"ok      main.go calls pack.Run\n",
		"ok      a C compiler, for CGO\n",
		"ok      the gtk4 headers\n",
		"ok      the webkitgtk-6.0 headers\n",
		"ready to build",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor does not say %q:\n%s", want, stdout)
		}
	}
	if len(*ran) > 0 {
		t.Errorf("doctor ran %q", (*ran)[0].Args)
	}
}

func TestDoctorReportsEachFailureOfAGoApp(t *testing.T) {
	fakeCommands(t)
	fakeMachine(t, "npm", "cc", "webkitgtk-6.0")
	dir := buildApp(t, `, "mode": "desktop", "linux": {}`)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSource), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, _ := runCLI(t, dir, "doctor")
	if code != 1 {
		t.Errorf("doctor = %d, want 1", code)
	}
	for _, want := range []string{
		"fail    npm, for assets.command: npm is not on PATH: install it, or change assets.command in laravel-pack.json\n",
		"fail    main.go calls pack.Run: main.go does not call pack.Run: run go tool laravel-pack init\n",
		"fail    a C compiler, for CGO: cc is not on PATH: install gcc, or set CC\n",
		"ok      the gtk4 headers\n",
		"fail    the webkitgtk-6.0 headers: pkg-config does not find them: install webkitgtk6.0-devel on Fedora, or libwebkitgtk-6.0-dev on Debian and Ubuntu\n",
		"\n4 checks failed.\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor does not say %q:\n%s", want, stdout)
		}
	}
}

func TestDoctorReportsEachFailureOfARustApp(t *testing.T) {
	fakeCommands(t)
	fakeMachine(t, "gtk+-3.0")
	fakeCargo(t, &cargoDependency{Name: "laravel-pack", Req: "^0.4.1", Optional: true})
	dir := rustBuildApp(t, `, "mode": "desktop", "linux": {}`)

	code, stdout, _ := runCLI(t, dir, "doctor")
	if code != 1 {
		t.Errorf("doctor = %d, want 1", code)
	}
	for _, want := range []string{
		"ok      cargo\n",
		"ok      rustup\n",
		"ok      Cargo.toml depends on laravel-pack\n",
		"ok      src/main.rs calls laravel_pack::run\n",
		"fail    the Rust target of each platform: the Rust target x86_64-unknown-linux-gnu is not installed: run rustup target add x86_64-unknown-linux-gnu\n",
		"fail    the gtk+-3.0 headers: pkg-config does not find them: install gtk3-devel on Fedora, or libgtk-3-dev on Debian and Ubuntu\n",
		"ok      the webkit2gtk-4.1 headers\n",
		"\n2 checks failed.\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor does not say %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "C compiler") {
		t.Errorf("doctor checks a C compiler for a Rust app:\n%s", stdout)
	}
}

func TestDoctorStopsWhenTheConfigIsNotThere(t *testing.T) {
	fakeMachine(t)
	dir := newApp(t, "notes", 1024, 1024)

	code, stdout, _ := runCLI(t, dir, "doctor")
	want := "fail    laravel-pack.json and the app icon: laravel-pack.json is not there: run go tool laravel-pack init\n"
	if code != 1 || !strings.Contains(stdout, want) {
		t.Errorf("doctor = %d\n%s\nwant 1 and %q", code, stdout, want)
	}
	if strings.Contains(stdout, "main.go") {
		t.Errorf("doctor went on without a config:\n%s", stdout)
	}
}

func TestDoctorSkipsTheHeadersOfEmbedMode(t *testing.T) {
	fakeCommands(t)
	fakeMachine(t, "cc", "pkg-config")
	dir := buildApp(t, `, "linux": {}`)

	code, stdout, _ := runCLI(t, dir, "doctor")
	if code != 0 || strings.Contains(stdout, "headers") || strings.Contains(stdout, "C compiler") {
		t.Errorf("doctor = %d\n%s\nwant 0 and no check of a C compiler or headers", code, stdout)
	}
}

func TestDoctorTakesNoArguments(t *testing.T) {
	if code, _, _ := runCLI(t, t.TempDir(), "doctor", "--fix"); code != 2 {
		t.Errorf("doctor --fix = %d, want 2", code)
	}
}
