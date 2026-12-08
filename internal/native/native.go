// Package native holds the parts of a desktop app that do not need Wails, so
// they build and test without CGO.
package native

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"

	"github.com/mohamed-rekiba/laravel-pack/internal/files"
)

// FreePort returns a TCP port on 127.0.0.1 that no program listens on.
func FreePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	return port, listener.Close()
}

// WaitUntilUp returns when the server answers url with a 2xx status, or
// with an error after 30 seconds or when ctx ends. url is the ReadyPath of
// the server, which the launch secret answers, so it sends the secret.
func WaitUntilUp(ctx context.Context, url string, launch LaunchSecret) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		req.Header.Set(LaunchHeader, launch.Value())
		if res, err := http.DefaultClient.Do(req); err == nil {
			_ = res.Body.Close()
			if res.StatusCode >= 200 && res.StatusCode < 300 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the server did not answer on %s: %w", url, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// DefaultEnv sets name to value in the process environment, unless the
// environment or dir/.env already sets it.
func DefaultEnv(dir, name, value string) error {
	env := config.ReadEnv(dir)
	if err := env.Err(); err != nil {
		return err
	}
	if _, ok := env.Lookup(name); ok {
		return nil
	}
	return os.Setenv(name, value)
}

// Entry is a Linux desktop entry. Wayland compositors take a window's icon
// from the entry whose file name matches the window's app ID; GTK cannot
// send the icon itself.
type Entry struct {
	// ID is the app ID and the file name, without .desktop.
	ID         string
	Name       string
	Comment    string
	Exec       string
	Categories []string
	Icon       []byte
	// Schemes are the URL schemes that open the app, such as notes for
	// notes://auth/callback.
	Schemes []string
}

// Install writes the icon and the entry under dataHome, the XDG data folder of
// the user. The icon path in the entry is absolute, so no icon cache needs a
// refresh.
func (e Entry) Install(dataHome string) error {
	iconPath := filepath.Join(dataHome, "icons", "hicolor", "512x512", "apps", e.ID+".png")
	if err := files.WriteIfChanged(iconPath, e.Icon, 0o644); err != nil {
		return err
	}
	return files.WriteIfChanged(filepath.Join(dataHome, "applications", e.ID+".desktop"), e.Render(iconPath), 0o644)
}

// Render returns the entry, with icon as its Icon: a path, or a name in the icon
// theme.
func (e Entry) Render(icon string) []byte {
	lines := []string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=" + e.Name,
		"Exec=" + execArg(e.Exec) + execURL(e.Schemes),
		"Icon=" + icon,
		"StartupWMClass=" + e.ID,
		"Terminal=false",
	}
	if e.Comment != "" {
		lines = append(lines, "Comment="+e.Comment)
	}
	if len(e.Categories) > 0 {
		lines = append(lines, "Categories="+strings.Join(e.Categories, ";")+";")
	}
	if len(e.Schemes) > 0 {
		var types []string
		for _, scheme := range e.Schemes {
			types = append(types, "x-scheme-handler/"+scheme)
		}
		lines = append(lines, "MimeType="+strings.Join(types, ";")+";")
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// execURL is the %u code that passes the URL of a deep link to the app, when
// the entry registers a scheme.
func execURL(schemes []string) string {
	if len(schemes) == 0 {
		return ""
	}
	return " %u"
}

// execArg quotes one Exec argument by the desktop entry rules: double quotes
// around it, a backslash before ", `, $ and \, and %% for %.
func execArg(arg string) string {
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(arg)
	return `"` + strings.ReplaceAll(quoted, "%", "%%") + `"`
}

// Installed reports whether an OS package installed the entry for id, in one
// of the system data folders.
func Installed(id string) bool {
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(dirs) {
		if _, err := os.Stat(filepath.Join(dir, "applications", id+".desktop")); err == nil {
			return true
		}
	}
	return false
}

// DataHome returns XDG_DATA_HOME, or its default ~/.local/share.
func DataHome() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}
