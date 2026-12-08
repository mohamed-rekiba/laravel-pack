package main

import "github.com/mohamed-rekiba/laravel-pack/internal/config"

type macosPlatform struct{}

func (macosPlatform) name() string         { return "macos" }
func (macosPlatform) goos() string         { return "darwin" }
func (macosPlatform) binaryTarget() string { return "binary" }
func (macosPlatform) exe() string          { return "" }

func (macosPlatform) fromConfig(cfg config.Config) ([]string, []string, bool) {
	if cfg.MacOS == nil {
		return nil, nil, false
	}
	return cfg.MacOS.Targets, cfg.MacOS.Arch, true
}

// desktopGo builds with purego, so the build needs no CGO and no Xcode.
func (macosPlatform) desktopGo() goSettings {
	return goSettings{tags: []string{"purego"}}
}

func (macosPlatform) desktopRustFlags() []string                        { return nil }
func (macosPlatform) checkGo(config.Mode, []string) error               { return nil }
func (macosPlatform) checkRust(config.Mode, []string) error             { return nil }
func (macosPlatform) prepareGo(*packer, string, string) (func(), error) { return noCleanup, nil }

func (macosPlatform) pack(pk *packer, p platformBuild, arch, binPath, name string) error {
	return pk.macos(p, arch, binPath, name)
}

func (macosPlatform) doctor(*doctor, appRuntime) {}
