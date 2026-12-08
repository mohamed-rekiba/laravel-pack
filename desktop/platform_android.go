//go:build android

package desktop

import (
	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// Android holds a place: laravel-pack has no window for Android yet. The
// values say what the host will need: Android WebView serves a custom scheme
// on http, and streams nothing.
const (
	thisPlatform    = config.PlatformAndroid
	pageOrigin      = "http://wails.localhost"
	appOrigin       = "http://wails.localhost"
	dropConditional = true
)

var defaultBinding binding = messageBinding{}

func prepare(*pack.App) error { return errNotSupported }
