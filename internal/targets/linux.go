package targets

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/goreleaser/nfpm/v2"
	_ "github.com/goreleaser/nfpm/v2/deb" // registers the deb packager
	"github.com/goreleaser/nfpm/v2/files"
	_ "github.com/goreleaser/nfpm/v2/rpm" // registers the rpm packager

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// The libraries that a desktop app loads on Linux. The deb names are the
// Debian and Ubuntu packages. The rpm names are the sonames, which every rpm
// distribution provides under its own package name. The Go runtime library
// links GTK4 and WebKitGTK 6.0. The Rust one links GTK3 and WebKitGTK 4.1,
// through wry, and libdbus, through keyring.
var (
	desktopDebDepends = []string{"libgtk-4-1", "libwebkitgtk-6.0-4"}
	desktopRPMDepends = []string{"libgtk-4.so.1()(64bit)", "libwebkitgtk-6.0.so.4()(64bit)"}
	// The Rust bridge reads request bodies with WebKitGTK 2.40 or later.
	rustDesktopDebDepends = []string{"libgtk-3-0", "libwebkit2gtk-4.1-0 (>= 2.40)", "libdbus-1-3"}
	rustDesktopRPMDepends = []string{"libgtk-3.so.0()(64bit)", "libwebkit2gtk-4.1.so.0()(64bit)", "libdbus-1.so.3()(64bit)"}
)

// Package is the input of one .deb or .rpm.
type Package struct {
	// Format is "deb" or "rpm".
	Format string
	// Arch is the Go architecture, such as amd64.
	Arch   string
	Binary []byte
	// Assets are the files of the assets folder, named from the folder's
	// parent, such as public/build/manifest.json, or nil when the binary
	// embeds them.
	Assets []File
	// Entry is the desktop entry, and Icons the app icon for each size. Both
	// are empty for a server.
	Entry []byte
	Icons map[int][]byte
	// Rust is true for a Rust app, which loads other desktop libraries.
	Rust  bool
	MTime time.Time
	// Key is the path of an armored GPG private key, or "" for no signature.
	Key        string
	Passphrase string
}

// LinuxPackage returns the file name and the bytes of a .deb or .rpm that
// installs the app at /usr/bin, and for a desktop app its desktop entry and
// its icon in each size. With an assets folder, the app and the folder go to
// /usr/lib/<slug>, and /usr/bin/<slug> is a symlink to the app, so the app
// finds the folder next to itself.
func LinuxPackage(cfg config.Config, p Package) (string, []byte, error) {
	staging, err := os.MkdirTemp("", "laravel-pack-"+p.Format+"-")
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	var contents files.Contents
	add := func(dst string, mode os.FileMode, data []byte) error {
		src := filepath.Join(staging, strconv.Itoa(len(contents)))
		if err := os.WriteFile(src, data, 0o600); err != nil {
			return err
		}
		contents = append(contents, &files.Content{
			Source: src, Destination: dst,
			FileInfo: &files.ContentFileInfo{Owner: "root", Group: "root", Mode: mode, MTime: p.MTime},
		})
		return nil
	}
	if p.Assets == nil {
		if err := add("/usr/bin/"+cfg.Slug, 0o755, p.Binary); err != nil {
			return "", nil, err
		}
	} else {
		lib := "/usr/lib/" + cfg.Slug + "/"
		if err := add(lib+cfg.Slug, 0o755, p.Binary); err != nil {
			return "", nil, err
		}
		for _, f := range sorted(p.Assets) {
			if err := add(lib+f.Name, 0o644, f.Data); err != nil {
				return "", nil, err
			}
		}
		contents = append(contents, &files.Content{
			Type: files.TypeSymlink, Source: lib + cfg.Slug, Destination: "/usr/bin/" + cfg.Slug,
			FileInfo: &files.ContentFileInfo{Owner: "root", Group: "root", MTime: p.MTime},
		})
	}
	var depends []string
	if cfg.IsDesktop() {
		if err := add("/usr/share/applications/"+cfg.Identifier+".desktop", 0o644, p.Entry); err != nil {
			return "", nil, err
		}
		for _, size := range slices.Sorted(func(yield func(int) bool) {
			for size := range p.Icons {
				if !yield(size) {
					return
				}
			}
		}) {
			dst := fmt.Sprintf("/usr/share/icons/hicolor/%dx%d/apps/%s.png", size, size, cfg.Identifier)
			if err := add(dst, 0o644, p.Icons[size]); err != nil {
				return "", nil, err
			}
		}
		switch {
		case p.Format == "deb" && p.Rust:
			depends = rustDesktopDebDepends
		case p.Format == "deb":
			depends = desktopDebDepends
		case p.Rust:
			depends = rustDesktopRPMDepends
		default:
			depends = desktopRPMDepends
		}
	}
	extra := cfg.Linux.Depends.Deb
	if p.Format == "rpm" {
		extra = cfg.Linux.Depends.RPM
	}

	info := &nfpm.Info{
		Name:        cfg.Slug,
		Arch:        p.Arch,
		Platform:    "linux",
		Version:     cfg.Version,
		Section:     "misc",
		Maintainer:  cfg.Publisher,
		Vendor:      cfg.Publisher,
		Description: description(cfg),
		Homepage:    cfg.Homepage,
		License:     cfg.License,
		MTime:       p.MTime,
		Overridables: nfpm.Overridables{
			Depends:  slices.Concat(depends, extra),
			Contents: contents,
			RPM: nfpm.RPM{
				// The host name would differ from one computer to the next.
				BuildHost: "laravel-pack",
				Summary:   description(cfg),
			},
		},
	}
	if p.Key != "" {
		info.Deb.Signature.KeyFile = p.Key
		info.Deb.Signature.KeyPassphrase = p.Passphrase
		info.RPM.Signature.KeyFile = p.Key
		info.RPM.Signature.KeyPassphrase = p.Passphrase
	}

	packager, err := nfpm.Get(p.Format)
	if err != nil {
		return "", nil, err
	}
	info = nfpm.WithDefaults(info)
	if err := nfpm.Validate(info); err != nil {
		return "", nil, err
	}
	var out bytes.Buffer
	if err := packager.Package(info, &out); err != nil {
		return "", nil, fmt.Errorf("%s: %w", p.Format, err)
	}
	return packager.ConventionalFileName(info), out.Bytes(), nil
}

func description(cfg config.Config) string {
	if cfg.Description != "" {
		return cfg.Description
	}
	return cfg.Name
}
