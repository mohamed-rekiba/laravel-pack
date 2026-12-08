package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/files"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
	"github.com/mohamed-rekiba/laravel-pack/internal/targets"
)

// appRuntime is the runtime library that the app links: the Go package or
// the Rust crate. A command picks it once with detect, and the code asks it
// what to do. It never tests the app's language.
type appRuntime interface {
	// name is the runtime library's name in the config package.
	name() config.Runtime
	// cliCommand is how the developer runs the CLI for the app.
	cliCommand() string
	// warnings warns when the app requires another release of the runtime
	// library than the release of the CLI.
	warnings() ([]string, error)
	// checkPlatform stops a build for p that this computer cannot make.
	checkPlatform(mode config.Mode, p platformBuild) error
	// checkBuild runs the checks of the app before a build.
	checkBuild(platforms []platformBuild) (warnings []string, err error)
	// writeSource writes the generated file of the app.
	writeSource(cfg config.Config) error
	// compile builds the binary for p and arch to out.
	compile(pk *packer, p platformBuild, arch, out string) error
	// linuxPackage adds what the runtime library needs to a .deb or a .rpm.
	linuxPackage(pkg *targets.Package)
	// linuxDesktopHeaders are the pkg-config modules of the desktop
	// libraries that a Linux build links, and whether it needs CGO.
	linuxDesktopHeaders() (modules []string, cgo bool)
	// planInit lists the changes of init for the runtime library, and the
	// files that .gitignore gets.
	planInit(cfg config.Config) (steps []step, todo, ignore []string, err error)
	// doctorTools, doctorApp, and doctorPlatforms are the checks of doctor.
	// The first two report whether doctor goes on.
	doctorTools(d *doctor) bool
	doctorApp(d *doctor) bool
	doctorPlatforms(d *doctor, platforms []platformBuild)
}

// detect returns the runtime library of the app in dir. A Rust app has a
// Cargo.toml and no go.mod. It reads no file, so a command reports a missing
// config before a broken Cargo.toml.
func detect(dir string) appRuntime {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return goRuntime{dir}
	}
	if _, err := os.Stat(filepath.Join(dir, "Cargo.toml")); err == nil {
		return &rustRuntime{dir: dir}
	}
	return goRuntime{dir}
}

type goRuntime struct{ dir string }

func (goRuntime) name() config.Runtime { return config.Go }

func (goRuntime) cliCommand() string { return "go tool laravel-pack" }

