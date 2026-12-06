package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/files"
	"github.com/mohamed-rekiba/laravel-pack/internal/generate"
)

// rustCrate is the name of the Rust runtime library on crates.io, and of the
// feature that turns it on in the app.
const rustCrate = "laravel-pack"

// rustMain is the main file of a Rust app.
const rustMain = "src/main.rs"

// rustViews is the folder of the views. A Laravel for Rust app reads it
// at run time, so the binary embeds it with the assets folder.
const rustViews = "resources/views"

// rustApp is what cargo metadata says about a Laravel for Rust app.
type rustApp struct {
	// bin is the binary target that build compiles.
	bin string
	// targetDir is the folder where cargo writes what it builds.
	targetDir string
	// runtime is the dependency on rustCrate, or nil.
	runtime *cargoDependency
}

type cargoDependency struct {
	Name     string `json:"name"`
	Rename   string `json:"rename"`
	Req      string `json:"req"`
	Optional bool   `json:"optional"`
	Path     string `json:"path"`
	// Source is where cargo gets the crate. For a git dependency it is
	// git+<url>?tag=<tag>, or with branch or rev in place of tag.
	Source string `json:"source"`
}

// cargoMetadata runs cargo metadata in dir. Tests replace it, so that they run
// without cargo.
var cargoMetadata = func(dir string) ([]byte, error) {
	cmd := exec.Command("cargo", "metadata", "--format-version", "1", "--no-deps")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cargo metadata: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// installedTargets lists the Rust targets that rustup installed. Tests
// replace it.
var installedTargets = func() ([]string, error) {
	out, err := exec.Command("rustup", "target", "list", "--installed").Output()
	if err != nil {
		return nil, fmt.Errorf("rustup target list: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// isRust reports whether the app in dir is a Rust app: it has a Cargo.toml and
// no go.mod.
func isRust(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "Cargo.toml"))
	return err == nil
}

// cliCommand is how the developer runs the CLI for the app in dir. A Go app
// has it as a tool. A Rust app uses the CLI that the install script installs.
func cliCommand(dir string) string {
	if isRust(dir) {
		return "laravel-pack"
	}
	return "go tool laravel-pack"
}

// readRustApp reads the package of the Rust app in dir with cargo metadata.
func readRustApp(dir string) (rustApp, error) {
	raw, err := cargoMetadata(dir)
	if err != nil {
		return rustApp{}, err
	}
	var meta struct {
		Packages []struct {
			Name         string            `json:"name"`
			ManifestPath string            `json:"manifest_path"`
			Dependencies []cargoDependency `json:"dependencies"`
			Targets      []struct {
				Name string   `json:"name"`
				Kind []string `json:"kind"`
			} `json:"targets"`
		} `json:"packages"`
		TargetDirectory string `json:"target_directory"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return rustApp{}, fmt.Errorf("cargo metadata: %w", err)
	}
	manifest, err := filepath.Abs(filepath.Join(dir, "Cargo.toml"))
	if err != nil {
		return rustApp{}, err
	}
	for _, pkg := range meta.Packages {
		if filepath.Clean(pkg.ManifestPath) != manifest {
			continue
		}
		app := rustApp{targetDir: meta.TargetDirectory}
		var bins []string
		for _, target := range pkg.Targets {
			for _, kind := range target.Kind {
				if kind == "bin" {
					bins = append(bins, target.Name)
				}
			}
		}
		switch {
		case len(bins) == 1:
			app.bin = bins[0]
		case len(bins) > 1 && strings.Contains(strings.Join(bins, "\n")+"\n", pkg.Name+"\n"):
			app.bin = pkg.Name
		default:
			return rustApp{}, fmt.Errorf("package %s in Cargo.toml needs one binary target, or one named %s", pkg.Name, pkg.Name)
		}
		for _, dep := range pkg.Dependencies {
			if dep.Name == rustCrate {
				app.runtime = &dep
			}
		}
		return app, nil
	}
	return rustApp{}, errors.New("no [package] in Cargo.toml: run laravel-pack in the folder of the app's package")
}

// checkRustRuntime stops a build of an app without the optional dependency
// on rustCrate, because build turns it on with a feature of that name.
func checkRustRuntime(dep *cargoDependency) error {
	switch {
	case dep == nil:
		return fmt.Errorf("the app does not depend on %s in Cargo.toml: run laravel-pack init", rustCrate)
	case dep.Rename != "":
		return fmt.Errorf("the app renames %s to %s in Cargo.toml: use the name %s", rustCrate, dep.Rename, rustCrate)
	case !dep.Optional:
		return fmt.Errorf("the app depends on %s in Cargo.toml, but not as optional: make it optional, so that build turns it on with the %s feature", rustCrate, rustCrate)
	}
	return nil
}

// checkRustBuild runs the checks of a Rust app before a build: the runtime
// dependency, main, and the Rust target of each platform.
func checkRustBuild(dir string, app rustApp, platforms []platform) error {
	if err := checkRustRuntime(app.runtime); err != nil {
		return err
	}
	if err := checkRustMain(dir); err != nil {
		return err
	}
	return checkRustTargets(platforms)
}

// rustRuntimeWarnings warns when Cargo.toml requires a release of the runtime
// library other than the release of the CLI. A path dependency, such as a
// local copy, gets no warning.
func rustRuntimeWarnings(dep *cargoDependency, cliVersion string) []string {
	if dep == nil || dep.Path != "" || !config.IsRelease(cliVersion) {
		return nil
	}
	if ref, ok := strings.CutPrefix(dep.Source, "git+"); ok {
		if gitTag(ref) == cliVersion {
			return nil
		}
		return []string{fmt.Sprintf("Cargo.toml takes %s from %s, but this CLI is %s: run cargo add %s", rustCrate, ref, cliVersion, strings.Join(gitCrate(cliVersion), " "))}
	}
	want := strings.TrimPrefix(cliVersion, "v")
	if strings.TrimLeft(dep.Req, "^=~ ") == want {
		return nil
	}
	return []string{fmt.Sprintf("Cargo.toml requires %s %s, but this CLI is %s: run cargo add %s@%s --optional", rustCrate, dep.Req, cliVersion, rustCrate, want)}
}

// gitCrate is the cargo add arguments for the crate at the tag of a release
// in the repository.
func gitCrate(version string) []string {
	return []string{rustCrate, "--git", "https://" + config.Module, "--tag", version, "--optional"}
}

// gitTag returns the tag of a git source, url?tag=<tag>, or "" when it has
// none.
func gitTag(ref string) string {
	_, query, _ := strings.Cut(ref, "?")
	values, err := url.ParseQuery(query)
	if err != nil {
		return ""
	}
	return values.Get("tag")
}

// checkRustMain stops a build of an app whose main does not call
// laravel_pack::run, because then the binary would not serve the embedded
// files.
func checkRustMain(dir string) error {
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rustMain)))
	if err != nil {
		return err
	}
	if !bytes.Contains(src, []byte("mod laravelpack_gen;")) || !bytes.Contains(src, []byte("laravel_pack::run(")) {
		return fmt.Errorf("%s does not call laravel_pack::run: run laravel-pack init", rustMain)
	}
	return nil
}

// plainRustMain is the main function of a new Laravel for Rust app. init
// changes main only when it is in this form.
var plainRustMain = regexp.MustCompile(`(?m)^fn main\(\) -> ((?:std::process::)?ExitCode) \{\n[ \t]+([a-z_][a-z0-9_]*)::configure\(\)\.run\(\)\n\}\n`)

// planRustMain changes main to call laravel_pack::run when the app is built
// with the laravel-pack feature, and to run the app as before without it.
func planRustMain(dir string) (step, error) {
	path := filepath.Join(dir, filepath.FromSlash(rustMain))
	src, err := os.ReadFile(path)
	if err != nil {
		return step{}, err
	}
	if bytes.Contains(src, []byte("laravel_pack::run(")) {
		return step{"keep", rustMain, "it calls laravel_pack::run", nil}, nil
	}
	if !plainRustMain.Match(src) {
		return step{}, errors.New("its main is not `fn main() -> ExitCode { app::configure().run() }`")
	}
	changed := plainRustMain.ReplaceAll(src, []byte(`#[cfg(feature = "laravel-pack")]
mod laravelpack_gen;

#[cfg(feature = "laravel-pack")]
fn main() -> $1 {
    laravel_pack::run($2::configure, laravelpack_gen::ASSETS)
}

#[cfg(not(feature = "laravel-pack"))]
fn main() -> $1 {
    $2::configure().run()
}
`))
	return step{"change", rustMain, "with the laravel-pack feature, it calls laravel_pack::run", func(io.Writer) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		return files.WriteIfChanged(path, changed, info.Mode().Perm())
	}}, nil
}

// cargoAdd runs cargo add in dir. Tests replace it.
var cargoAdd = func(dir string, args ...string) error {
	cmd := exec.Command("cargo", append([]string{"add"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// planRustRuntime adds rustCrate to Cargo.toml as an optional dependency. A
// CLI built from source has no release to add, so then it is left to do.
func planRustRuntime(dir string, dep *cargoDependency) (step, string) {
	switch {
	case dep == nil:
		version := moduleVersion()
		if !config.IsRelease(version) {
			return step{}, fmt.Sprintf("Cargo.toml: add the runtime library as an optional dependency: cargo add %s --optional, or cargo add --path <your copy>/rust --optional", rustCrate)
		}
		spec := rustCrate + "@" + strings.TrimPrefix(version, "v")
		return step{"run", "cargo add " + spec + " --optional", "", func(stdout io.Writer) error {
			err := cargoAdd(dir, spec, "--optional")
			if err == nil || !strings.Contains(err.Error(), "could not be found in registry index") {
				return err
			}
			// crates.io has no release of the crate yet. The tag of the
			// release in the repository has the same source.
			args := gitCrate(version)
			say(stdout, "run     cargo add %s: crates.io has no %s\n", strings.Join(args, " "), spec)
			return cargoAdd(dir, args...)
		}}, ""
	case dep.Rename != "":
		return step{}, fmt.Sprintf("Cargo.toml renames %s to %s: use the name %s", rustCrate, dep.Rename, rustCrate)
	case !dep.Optional:
		return step{}, fmt.Sprintf("Cargo.toml: make %s optional, so that a plain cargo build leaves it out", rustCrate)
	}
	return step{"keep", "Cargo.toml", "it has the optional " + rustCrate + " dependency", nil}, ""
}

// rustFiles lists the files that the binary of a Rust app embeds: the assets
// folder and the views, as paths with slashes from the root of the app.
func rustFiles(dir string, cfg config.Config) ([]string, error) {
	var list []string
	for _, root := range []string{cfg.Assets.Dir, rustViews} {
		err := filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(root)), func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && root == rustViews {
				return fs.SkipAll
			}
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			list = append(list, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

// writeRustSource writes the generated file of a Rust app.
func writeRustSource(dir string, cfg config.Config) error {
	list, err := rustFiles(dir, cfg)
	if err != nil {
		return err
	}
	src, err := generate.RustSource(cfg, list)
	if err != nil {
		return err
	}
	return files.WriteIfChanged(filepath.Join(dir, filepath.FromSlash(generate.RustFile)), src, 0o644)
}

// rustTriples are the Rust targets for each Go OS and architecture.
var rustTriples = map[string]string{
	"linux/amd64":   "x86_64-unknown-linux-gnu",
	"linux/arm64":   "aarch64-unknown-linux-gnu",
	"windows/amd64": "x86_64-pc-windows-msvc",
	"windows/arm64": "aarch64-pc-windows-msvc",
	"darwin/amd64":  "x86_64-apple-darwin",
	"darwin/arm64":  "aarch64-apple-darwin",
}

// checkRustPlatform stops a Rust build for a platform that the CLI cannot
// build here. Cargo builds for the OS of this computer only, because each OS
// needs its own linker and SDK. A desktop app also needs the GTK and WebKitGTK
// libraries of its architecture on Linux.
func checkRustPlatform(mode config.Mode, p platform) error {
	if p.goos != hostOS {
		return fmt.Errorf("a Rust app builds for %s only on %s: build it there, or use --platform", p.name, p.name)
	}
	if mode != config.Desktop || p.name != "linux" {
		return nil
	}
	for _, arch := range p.arch {
		if arch != hostArch {
			return fmt.Errorf("linux.arch: a Rust desktop app builds for %s only on a %s computer, because it links GTK and WebKitGTK", arch, arch)
		}
	}
	return nil
}

// checkRustTargets stops a build when rustup did not install the Rust target
// of a platform.
func checkRustTargets(platforms []platform) error {
	installed, err := installedTargets()
	if err != nil {
		return err
	}
	for _, p := range platforms {
		for _, arch := range p.arch {
			triple := rustTriples[p.goos+"/"+arch]
			if !strings.Contains(" "+strings.Join(installed, " ")+" ", " "+triple+" ") {
				return fmt.Errorf("the Rust target %s is not installed: run rustup target add %s", triple, triple)
			}
		}
	}
	return nil
}

// cargoBuild is the cargo build command for one platform and architecture.
// The rustflags take out the paths of this computer. Strip takes out the
// symbol table and the debug data.
func cargoBuild(dir string, cfg config.Config, app rustApp, p platform, arch, cargoHome string) *exec.Cmd {
	triple := rustTriples[p.goos+"/"+arch]
	features := rustCrate
	if cfg.Mode == config.Desktop {
		features += "," + rustCrate + "/desktop"
	}
	flags := remapFlags(dir, app.targetDir, cargoHome)
	if cfg.Mode == config.Desktop && p.goos == "windows" {
		// A GUI program starts with no console window.
		flags = append(flags, "-Clink-arg=/SUBSYSTEM:WINDOWS", "-Clink-arg=/ENTRY:mainCRTStartup")
	}

	args := []string{"build", "--release", "--target", triple, "--bin", app.bin, "--features", features,
		"--config", `profile.release.strip="symbols"`}
	// Cargo sets CARGO_MANIFEST_DIR of each crate from the cargo home. A
	// crate that writes it into the binary, as laravel-rust does, would show
	// the home folder of the builder.
	env := append(os.Environ(), "CARGO_HOME="+cargoHome)
	if developer, ok := developerRustflags(); ok {
		// Cargo reads no rustflags from its config when the environment sets
		// them. The encoded form keeps a path with a space in one flag.
		env = append(env, "CARGO_ENCODED_RUSTFLAGS="+strings.Join(append(developer, flags...), "\x1f"))
	} else {
		quoted := make([]string, len(flags))
		for i, flag := range flags {
			quoted[i] = tomlString(flag)
		}
		args = append(args, "--config", fmt.Sprintf("target.%s.rustflags=[%s]", triple, strings.Join(quoted, ", ")))
	}
	cmd := exec.Command("cargo", args...)
	cmd.Dir = dir
	cmd.Env = env
	return cmd
}

// developerRustflags returns the rustflags that the environment sets, in
// CARGO_ENCODED_RUSTFLAGS or else in RUSTFLAGS, as Cargo reads them.
func developerRustflags() ([]string, bool) {
	if encoded, ok := os.LookupEnv("CARGO_ENCODED_RUSTFLAGS"); ok {
		if encoded == "" {
			return nil, true
		}
		return strings.Split(encoded, "\x1f"), true
	}
	if rustflags, ok := os.LookupEnv("RUSTFLAGS"); ok {
		return strings.Fields(rustflags), true
	}
	return nil, false
}

// remapFlags map each local folder in the paths that rustc writes into the
// binary to a fixed name. When several match, rustc takes the last one, so
// the home folder comes first.
func remapFlags(dir, targetDir, cargoLink string) []string {
	var pairs [][2]string
	home, _ := os.UserHomeDir()
	if home != "" {
		pairs = append(pairs, [2]string{home, "~"})
	}
	rustupHome := os.Getenv("RUSTUP_HOME")
	if rustupHome == "" && home != "" {
		rustupHome = filepath.Join(home, ".rustup")
	}
	abs, _ := filepath.Abs(dir)
	pairs = append(pairs, [2]string{realCargoHome(), "/cargo"}, [2]string{cargoLink, "/cargo"},
		[2]string{rustupHome, "/rustup"}, [2]string{targetDir, "/target"}, [2]string{abs, "/app"})

	var flags []string
	for _, pair := range pairs {
		if pair[0] != "" {
			flags = append(flags, "--remap-path-prefix="+pair[0]+"="+pair[1])
		}
	}
	return flags
}

// realCargoHome returns the cargo home of the developer: CARGO_HOME, or else
// .cargo in the home folder.
func realCargoHome() string {
	if cargoHome := os.Getenv("CARGO_HOME"); cargoHome != "" {
		abs, err := filepath.Abs(cargoHome)
		if err == nil {
			return abs
		}
		return cargoHome
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cargo")
}

// cargoLinkFolder returns the folder of the cargo home link. Its path holds
// the user ID and not the user name, so it is the same for each builder
// with the same user ID.
var cargoLinkFolder = func() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("SystemDrive")+`\`, "laravel-pack")
	}
	return fmt.Sprintf("/tmp/laravel-pack-%d", os.Getuid())
}

// cargoHomeLink makes a symlink to the cargo home of the developer, outside
// the home folder, and returns its path. Cargo keeps the path of the link in
// CARGO_MANIFEST_DIR. Cargo reads its config and the source of each crate
// through the link, so the folder of the link must be private.
func cargoHomeLink() (string, error) {
	target := realCargoHome()
	if target == "" {
		return "", errors.New("found no cargo home: set CARGO_HOME")
	}
	folder := cargoLinkFolder()
	if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	info, err := os.Lstat(folder)
	if err != nil {
		return "", err
	}
	if !private(info) {
		return "", fmt.Errorf("%s must be a folder of this user that only this user can change: remove it, and build again", folder)
	}
	link := filepath.Join(folder, "cargo")
	if current, err := os.Readlink(link); err == nil && current == target {
		return link, nil
	}
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.Symlink(target, link); err != nil {
		return "", fmt.Errorf("link the cargo home to %s: %w", link, err)
	}
	return link, nil
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// buildRustflagsWarnings warns when a cargo config file of the app sets
// build.rustflags. Build sets target rustflags, and then cargo does not read
// build.rustflags.
func buildRustflagsWarnings(dir string) []string {
	var paths []string
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	for d := abs; ; d = filepath.Dir(d) {
		paths = append(paths, filepath.Join(d, ".cargo", "config.toml"), filepath.Join(d, ".cargo", "config"))
		if filepath.Dir(d) == d {
			break
		}
	}
	cargoHome := os.Getenv("CARGO_HOME")
	if home, err := os.UserHomeDir(); cargoHome == "" && err == nil {
		cargoHome = filepath.Join(home, ".cargo")
	}
	if cargoHome != "" {
		paths = append(paths, filepath.Join(cargoHome, "config.toml"))
	}
	var warnings []string
	for _, path := range slices.Compact(paths) {
		if setsBuildRustflags(path) {
			warnings = append(warnings, fmt.Sprintf("%s sets build.rustflags, which build does not use, because it sets target rustflags: move them to [target.<triple>]", path))
		}
	}
	return warnings
}

// setsBuildRustflags reports whether the TOML file at path sets rustflags in
// its [build] table. It reads the file line by line, which is enough for the
// usual form of a cargo config.
func setsBuildRustflags(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	table := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "["):
			table = strings.Trim(line, "[] ")
		case table == "build" && strings.HasPrefix(line, "rustflags"):
			return true
		case table == "" && strings.HasPrefix(line, "build.rustflags"):
			return true
		}
	}
	return false
}
