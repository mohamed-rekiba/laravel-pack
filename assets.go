package pack

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/mohamed-rekiba/laravel-pack-go/internal/files"
)

const manifest = "build/manifest.json"

// writePublic writes the embedded assets to dir, because the framework reads
// the Vite manifest and serves static files only from disk. Files that already
// match are left alone, so a console command such as migrate starts fast. The
// manifest goes last: a process that reads it then finds every file it names.
func writePublic(assets fs.FS, dir string) error {
	if _, err := fs.Stat(assets, manifest); err != nil {
		return fmt.Errorf("the embedded assets have no %s: build the frontend before the app: %w", manifest, err)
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
