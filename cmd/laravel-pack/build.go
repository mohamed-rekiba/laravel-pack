package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/files"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
	"github.com/mohamed-rekiba/laravel-pack/internal/icons"
)

// The computer that runs the CLI. They are variables so that tests can act as
// another computer.
var (
	hostOS   = runtime.GOOS
	hostArch = runtime.GOARCH
)

// runCommand runs the frontend build and go build. Tests replace it, so that
// they run without Node and without a full go build.
var runCommand = (*exec.Cmd).Run

// platform is one platform that build makes targets for.
type platform struct {
	// name is the name in the config and in the file names: linux, windows,
	// or macos.
	name    string
	goos    string
	targets []string
	arch    []string
}

// binaryTargets are the targets that are the binary itself, for each platform.
var binaryTargets = map[string]string{"linux": "binary", "windows": "exe", "macos": "binary"}

func buildCommand(args []string, dir string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	flags.SetOutput(stderr)
	only := flags.String("platform", "", `build one platform: "linux", "windows", or "macos"`)
	skipAssets := flags.Bool("skip-assets", false, "do not run the frontend build command")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		say(stderr, "laravel-pack build: takes no arguments\n")
		return 2
	}

	if err := build(dir, *only, *skipAssets, stdout, stderr); err != nil {
		say(stderr, "laravel-pack build: %v\n", err)
		return 1
	}
	return 0
}

// build checks the app in dir, builds its frontend, writes the generated
// file, and makes each target into the output folder.
func build(dir, only string, skipAssets bool, stdout, stderr io.Writer) error {
	cfg, warnings, err := checkApp(dir)
	for _, warning := range warnings {
		say(stderr, "warning: %s\n", warning)
	}
	if err != nil {
		return err
	}
	var rust *rustApp
	if isRust(dir) {
		app, err := readRustApp(dir)
		if err != nil {
			return err
		}
		rust = &app
	}
	platforms, err := platformsOf(cfg, only, rust != nil)
	if err != nil {
		return err
	}
	if rust != nil {
		if err := checkRustBuild(dir, *rust, platforms); err != nil {
			return err
		}
		for _, warning := range buildRustflagsWarnings(dir) {
			say(stderr, "warning: %s\n", warning)
		}
	} else {
		if err := checkMain(dir); err != nil {
			return err
		}
		if err := checkSyso(dir); err != nil {
			return err
		}
	}
	gpgKey, err := checkGPGKey()
	if err != nil {
		return err
	}
	if err := checkDevServer(dir, cfg); err != nil {
		return err
	}
	if !skipAssets {
		if err := buildAssets(dir, cfg, stdout, stderr); err != nil {
			return err
		}
	}
	manifest := filepath.Join(cfg.Assets.Dir, "build", "manifest.json")
	if _, err := os.Stat(filepath.Join(dir, manifest)); err != nil {
		return fmt.Errorf("%s is not there: build the frontend, or check assets.dir in %s", manifest, config.File)
	}

	if rust != nil {
		if err := writeRustSource(dir, cfg); err != nil {
			return err
		}
	} else {
		gen, err := generate.Source(cfg)
		if err != nil {
			return err
		}
		if err := files.WriteIfChanged(filepath.Join(dir, generate.File), gen, 0o644); err != nil {
			return err
		}
	}

	output := filepath.Join(dir, filepath.FromSlash(cfg.Output))
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}
	icon, err := icons.Load(filepath.Join(dir, filepath.FromSlash(cfg.Icon)))
	if err != nil {
		return err
	}
	mtime, warning := sourceTime(dir)
	if warning != "" {
		say(stderr, "warning: %s\n", warning)
	}
	staging, err := os.MkdirTemp("", "laravel-pack-build-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	pk := &packer{
		dir: dir, output: output, cfg: cfg, icon: icon, mtime: mtime,
		staging: staging, gpgKey: gpgKey, rust: rust, stdout: stdout, stderr: stderr,
	}
	for _, p := range platforms {
		for _, arch := range p.arch {
			if err := pk.makeTargets(p, arch); err != nil {
				return err
			}
		}
	}
	if err := writeSums(output, pk.made); err != nil {
		return err
	}
	say(stdout, "write   %s\n", filepath.ToSlash(filepath.Join(cfg.Output, "SHA256SUMS")))
	return nil
}

