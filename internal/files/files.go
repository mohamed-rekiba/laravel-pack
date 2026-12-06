// Package files writes files so that a reader never sees a partial one.
package files

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteIfChanged replaces path with want, unless the file already holds want.
// It writes a temporary file in the same folder and renames it into place.
func WriteIfChanged(path string, want []byte, perm fs.FileMode) error {
	have, err := os.ReadFile(path)
	if err == nil && bytes.Equal(have, want) {
		return nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	// After the rename the temporary file is gone, so Remove fails, as it should.
	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.Write(want); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
