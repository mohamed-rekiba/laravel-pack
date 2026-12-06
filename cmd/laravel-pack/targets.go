package main

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/icons"
	"github.com/mohamed-rekiba/laravel-pack/internal/native"
	"github.com/mohamed-rekiba/laravel-pack/internal/targets"
)

// The settings for GPG signing of the .deb and the .rpm.
const (
	gpgKeyEnv        = "LARAVEL_PACK_GPG_KEY"
	gpgPassphraseEnv = "LARAVEL_PACK_GPG_PASSPHRASE"
)

// packer makes the targets of one build in the output folder.
type packer struct {
	dir, output string
	cfg         config.Config
	icon        image.Image
	mtime       time.Time
	// staging holds each compiled binary before it becomes the targets.
	staging string
	gpgKey  string
	// rust is the Rust app, or nil for a Go app.
	rust           *rustApp
	stdout, stderr io.Writer
	// made lists the files for SHA256SUMS.
	made []string
}

// sourceTime is the time of the files in the archives and the packages:
// SOURCE_DATE_EPOCH, or the time of the last commit, or else now. Only the
// first two give the same bytes from the same source.
func sourceTime(dir string) (time.Time, string) {
	if epoch := os.Getenv("SOURCE_DATE_EPOCH"); epoch != "" {
		if seconds, err := strconv.ParseInt(epoch, 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC(), ""
		}
		return time.Now().UTC(), fmt.Sprintf("SOURCE_DATE_EPOCH is %q, not a number of seconds: the archives use the time now", epoch)
	}
	cmd := exec.Command("git", "log", "-1", "--format=%ct")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		if seconds, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC(), ""
		}
	}
	return time.Now().UTC(), "the app has no commit and SOURCE_DATE_EPOCH is not set: the archives use the time now, so two builds differ"
}

// checkSyso stops a build when the app holds a .syso file. Go would link it
// next to the resources that the CLI writes, and the linker fails on two sets
// of resources.
func checkSyso(dir string) error {
	found, err := filepath.Glob(filepath.Join(dir, "*.syso"))
	if err != nil || len(found) == 0 {
		return err
	}
	return fmt.Errorf("%s: the CLI writes the Windows resources itself: remove the file", filepath.Base(found[0]))
}

// checkGPGKey reads the GPG setting. A key that is set must be there.
func checkGPGKey() (string, error) {
	key := os.Getenv(gpgKeyEnv)
	if key == "" {
		return "", nil
	}
	if _, err := os.Stat(key); err != nil {
		return "", fmt.Errorf("%s: %w", gpgKeyEnv, err)
	}
	return key, nil
}

// compile builds the binary for one platform and architecture into the
// staging folder, with the Windows resources linked into a Windows binary,
// and returns its path.
func (pk *packer) compile(p platform, arch string) (string, error) {
	name := binaryName(pk.cfg, p, arch)
	out := filepath.Join(pk.staging, name)
	if pk.rust != nil {
		return out, pk.compileRust(p, arch, out)
	}
	if p.goos == "windows" {
		syso := filepath.Join(pk.dir, "laravelpack_windows_"+arch+".syso")
		if err := pk.writeResources(syso, arch, name); err != nil {
			return "", err
		}
		// The file must not stay in the app: go build would link it into
		// every later Windows build of the app.
		defer func() { _ = os.Remove(syso) }()
	}
	say(pk.stdout, "build   %s/%s\n", p.name, arch)
	cmd := goBuild(pk.dir, pk.cfg, p, arch, out)
	cmd.Stdout, cmd.Stderr = pk.stdout, pk.stderr
	if err := runCommand(cmd); err != nil {
		return "", fmt.Errorf("go build for %s/%s: %w", p.name, arch, err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	if err := checkLocalPaths(data); err != nil {
		return "", fmt.Errorf("%s/%s: %w", p.name, arch, err)
	}
	return out, nil
}

// compileRust builds the binary of a Rust app with cargo, and copies it to
// out. The binary has no Windows resources: no icon and no version.
func (pk *packer) compileRust(p platform, arch, out string) error {
	link, err := cargoHomeLink()
	if err != nil {
		return err
	}
	say(pk.stdout, "build   %s/%s\n", p.name, arch)
	cmd := cargoBuild(pk.dir, pk.cfg, *pk.rust, p, arch, link)
	cmd.Stdout, cmd.Stderr = pk.stdout, pk.stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("cargo build for %s/%s: %w", p.name, arch, err)
	}
	bin := pk.rust.bin
	if p.goos == "windows" {
		bin += ".exe"
	}
	data, err := os.ReadFile(filepath.Join(pk.rust.targetDir, rustTriples[p.goos+"/"+arch], "release", bin))
	if err != nil {
		return err
	}
	if err := checkLocalPaths(data); err != nil {
		return fmt.Errorf("%s/%s: %w", p.name, arch, err)
	}
	return os.WriteFile(out, data, 0o755)
}

func (pk *packer) writeResources(path, arch, fileName string) error {
	icon, err := icons.Windows(pk.icon)
	if err != nil {
		return err
	}
	object, err := targets.Resources(pk.cfg, icon, arch, fileName)
	if err != nil {
		return err
	}
	return os.WriteFile(path, object, 0o644)
}

// sign runs the sign command of the config on path, with {file} replaced.
// It runs the program with no shell.
func (pk *packer) sign(command []string, path string) error {
	if command == nil {
		return nil
	}
	args := make([]string, len(command))
	for i, arg := range command {
		args[i] = strings.ReplaceAll(arg, "{file}", path)
	}
	say(pk.stdout, "sign    %s\n", filepath.ToSlash(filepath.Join(pk.cfg.Output, filepath.Base(path))))
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = pk.dir, pk.stdout, pk.stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("sign %s: %w", filepath.Base(path), err)
	}
	return nil
}