// platformsOf returns the platforms to build: the one that only names, or each
// platform of the config. When the config names none, it is the platform and
// the architecture of this computer.
func platformsOf(cfg config.Config, only string, rust bool) ([]platform, error) {
	var named []platform
	if cfg.Linux != nil {
		named = append(named, platform{"linux", "linux", cfg.Linux.Targets, cfg.Linux.Arch})
	}
	if cfg.Windows != nil {
		named = append(named, platform{"windows", "windows", cfg.Windows.Targets, cfg.Windows.Arch})
	}
	if cfg.MacOS != nil {
		named = append(named, platform{"macos", "darwin", cfg.MacOS.Targets, cfg.MacOS.Arch})
	}

	if len(named) == 0 {
		host, err := hostPlatform()
		if err != nil {
			return nil, err
		}
		named = []platform{host}
	}
	if only != "" {
		if _, ok := binaryTargets[only]; !ok {
			return nil, fmt.Errorf("--platform is linux, windows, or macos, not %q", only)
		}
		i := slices.IndexFunc(named, func(p platform) bool { return p.name == only })
		if i < 0 {
			return nil, fmt.Errorf("%s names no %s platform: add \"%s\": {} to it", config.File, only, only)
		}
		named = named[i : i+1]
	}

	for _, p := range named {
		check := checkCgo
		if rust {
			check = checkRustPlatform
		}
		if err := check(cfg.Mode, p); err != nil {
			return nil, err
		}
	}
	return named, nil
}

// hostPlatform is the platform and the architecture of this computer, with
// the binary target.
func hostPlatform() (platform, error) {
	if hostArch != "amd64" && hostArch != "arm64" {
		return platform{}, fmt.Errorf("this computer is %s, and the CLI builds amd64 and arm64: name a platform in %s", hostArch, config.File)
	}
	switch hostOS {
	case "linux":
		return platform{"linux", "linux", []string{"binary"}, []string{hostArch}}, nil
	case "windows":
		return platform{"windows", "windows", []string{"exe"}, []string{hostArch}}, nil
	case "darwin":
		return platform{"macos", "darwin", []string{"binary"}, []string{hostArch}}, nil
	}
	return platform{}, fmt.Errorf("this computer runs %s, and the CLI builds for linux, windows, and macos: name a platform in %s", hostOS, config.File)
}

// checkCgo stops a desktop build for Linux that CGO cannot make here: it needs
// Linux, and a C compiler for each architecture.
func checkCgo(mode config.Mode, p platform) error {
	if mode != config.Desktop || p.name != "linux" {
		return nil
	}
	if hostOS != "linux" {
		return errors.New("desktop mode builds for Linux only on Linux, because it needs CGO and the GTK4 headers: build linux on a Linux computer, or use --platform")
	}
	for _, arch := range p.arch {
		if arch != hostArch && os.Getenv("CC") == "" {
			return fmt.Errorf("linux.arch: %s needs a C compiler for %s in CC, because desktop mode builds with CGO", arch, arch)
		}
	}
	return nil
}

// checkMain stops a build of an app whose main.go imports oldModule, or does
// not call pack.Run, because then the binary would not serve the embedded
// frontend.
func checkMain(dir string) error {
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		return err
	}
	if _, old, err := replaceOldModule(src); err != nil {
		return err
	} else if old {
		return fmt.Errorf("main.go imports %s, the module path before %s: run go tool laravel-pack init", oldModule, oldModuleUntil)
	}
	if _, err := useRuntime(src); !errors.Is(err, errRunsPack) {
		return errors.New("main.go does not call pack.Run: run go tool laravel-pack init")
	}
	return nil
}

