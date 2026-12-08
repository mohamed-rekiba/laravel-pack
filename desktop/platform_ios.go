//go:build ios

package desktop

import (
	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// iOS holds a place: laravel-pack has no window for iOS yet. WKWebView serves
// the custom scheme as on macOS.
const (
	thisPlatform    = config.PlatformIOS
	pageOrigin      = "wails://localhost"
	appOrigin       = "http://localhost"
	dropConditional = false
)

var defaultBinding binding = streamBinding{}

func prepare(*pack.App) error { return errNotSupported }
