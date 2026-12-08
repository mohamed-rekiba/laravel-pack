//go:build darwin && !ios

package desktop

import (
	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// macOS: WKWebView serves the custom scheme as wails://localhost, and streams
// a response to the page as the bridge writes it.
const (
	thisPlatform    = config.PlatformMacOS
	pageOrigin      = "wails://localhost"
	appOrigin       = "http://localhost"
	dropConditional = false
)

var defaultBinding binding = streamBinding{}

// prepare does nothing: the app bundle holds the icon, and its Info.plist
// registers the deep link scheme.
func prepare(*pack.App) error { return nil }
