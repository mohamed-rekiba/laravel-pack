package native

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"

	"go.laravel.com/web"
)

const (
	// LaunchCookie holds the launch secret in the window.
	LaunchCookie = "laravel_pack_launch"
	// LaunchHeader carries the launch secret for a client that is not the
	// window.
	LaunchHeader = "X-Laravel-Pack-Secret"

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

// OpenPath is the first path that the window loads. It holds the secret.
func (l LaunchSecret) OpenPath() string { return openPath + "?secret=" + l.secret }

// Handle answers 403 to a request without the launch secret. A request for
// OpenPath with the secret gets the cookie and a redirect to /.
func (l LaunchSecret) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path == openPath {
		if !l.matches(r.URL.Query().Get("secret")) {
			return web.Abort(http.StatusForbidden)
		}
		return web.Redirect("/").WithCookie(&http.Cookie{
			Name:     LaunchCookie,
			Value:    l.secret,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
	}
	if l.matches(r.Header.Get(LaunchHeader)) || l.matches(r.CookieValue(LaunchCookie)) {
		return next(r)
	}
	return web.Abort(http.StatusForbidden)
}

func (l LaunchSecret) matches(value string) bool {
	return value != "" && subtle.ConstantTimeCompare([]byte(value), []byte(l.secret)) == 1
}