func (g goRuntime) warnings() ([]string, error) {
	goMod, err := os.ReadFile(filepath.Join(g.dir, "go.mod"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return runtimeWarnings(goMod, moduleVersion()), nil
}

func (goRuntime) checkPlatform(mode config.Mode, p platformBuild) error {
	return p.checkGo(mode, p.arch)
}

func (g goRuntime) checkBuild([]platformBuild) ([]string, error) {
	if err := checkMain(g.dir); err != nil {
		return nil, err
	}
	return nil, checkSyso(g.dir)
}

func (g goRuntime) writeSource(cfg config.Config) error {
	gen, err := generate.Source(cfg)
	if err != nil {
		return err
	}
	return files.WriteIfChanged(filepath.Join(g.dir, generate.File), gen, 0o644)
}

func (goRuntime) compile(pk *packer, p platformBuild, arch, out string) error {
	cleanup, err := p.prepareGo(pk, arch, filepath.Base(out))
	if err != nil {
		return err
	}
	defer cleanup()
	say(pk.stdout, "build   %s/%s\n", p.name(), arch)
	cmd := goBuild(pk.dir, pk.cfg, p, arch, out)
	cmd.Stdout, cmd.Stderr = pk.stdout, pk.stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("go build for %s/%s: %w", p.name(), arch, err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	if err := checkLocalPaths(data); err != nil {
		return fmt.Errorf("%s/%s: %w", p.name(), arch, err)
	}
	return nil
}

func (goRuntime) linuxPackage(*targets.Package) {}

func (goRuntime) linuxDesktopHeaders() ([]string, bool) {
	return []string{"gtk4", "webkitgtk-6.0"}, true
}

func (g goRuntime) planInit(cfg config.Config) ([]step, []string, []string, error) {
	var steps []step
	var todo []string
	mainStep, err := planMain(g.dir)
	if err != nil {
		todo = append(todo, fmt.Sprintf("main.go: %v. Call pack.Run(options) from %s in place of laravel.Run(options)", err, config.Module))
	} else {
		steps = append(steps, mainStep)
	}

	gen, err := generate.Source(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	genPath := filepath.Join(g.dir, generate.File)
	if old, err := os.ReadFile(genPath); err == nil && bytes.Equal(old, gen) {
		steps = append(steps, step{"keep", generate.File, "", nil})
	} else {
		steps = append(steps, step{"write", generate.File, "commit it with the app", func(io.Writer) error {
			return files.WriteIfChanged(genPath, gen, 0o644)
		}})
	}
	return steps, todo, nil, nil
}

func (goRuntime) doctorTools(d *doctor) bool {
	d.check("go", toolOnPath("go"))
	return true
}

func (g goRuntime) doctorApp(d *doctor) bool {
	d.check("main.go calls pack.Run", checkMain(g.dir))
	d.check("no .syso file", checkSyso(g.dir))
	return true
}

func (goRuntime) doctorPlatforms(*doctor, []platformBuild) {}

// rustRuntime reads the app's package with cargo once, when a check first
// needs it.
type rustRuntime struct {
	dir  string
	app  *rustApp
	read error
}

func (r *rustRuntime) rustApp() (rustApp, error) {
	if r.app == nil && r.read == nil {
		app, err := readRustApp(r.dir)
		r.app, r.read = &app, err
	}
	if r.read != nil {
		return rustApp{}, r.read
	}
	return *r.app, nil
}

func (*rustRuntime) name() config.Runtime { return config.Rust }

// cliCommand: a Rust app uses the CLI that the install script installs.
func (*rustRuntime) cliCommand() string { return "laravel-pack" }

func (r *rustRuntime) warnings() ([]string, error) {
	app, err := r.rustApp()
	if err != nil {
		return nil, err
	}
	return rustRuntimeWarnings(app.runtime, moduleVersion()), nil
}

// checkPlatform: cargo builds for the OS of this computer only, because each
// OS needs its own linker and SDK.
func (*rustRuntime) checkPlatform(mode config.Mode, p platformBuild) error {
	if p.goos() != hostOS {
		return fmt.Errorf("a Rust app builds for %s only on %s: build it there, or use --platform", p.name(), p.name())
	}
	return p.checkRust(mode, p.arch)
}

func (r *rustRuntime) checkBuild(platforms []platformBuild) ([]string, error) {
	app, err := r.rustApp()
	if err != nil {
		return nil, err
	}
	if err := checkRustBuild(r.dir, app, platforms); err != nil {
		return nil, err
	}
	return buildRustflagsWarnings(r.dir), nil
}

func (r *rustRuntime) writeSource(cfg config.Config) error {
	return writeRustSource(r.dir, cfg)
}

// compile builds with cargo, and copies the binary to out. The binary has no
// Windows resources: no icon and no version.
func (r *rustRuntime) compile(pk *packer, p platformBuild, arch, out string) error {
	app, err := r.rustApp()
	if err != nil {
		return err
	}
	link, err := cargoHomeLink()
	if err != nil {
		return err
	}
	say(pk.stdout, "build   %s/%s\n", p.name(), arch)
	cmd := cargoBuild(pk.dir, pk.cfg, app, p, arch, link)
	cmd.Stdout, cmd.Stderr = pk.stdout, pk.stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("cargo build for %s/%s: %w", p.name(), arch, err)
	}
	data, err := os.ReadFile(filepath.Join(app.targetDir, rustTriples[p.goos()+"/"+arch], "release", app.bin+p.exe()))
	if err != nil {
		return err
	}
	if err := checkLocalPaths(data); err != nil {
		return fmt.Errorf("%s/%s: %w", p.name(), arch, err)
	}
	return os.WriteFile(out, data, 0o755)
}

// linuxPackage: a Rust app loads other desktop libraries.
func (*rustRuntime) linuxPackage(pkg *targets.Package) { pkg.Rust = true }

func (*rustRuntime) linuxDesktopHeaders() ([]string, bool) {
	return []string{"gtk+-3.0", "webkit2gtk-4.1"}, false
}

func (r *rustRuntime) planInit(config.Config) ([]step, []string, []string, error) {
	app, err := r.rustApp()
	if err != nil {
		return nil, nil, nil, err
	}
	var steps []step
	var todo []string
	runtimeStep, left := planRustRuntime(r.dir, app.runtime)
	if left != "" {
		todo = append(todo, left)
	} else {
		steps = append(steps, runtimeStep)
	}
	mainStep, err := planRustMain(r.dir)
	if err != nil {
		todo = append(todo, fmt.Sprintf("%s: %v. Add `#[cfg(feature = \"laravel-pack\")] mod laravelpack_gen;`, and with that feature call laravel_pack::run(app::configure, laravelpack_gen::ASSETS) in place of app::configure().run()", rustMain, err))
	} else {
		steps = append(steps, mainStep)
	}
	// Build writes the file again each time, because it lists each file of
	// the frontend build.
	return steps, todo, []string{generate.RustFile}, nil
}

// doctorTools: doctor needs cargo to read Cargo.toml.
func (*rustRuntime) doctorTools(d *doctor) bool {
	if !d.check("cargo", toolOnPath("cargo")) {
		return false
	}
	d.check("rustup", toolOnPath("rustup"))
	return true
}

func (r *rustRuntime) doctorApp(d *doctor) bool {
	app, err := r.rustApp()
	if !d.check("Cargo.toml", err) {
		return false
	}
	d.check("Cargo.toml depends on "+rustCrate, checkRustRuntime(app.runtime))
	d.check(rustMain+" calls laravel_pack::run", checkRustMain(r.dir))
	return true
}

func (*rustRuntime) doctorPlatforms(d *doctor, platforms []platformBuild) {
	d.check("the Rust target of each platform", checkRustTargets(platforms))
}
