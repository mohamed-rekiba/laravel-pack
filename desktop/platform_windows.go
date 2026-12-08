//go:build windows

package desktop

import (
	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/native"
)

// Windows: WebView2 serves the custom scheme as http://wails.localhost, so
// the app origin is the page origin. WebView2 gives the page a response only
// when it is whole, so channels use the message binding.
const (
	thisPlatform = config.PlatformWindows
	pageOrigin   = "http://wails.localhost"
	appOrigin    = "http://wails.localhost"
	// Wails answers 500 for a 304, because WebView2 hangs on a 304 from a
	// custom scheme. With no conditional header, the app sends no 304.
	dropConditional = true
)

var defaultBinding binding = messageBinding{}

// prepare sends the logs to daily files, because a Windows GUI program has no
// console, and registers the deep link scheme for the user.
func prepare(app *pack.App) error {
	if err := native.DefaultEnv(app.DataDir, "LOG_CHANNEL", "daily"); err != nil {
		return err
	}
	if app.Config.DeepLink != nil {
		return registerScheme(app.Config.DeepLink.Scheme, app.Config.Name)
	}
	return nil
}
