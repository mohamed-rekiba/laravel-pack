package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"image"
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
	"github.com/mohamed-rekiba/laravel-pack/internal/icons"
	"github.com/mohamed-rekiba/laravel-pack/internal/targets"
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
	rt := detect(dir)
	cfg, warnings, err := checkApp(dir, rt)
	for _, warning := range warnings {
		say(stderr, "warning: %s\n", warning)
	}
	if err != nil {
		return err
	}
	if _, err := cfg.NoPortProblems(rt.name()); err != nil {
		return err
	}
	platforms, err := platformsOf(cfg, only, rt)
	if err != nil {
		return err
	}
	buildWarnings, err := rt.checkBuild(platforms)
	if err != nil {
		return err
	}
	for _, warning := range buildWarnings {
		say(stderr, "warning: %s\n", warning)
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

	if err := rt.writeSource(cfg); err != nil {
		return err
	}

	output := filepath.Join(dir, filepath.FromSlash(cfg.Output))
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}
	// A server may have no app icon. A desktop app has one, as Parse checks.
	var icon image.Image
	if cfg.Icon != "" {
		if icon, err = icons.Load(filepath.Join(dir, filepath.FromSlash(cfg.Icon))); err != nil {
			return err
		}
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

	var assets []targets.File
	if !cfg.Assets.Embed {
		if assets, err = readAssets(dir, cfg); err != nil {
			return err
		}
	}
	pk := &packer{
		dir: dir, output: output, cfg: cfg, icon: icon, mtime: mtime, assets: assets,
		staging: staging, gpgKey: gpgKey, runtime: rt, stdout: stdout, stderr: stderr,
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

// checkMain stops a build of an app whose main.go does not call pack.Run,
// because then the binary would not serve the embedded frontend.
func checkMain(dir string) error {
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		return err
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
func binaryName(cfg config.Config, p platformBuild, arch string) string {
	return fmt.Sprintf("%s-%s-%s-%s", cfg.Slug, cfg.Version, p.name(), arch) + p.exe()
}

// goBuild is the go build command for one platform and architecture. The
// flags take out the paths of this computer, the symbol table, the debug
// data, and the build IDs of Go and of the C linker.
func goBuild(dir string, cfg config.Config, p platformBuild, arch, out string) *exec.Cmd {
	tags := []string{"laravelpack"}
	ldflags := []string{"-s", "-w", "-buildid=", "-B", "none"}
	cgo := "0"
	var extra []string
	if cfg.IsDesktop() {
		// Without the production tag, Wails turns on the dev tools of the
		// webview, and loads the frontend from a dev server that the
		// environment names.
		tags = append(tags, "production")
		settings := p.desktopGo()
		tags = append(tags, settings.tags...)
		ldflags = append(ldflags, settings.ldflags...)
		extra = append(extra, settings.env...)
		if settings.cgo {
			cgo = "1"
		}
	}

	cmd := exec.Command("go", "build", "-trimpath",
		"-tags", strings.Join(tags, ","),
		"-ldflags", strings.Join(ldflags, " "),
		"-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS="+p.goos(), "GOARCH="+arch, "CGO_ENABLED="+cgo)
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
		// The name of a binary of an earlier build can now be a target folder.
		if info, err := os.Stat(filepath.Join(output, name)); err == nil && info.Mode().IsRegular() {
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
