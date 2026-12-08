//go:build android || ios

package desktop

import (
	"errors"
	"net"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

// errNotSupported says that laravel-pack has no window on this platform yet.
var errNotSupported = errors.New("laravel-pack has no window on this platform yet")

func listenLocal(*pack.App) (net.Listener, func(), error) { return nil, nil, errNotSupported }
