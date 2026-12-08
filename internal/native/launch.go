package native

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

const (
	// LaunchCookie holds the launch secret in the window.
	LaunchCookie = "laravel_pack_launch"
	// LaunchHeader carries the launch secret for a client that is not the
	// window.
	LaunchHeader = "X-Laravel-Pack-Secret"

	// ReadyPath is the path that the window polls before it opens. The
	// launch secret answers it, so the check needs no route of the app.
	ReadyPath = "/_laravel-pack/ready"

	openPath = "/_laravel-pack/open"
)

// LaunchSecret is a global middleware that answers only the window: each
// request must carry the secret that the runtime library made on this start.
// The window opens OpenPath once, which sets the secret in a cookie.
type LaunchSecret struct {
	secret string
}

// NewLaunchSecret makes a launch secret of 32 random bytes.
func NewLaunchSecret() (LaunchSecret, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return LaunchSecret{}, err
	}
	return LaunchSecret{hex.EncodeToString(b)}, nil
}

// Value is the launch secret.
func (l LaunchSecret) Value() string { return l.secret }

// OpenPath is the first path that the window loads. It holds the secret,
// and next, the path of the app that the window goes to.
func (l LaunchSecret) OpenPath(next string) string {
	return openPath + "?" + url.Values{"secret": {l.secret}, "next": {next}}.Encode()
}

// Handle answers 403 to a request without the launch secret. A request for
// OpenPath with the secret gets the cookie and a redirect to its next path,
// when that is a path of the app, else to /. A request for ReadyPath with
// the secret in LaunchHeader gets 204.
func (l LaunchSecret) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path == openPath {
		if !l.matches(r.URL.Query().Get("secret")) {
			return web.Abort(http.StatusForbidden)
		}
		return web.Redirect(appPath(r.URL.Query().Get("next"))).WithCookie(&http.Cookie{
			Name:     LaunchCookie,
			Value:    l.secret,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
	}
	if r.URL.Path == ReadyPath {
		if !l.matches(r.Header.Get(LaunchHeader)) {
			return web.Abort(http.StatusForbidden)
		}
		return web.NoContent()
	}
	if l.matches(r.Header.Get(LaunchHeader)) || l.matches(r.CookieValue(LaunchCookie)) {
		return next(r)
	}
	return web.Abort(http.StatusForbidden)
}

// appPath returns next when it is a path of the app, which starts with one
// "/", so the redirect stays on the app's origin. Else it returns "/".
func appPath(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return "/"
	}
	return next
}

func (l LaunchSecret) matches(value string) bool {
	return value != "" && subtle.ConstantTimeCompare([]byte(value), []byte(l.secret)) == 1
}
