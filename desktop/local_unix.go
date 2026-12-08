//go:build (linux && !android) || (darwin && !ios)

package desktop

import (
	"errors"
	"net"
	"os"
	"path/filepath"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

// listenLocal listens on run/app.sock in the data directory. The folder has
// mode 700 and the socket 600, so only the user's programs can connect. The
// returned function removes the socket file.
func listenLocal(app *pack.App) (net.Listener, func(), error) {
	path := filepath.Join(app.DataDir, "run", "app.sock")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	// A socket left by an app that crashed blocks the listen.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, nil, err
	}
	return listener, func() { _ = os.Remove(path) }, nil
}
