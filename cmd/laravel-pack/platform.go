package main

import (
	"fmt"
	"slices"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// platform is an operating system that build makes targets for. Each one is a
// type, and the code asks the platform what to do. It never tests the name.
type platform interface {
	// name is the name in the config and in the file names.
	name() string
	goos() string
	// fromConfig returns the targets and the architectures of the platform's
	// block in the config, and whether the config has the block.
	fromConfig(cfg config.Config) (targets, arch []string, named bool)
	// binaryTarget is the target that is the binary itself.
	binaryTarget() string
	// exe is the suffix of a binary's file name.
	exe() string
	// desktopGo is what a desktop build in Go needs on the platform.
	desktopGo() goSettings
	// desktopRustFlags are the rustflags that a desktop build in Rust adds.
	desktopRustFlags() []string
	// checkGo and checkRust stop a build for arch that this computer cannot
	// make. checkRust runs after the common check of a Rust build.
	checkGo(mode config.Mode, arch []string) error
	checkRust(mode config.Mode, arch []string) error
	// prepareGo writes what go build must link into the binary called name,
	// and returns the cleanup.
	prepareGo(pk *packer, arch, name string) (cleanup func(), err error)
	// pack makes each target of the platform from the binary at binPath.
	pack(pk *packer, p platformBuild, arch, binPath, name string) error
	// doctor checks what this computer needs to build a desktop app for the
	// platform with rt.
	doctor(d *doctor, rt appRuntime)
}

// goSettings are the CGO setting, the build tags, the linker flags, and the
// environment of a go build.
type goSettings struct {
	cgo     bool
	tags    []string
	ldflags []string
	env     []string
}

// platforms lists each platform that the CLI builds for, in build order.
var platforms = []platform{linuxPlatform{}, windowsPlatform{}, macosPlatform{}}

// platformBuild is one platform of a build, with its targets and its
// architectures.
type platformBuild struct {
	platform
	targets []string
	arch    []string
}

// platformsOf returns the platforms to build: the one that only names, or each
// platform of the config. When the config names none, it is the platform and
// the architecture of this computer.
func platformsOf(cfg config.Config, only string, rt appRuntime) ([]platformBuild, error) {
	var named []platformBuild
	for _, p := range platforms {
		if targets, arch, ok := p.fromConfig(cfg); ok {
			named = append(named, platformBuild{p, targets, arch})
		}
	}

	if len(named) == 0 {
		host, err := hostPlatform()
		if err != nil {
			return nil, err
		}
		named = []platformBuild{host}
	}
	if only != "" {
		if !slices.ContainsFunc(platforms, func(p platform) bool { return p.name() == only }) {
			return nil, fmt.Errorf("--platform is linux, windows, or macos, not %q", only)
		}
		i := slices.IndexFunc(named, func(p platformBuild) bool { return p.name() == only })
		if i < 0 {
			return nil, fmt.Errorf("%s names no %s platform: add \"%s\": {} to it", config.File, only, only)
		}
		named = named[i : i+1]
	}

	for _, p := range named {
		if err := rt.checkPlatform(cfg.Mode, p); err != nil {
			return nil, err
		}
	}
	return named, nil
}

// hostPlatform is the platform and the architecture of this computer, with
// the binary target.
func hostPlatform() (platformBuild, error) {
	if hostArch != "amd64" && hostArch != "arm64" {
		return platformBuild{}, fmt.Errorf("this computer is %s, and the CLI builds amd64 and arm64: name a platform in %s", hostArch, config.File)
	}
	i := slices.IndexFunc(platforms, func(p platform) bool { return p.goos() == hostOS })
	if i < 0 {
		return platformBuild{}, fmt.Errorf("this computer runs %s, and the CLI builds for linux, windows, and macos: name a platform in %s", hostOS, config.File)
	}
	p := platforms[i]
	return platformBuild{p, []string{p.binaryTarget()}, []string{hostArch}}, nil
}

// noCleanup is the cleanup of a platform that writes nothing before go build.
func noCleanup() {}
