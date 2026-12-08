package pack

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/files"
)

const manifest = "build/manifest.json"

// assetsEnv names the env var that sets the place of an assets folder that the
// binary does not embed.
const assetsEnv = "LARAVEL_PACK_ASSETS"

// executable returns the path of the app's binary. Tests replace it.
var executable = os.Executable

// usePublic makes public, the app's public folder, hold the assets: the
// embedded ones, or the ones of folder, an absolute path.
func usePublic(cfg config.Config, embedded fs.FS, folder, public string) error {
	if cfg.Assets.Embed {
		assets, err := fs.Sub(embedded, cfg.Assets.Dir)
		if err != nil {
			return err
		}
		return writePublic(assets, public)
	}
	if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(manifest))); err != nil {
		return fmt.Errorf("the assets folder %s has no %s: put the assets folder next to the binary, or name its place in %s", folder, manifest, assetsEnv)
	}
	if sameFolder(folder, public) {
		return nil
	}
	return writePublic(os.DirFS(folder), public)
}

// assetsFolder returns the place of the assets folder: the folder that
// LARAVEL_PACK_ASSETS names, from the working directory, else dir next to
// the binary. In a macOS app bundle, the folder is in Contents/Resources.
func assetsFolder(dir string) (string, error) {
	if folder := os.Getenv(assetsEnv); folder != "" {
		return filepath.Abs(folder)
	}
	binary, err := executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(binary); err == nil {
		binary = real
	}
	bin := filepath.Dir(binary)
	if filepath.Base(bin) == "MacOS" && filepath.Base(filepath.Dir(bin)) == "Contents" {
		bin = filepath.Join(filepath.Dir(bin), "Resources")
	}
	return filepath.Join(bin, filepath.FromSlash(dir)), nil
}

// sameFolder reports whether a and b are one folder.
func sameFolder(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// writePublic writes the assets to dir, because the framework reads
// the Vite manifest and serves static files only from disk. Files that already
// match are left alone, so a console command such as migrate starts fast. The
// manifest goes last: a process that reads it then finds every file it names.
func writePublic(assets fs.FS, dir string) error {
	if _, err := fs.Stat(assets, manifest); err != nil {
		return fmt.Errorf("the assets have no %s: build the frontend before the app: %w", manifest, err)
	}

	err := fs.WalkDir(assets, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || name == manifest || name == "hot" {
			return err
		}
		return writeAsset(assets, name, dir)
	})
	if err != nil {
		return err
	}
	return writeAsset(assets, manifest, dir)
}

func writeAsset(assets fs.FS, name, dir string) error {
	data, err := fs.ReadFile(assets, name)
	if err != nil {
		return err
	}
	return files.WriteIfChanged(filepath.Join(dir, filepath.FromSlash(name)), data, 0o644)
}
