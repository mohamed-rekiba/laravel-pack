//go:build linux && !android

package desktop

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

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

// cookieStoreJS replaces cookieStore in a port-mode window: WebKitGTK's own
// cookieStore stores nothing.
//
//go:embed cookiestore.js
var cookieStoreJS string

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

// preparePort readies WebKit for port-mode windows. It runs before the first
// window opens.
func preparePort(id string) {
	application.InvokeSync(func() { addCookieStore(cookieStoreJS) })
	keepCookies(id)
}

// keepCookies makes WebKit keep its cookies in the file "cookies" of its data
// folder, the file that the Rust runtime library uses too. WebKit keeps them
// in memory only by default, so a port-mode window lost the session of the
// app on each start.
func keepCookies(id string) {
	dataHome, err := native.DataHome()
	if err != nil {
		log.Print(err)
		return
	}
	// The folder is private: the cookie file holds the app's session.
	dir := filepath.Join(dataHome, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Print(err)
		return
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		log.Print(err)
		return
	}
	application.InvokeSync(func() { persistCookies(filepath.Join(dir, "cookies")) })
}
