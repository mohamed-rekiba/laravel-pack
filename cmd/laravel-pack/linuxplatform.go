package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

type linuxPlatform struct{}

func (linuxPlatform) name() string         { return "linux" }
func (linuxPlatform) goos() string         { return "linux" }
func (linuxPlatform) binaryTarget() string { return "binary" }
func (linuxPlatform) exe() string          { return "" }

func (linuxPlatform) fromConfig(cfg config.Config) ([]string, []string, bool) {
	if cfg.Linux == nil {
		return nil, nil, false
	}
	return cfg.Linux.Targets, cfg.Linux.Arch, true
}

// desktopGo builds with CGO, because Wails links GTK4 and WebKitGTK.
func (linuxPlatform) desktopGo() goSettings {
	// The C code of Wails calls X11 functions that GTK4 marks deprecated. The
	// warnings are not about the app.
	return goSettings{cgo: true, env: []string{"CGO_CFLAGS=" + strings.TrimSpace(os.Getenv("CGO_CFLAGS")+" -Wno-deprecated-declarations")}}
}

func (linuxPlatform) desktopRustFlags() []string { return nil }

// checkGo stops a desktop build for Linux that CGO cannot make here: it needs
// Linux, and a C compiler for each architecture.
func (linuxPlatform) checkGo(mode config.Mode, arch []string) error {
	if mode != config.Desktop {
		return nil
	}
	if hostOS != "linux" {
		return errors.New("desktop mode builds for Linux only on Linux, because it needs CGO and the GTK4 headers: build linux on a Linux computer, or use --platform")
	}
	for _, a := range arch {
		if a != hostArch && os.Getenv("CC") == "" {
			return fmt.Errorf("linux.arch: %s needs a C compiler for %s in CC, because desktop mode builds with CGO", a, a)
		}
	}
	return nil
}

// checkRust stops a desktop build for another architecture, because the app
// links the GTK and WebKitGTK libraries of its architecture.
func (linuxPlatform) checkRust(mode config.Mode, arch []string) error {
	if mode != config.Desktop {
		return nil
	}
	for _, a := range arch {
		if a != hostArch {
			return fmt.Errorf("linux.arch: a Rust desktop app builds for %s only on a %s computer, because it links GTK and WebKitGTK", a, a)
		}
	}
	return nil
}

func (linuxPlatform) prepareGo(*packer, string, string) (func(), error) { return noCleanup, nil }

func (linuxPlatform) pack(pk *packer, p platformBuild, arch, binPath, name string) error {
	return pk.linux(p, arch, binPath, name)
}

// doctor checks the C compiler and the headers of the desktop libraries that
// rt links. It checks them only on Linux, where the build runs.
func (linuxPlatform) doctor(d *doctor, rt appRuntime) {
	if hostOS != "linux" {
		return
	}
	modules, cgo := rt.linuxDesktopHeaders()
	if cgo {
		d.check("a C compiler, for CGO", cCompiler())
	}
	if !d.check("pkg-config", toolOnPath("pkg-config")) {
		return
	}
	for _, module := range modules {
		d.check("the "+module+" headers", moduleHeaders(module))
	}
}