// write writes one target to the output folder.
func (pk *packer) write(name string, data []byte, mode os.FileMode) error {
	say(pk.stdout, "write   %s\n", filepath.ToSlash(filepath.Join(pk.cfg.Output, name)))
	if err := os.WriteFile(filepath.Join(pk.output, name), data, mode); err != nil {
		return err
	}
	pk.made = append(pk.made, name)
	return nil
}

// makeTargets compiles the binary for one platform and architecture, and
// makes each target of the platform from it.
func (pk *packer) makeTargets(p platform, arch string) error {
	binPath, err := pk.compile(p, arch)
	if err != nil {
		return err
	}
	name := binaryName(pk.cfg, p, arch)
	switch p.name {
	case "linux":
		return pk.linux(p, arch, binPath, name)
	case "windows":
		return pk.windows(p, binPath, name)
	default:
		return pk.macos(p, arch, binPath, name)
	}
}

func (pk *packer) linux(p platform, arch, binPath, name string) error {
	binary, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	if slices.Contains(p.targets, "binary") {
		if err := pk.write(name, binary, 0o755); err != nil {
			return err
		}
	}
	if slices.Contains(p.targets, "tar.gz") {
		archive, err := targets.TarGz([]targets.File{{Name: name + "/" + pk.cfg.Slug, Mode: 0o755, Data: binary}}, pk.mtime)
		if err != nil {
			return err
		}
		if err := pk.write(name+".tar.gz", archive, 0o644); err != nil {
			return err
		}
	}
	for _, format := range []string{"deb", "rpm"} {
		if !slices.Contains(p.targets, format) {
			continue
		}
		pkg := targets.Package{
			Format: format, Arch: arch, Binary: binary, MTime: pk.mtime, Rust: pk.rust != nil,
			Key: pk.gpgKey, Passphrase: os.Getenv(gpgPassphraseEnv),
		}
		if pk.cfg.Mode == config.Desktop {
			if pkg.Icons, err = pk.linuxIcons(); err != nil {
				return err
			}
			pkg.Entry = pk.desktopEntry()
		}
		file, data, err := targets.LinuxPackage(pk.cfg, pkg)
		if err != nil {
			return err
		}
		if err := pk.write(file, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// desktopEntry is the entry that the OS packages install. Its icon is a name
// in the hicolor theme, where the packages install the icon.
func (pk *packer) desktopEntry() []byte {
	entry := native.Entry{
		ID:         pk.cfg.Identifier,
		Name:       pk.cfg.Name,
		Comment:    pk.cfg.Description,
		Exec:       "/usr/bin/" + pk.cfg.Slug,
		Categories: pk.cfg.Linux.Categories,
	}
	return entry.Render(pk.cfg.Identifier)
}

func (pk *packer) linuxIcons() (map[int][]byte, error) {
	sizes := map[int][]byte{}
	for _, size := range icons.LinuxSizes {
		data, err := icons.PNG(pk.icon, size)
		if err != nil {
			return nil, err
		}
		sizes[size] = data
	}
	return sizes, nil
}

func (pk *packer) windows(p platform, binPath, name string) error {
	var sign []string
	if pk.cfg.Windows != nil {
		sign = pk.cfg.Windows.Sign
	}
	if err := pk.sign(sign, binPath); err != nil {
		return err
	}
	binary, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	if slices.Contains(p.targets, "exe") {
		if err := pk.write(name, binary, 0o755); err != nil {
			return err
		}
	}
	if slices.Contains(p.targets, "zip") {
		base := strings.TrimSuffix(name, ".exe")
		archive, err := targets.Zip([]targets.File{{Name: base + "/" + pk.cfg.Slug + ".exe", Mode: 0o755, Data: binary}}, pk.mtime)
		if err != nil {
			return err
		}
		if err := pk.write(base+".zip", archive, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (pk *packer) macos(p platform, arch, binPath, name string) error {
	binary, err := os.ReadFile(binPath)
	if err != nil {
		return err
	}
	if slices.Contains(p.targets, "binary") {
		if err := pk.write(name, binary, 0o755); err != nil {
			return err
		}
	}
	wantApp := slices.Contains(p.targets, "app")
	wantZip := slices.Contains(p.targets, "zip")
	if pk.cfg.Mode != config.Desktop {
		if wantZip {
			archive, err := targets.Zip([]targets.File{{Name: name + "/" + pk.cfg.Slug, Mode: 0o755, Data: binary}}, pk.mtime)
			if err != nil {
				return err
			}
			return pk.write(name+".zip", archive, 0o644)
		}
		return nil
	}
	if !wantApp && !wantZip {
		return nil
	}

	// The bundle is signed where it is, and the zip holds the signed bundle.
	// Without the app target, it is made in the staging folder.
	bundleName := pk.cfg.Name + "-" + pk.cfg.Version + "-macos-" + arch + ".app"
	root := pk.staging
	if wantApp {
		root = pk.output
	}
	bundle := filepath.Join(root, bundleName)
	if err := os.RemoveAll(bundle); err != nil {
		return err
	}
	icns, err := icons.ICNS(pk.icon)
	if err != nil {
		return err
	}
	if wantApp {
		say(pk.stdout, "write   %s\n", filepath.ToSlash(filepath.Join(pk.cfg.Output, bundleName)))
	}
	if err := targets.WriteTree(root, targets.AppBundle(pk.cfg, bundleName, binary, icns)); err != nil {
		return err
	}
	if err := pk.sign(pk.cfg.MacOS.Sign, bundle); err != nil {
		return err
	}
	if !wantZip {
		return nil
	}
	files, err := targets.ReadTree(bundle, pk.cfg.Name+".app")
	if err != nil {
		return err
	}
	archive, err := targets.Zip(files, pk.mtime)
	if err != nil {
		return err
	}
	return pk.write(name+".zip", archive, 0o644)
}

// checkLocalPaths returns an error when a binary holds the home folder of
// the builder. Build checks the binary of a Go app and of a Rust app.
func checkLocalPaths(binary []byte) error {
	// Without a home folder, no path can show it.
	home, _ := os.UserHomeDir()
	if len(home) < 2 {
		return nil
	}
	forms := []string{home}
	if slashed := filepath.ToSlash(home); slashed != home {
		forms = append(forms, slashed)
	}
	for _, form := range forms {
		at := bytes.Index(binary, []byte(form))
		if at < 0 {
			continue
		}
		end := at + len(form)
		for end < len(binary) && end-at < 200 && binary[end] >= 0x20 && binary[end] < 0x7f {
			end++
		}
		return fmt.Errorf("the binary holds the path %s, which shows the home folder of this computer. "+
			"A dependency in the home folder writes its folder into the binary: a Go module of a replace "+
			"directive, or a crate that reads CARGO_MANIFEST_DIR. Move it out of the home folder", binary[at:end])
	}
	return nil
}
