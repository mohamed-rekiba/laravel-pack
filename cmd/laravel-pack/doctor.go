package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// lookPath finds a command on PATH. It is a variable so that tests can set
// the commands of this computer.
var lookPath = exec.LookPath

// pkgConfig reports whether pkg-config finds the headers of module. It is a
// variable so that tests can set the libraries of this computer.
var pkgConfig = func(module string) error {
	return exec.Command("pkg-config", "--exists", module).Run()
}

// headers are the packages that install the headers of each library that a
// desktop build for Linux links: on Fedora, and on Debian and Ubuntu.
var headers = map[string][2]string{
	"gtk4":           {"gtk4-devel", "libgtk-4-dev"},
	"webkitgtk-6.0":  {"webkitgtk6.0-devel", "libwebkitgtk-6.0-dev"},
	"gtk+-3.0":       {"gtk3-devel", "libgtk-3-dev"},
	"webkit2gtk-4.1": {"webkit2gtk4.1-devel", "libwebkit2gtk-4.1-dev"},
}

// doctorCommand runs the checks that build runs before it compiles, on the
// app and on this computer, and builds nothing. It goes on after a failed
// check, so the developer sees each fix at once.
func doctorCommand(args []string, dir string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		say(stderr, "laravel-pack doctor: takes no arguments\n")
		return 2
	}
	d := &doctor{out: stdout}
	d.diagnose(dir)
	switch d.failed {
	case 0:
		say(stdout, "\nThe app and this computer are ready to build.\n")
		return 0
	case 1:
		say(stdout, "\n1 check failed.\n")
	default:
		say(stdout, "\n%d checks failed.\n", d.failed)
	}
	return 1
}

type doctor struct {
	out    io.Writer
	failed int
}

// check reports one check, with its fix when it fails, and returns whether it
// passed.
func (d *doctor) check(name string, err error) bool {
	if err != nil {
		say(d.out, "fail    %s: %v\n", name, err)
		d.failed++
		return false
	}
	say(d.out, "ok      %s\n", name)
	return true
}

func (d *doctor) diagnose(dir string) {
	rust := isRust(dir)
	tools := []string{"go"}
	if rust {
		tools = []string{"cargo", "rustup"}
	}
	for _, tool := range tools {
		// A Rust app needs cargo to read Cargo.toml.
		if !d.check(tool, toolOnPath(tool)) && tool == "cargo" {
			return
		}
	}

	cfg, warnings, err := checkApp(dir)
	for _, warning := range warnings {
		say(d.out, "warning %s\n", warning)
	}
	if !d.check(config.File+" and the app icon", err) {
		return
	}
	if len(cfg.Assets.Command) > 0 {
		tool := cfg.Assets.Command[0]
		err := toolOnPath(tool)
		if err != nil {
			err = fmt.Errorf("%w, or change assets.command in %s", err, config.File)
		}
		d.check(tool+", for assets.command", err)
	}
	d.check("the Vite dev server is off", checkDevServer(dir, cfg))
	if os.Getenv(gpgKeyEnv) != "" {
		_, err := checkGPGKey()
		d.check("the GPG key in "+gpgKeyEnv, err)
	}

	if rust {
		app, err := readRustApp(dir)
		if !d.check("Cargo.toml", err) {
			return
		}
		d.check("Cargo.toml depends on "+rustCrate, checkRustRuntime(app.runtime))
		d.check(rustMain+" calls laravel_pack::run", checkRustMain(dir))
	} else {
		d.check("main.go calls pack.Run", checkMain(dir))
		d.check("no .syso file", checkSyso(dir))
	}

	platforms, err := platformsOf(cfg, "", rust)
	if !d.check("the platforms of "+config.File, err) {
		return
	}
	if rust {
		d.check("the Rust target of each platform", checkRustTargets(platforms))
	}
	linux := slices.ContainsFunc(platforms, func(p platform) bool { return p.name == "linux" })
	if cfg.Mode != config.Desktop || !linux || hostOS != "linux" {
		return
	}
	modules := []string{"gtk4", "webkitgtk-6.0"}
	if rust {
		modules = []string{"gtk+-3.0", "webkit2gtk-4.1"}
	} else {
		d.check("a C compiler, for CGO", cCompiler())
	}
	if !d.check("pkg-config", toolOnPath("pkg-config")) {
		return
	}
	for _, module := range modules {
		d.check("the "+module+" headers", moduleHeaders(module))
	}
}

// toolOnPath stops when command is not on PATH.
func toolOnPath(command string) error {
	if _, err := lookPath(command); err != nil {
		return fmt.Errorf("%s is not on PATH: install it", command)
	}
	return nil
}

// cCompiler stops when the C compiler of CGO is not on PATH: the command in
// CC, or else cc.
func cCompiler() error {
	compiler := "cc"
	if fields := strings.Fields(os.Getenv("CC")); len(fields) > 0 {
		compiler = fields[0]
	}
	if _, err := lookPath(compiler); err != nil {
		return fmt.Errorf("%s is not on PATH: install gcc, or set CC", compiler)
	}
	return nil
}

// moduleHeaders stops when pkg-config does not find the headers of module,
// and names the packages that install them.
func moduleHeaders(module string) error {
	if err := pkgConfig(module); err != nil {
		packages, ok := headers[module]
		if !ok {
			return errors.New("pkg-config does not find them")
		}
		return fmt.Errorf("pkg-config does not find them: install %s on Fedora, or %s on Debian and Ubuntu", packages[0], packages[1])
	}
	return nil
}
