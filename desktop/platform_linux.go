//go:build linux && !android

package desktop

import (
	"os"

	pack "github.com/mohamed-rekiba/laravel-pack"
	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/native"
)

// Linux: WebKitGTK serves the custom scheme as wails://localhost. It streams a
// response to the page, but an open stream can stall after a large write, so
// channels use the message binding.
const (
	thisPlatform = config.PlatformLinux
	pageOrigin   = "wails://localhost"
	appOrigin    = "http://localhost"
	// WebKitGTK takes a 304 from the custom scheme.
	dropConditional = false
)

var defaultBinding binding = messageBinding{}

// prepare writes a desktop entry for a raw binary, so the window gets its
// icon. An OS package installs the entry for every user, so then it does
// nothing.
func prepare(app *pack.App) error {
	id := app.Config.Identifier
	if native.Installed(id) {
		return nil
	}
	dataHome, err := native.DataHome()
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	categories := []string{"Utility"}
	if app.Config.Linux != nil && len(app.Config.Linux.Categories) > 0 {
		categories = app.Config.Linux.Categories
	}
	entry := native.Entry{
		ID:         id,
		Name:       app.Config.Name,
		Comment:    app.Config.Description,
		Exec:       executable,
		Categories: categories,
		Icon:       app.Icon,
	}
	if app.Config.DeepLink != nil {
		entry.Schemes = []string{app.Config.DeepLink.Scheme}
	}
	return entry.Install(dataHome)
}
