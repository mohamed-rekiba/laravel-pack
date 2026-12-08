package main

import (
	"os"
	"path/filepath"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

type windowsPlatform struct{}

func (windowsPlatform) name() string         { return "windows" }
func (windowsPlatform) goos() string         { return "windows" }
func (windowsPlatform) binaryTarget() string { return "exe" }
func (windowsPlatform) exe() string          { return ".exe" }

func (windowsPlatform) fromConfig(cfg config.Config) ([]string, []string, bool) {
	if cfg.Windows == nil {
		return nil, nil, false
	}
	return cfg.Windows.Targets, cfg.Windows.Arch, true
}

// desktopGo: a GUI program starts with no console window.
func (windowsPlatform) desktopGo() goSettings {
	return goSettings{ldflags: []string{"-H=windowsgui"}}
}

// desktopRustFlags: a GUI program starts with no console window.
func (windowsPlatform) desktopRustFlags() []string {
	return []string{"-Clink-arg=/SUBSYSTEM:WINDOWS", "-Clink-arg=/ENTRY:mainCRTStartup"}
}

func (windowsPlatform) checkGo(config.Mode, []string) error   { return nil }
func (windowsPlatform) checkRust(config.Mode, []string) error { return nil }

// prepareGo writes the Windows resources, the icon and the version, as a
// .syso file that go build links.
func (windowsPlatform) prepareGo(pk *packer, arch, name string) (func(), error) {
	syso := filepath.Join(pk.dir, "laravelpack_windows_"+arch+".syso")
	if err := pk.writeResources(syso, arch, name); err != nil {
		return nil, err
	}
	// The file must not stay in the app: go build would link it into every
	// later Windows build of the app.
	return func() { _ = os.Remove(syso) }, nil
}

func (windowsPlatform) pack(pk *packer, p platformBuild, _, binPath, name string) error {
	return pk.windows(p, binPath, name)
}

func (windowsPlatform) doctor(*doctor, appRuntime) {}