// checkDevServer stops a build while the Vite dev server runs. Its hot file
// would be embedded, and the app would load the frontend from the server.
func checkDevServer(dir string, cfg config.Config) error {
	hot := filepath.ToSlash(filepath.Join(cfg.Assets.Dir, "hot"))
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(hot)))
	if err == nil {
		return fmt.Errorf("%s is there, so the Vite dev server runs: stop it, or delete the file", hot)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// buildAssets runs the frontend build command of the config.
func buildAssets(dir string, cfg config.Config, stdout, stderr io.Writer) error {
	if len(cfg.Assets.Command) == 0 {
		return nil
	}
	say(stdout, "run     %s\n", strings.Join(cfg.Assets.Command, " "))
	cmd := exec.Command(cfg.Assets.Command[0], cfg.Assets.Command[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stdout, stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("assets.command: %w", err)
	}
	return nil
}

// binaryName is the file name of a binary target, such as
// notes-1.2.0-linux-amd64.
func binaryName(cfg config.Config, p platform, arch string) string {
	name := fmt.Sprintf("%s-%s-%s-%s", cfg.Slug, cfg.Version, p.name, arch)
	if p.goos == "windows" {
		name += ".exe"
	}
	return name
}

// goBuild is the go build command for one platform and architecture. The
// flags take out the paths of this computer, the symbol table, the debug
// data, and the build IDs of Go and of the C linker.
func goBuild(dir string, cfg config.Config, p platform, arch, out string) *exec.Cmd {
	tags := []string{"laravelpack"}
	ldflags := []string{"-s", "-w", "-buildid=", "-B", "none"}
	cgo := "0"
	var extra []string
	if cfg.Mode == config.Desktop {
		// Without the production tag, Wails turns on the dev tools of the
		// webview, and loads the frontend from a dev server that the
		// environment names.
		tags = append(tags, "production")
		switch p.goos {
		case "linux":
			cgo = "1"
			// The C code of Wails calls X11 functions that GTK4 marks
			// deprecated. The warnings are not about the app.
			extra = append(extra, "CGO_CFLAGS="+strings.TrimSpace(os.Getenv("CGO_CFLAGS")+" -Wno-deprecated-declarations"))
		case "windows":
			// A GUI program starts with no console window.
			ldflags = append(ldflags, "-H=windowsgui")
		case "darwin":
			tags = append(tags, "purego")
		}
	}

	cmd := exec.Command("go", "build", "-trimpath",
		"-tags", strings.Join(tags, ","),
		"-ldflags", strings.Join(ldflags, " "),
		"-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS="+p.goos, "GOARCH="+arch, "CGO_ENABLED="+cgo)
	cmd.Env = append(cmd.Env, extra...)
	return cmd
}

// writeSums writes SHA256SUMS to the output folder, in the format of
// sha256sum: one line for each target that this build made, and for each
// target of an earlier build that is still there, such as the other
// platforms after a build with --platform.
func writeSums(output string, names []string) error {
	path := filepath.Join(output, "SHA256SUMS")
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for line := range strings.Lines(string(old)) {
		_, name, ok := strings.Cut(strings.TrimSpace(line), "  ")
		if !ok || slices.Contains(names, name) || name != filepath.Base(name) {
			continue
		}
		if _, err := os.Stat(filepath.Join(output, name)); err == nil {
			names = append(names, name)
		}
	}

	var sums strings.Builder
	for _, name := range slices.Sorted(slices.Values(names)) {
		sum, err := sha256Of(filepath.Join(output, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sum, name)
	}
	return files.WriteIfChanged(path, []byte(sums.String()), 0o644)
}

// sha256Of returns the SHA-256 hash of the file at path.
func sha256Of(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}
