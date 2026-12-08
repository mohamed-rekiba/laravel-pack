package pack

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrNoWindow is the error of Loopback in an app that shows no window with
// no port: in a server, in port mode, or in a console command.
var ErrNoWindow = errors.New("laravel-pack: a loopback sign-in needs the window with no port")

var (
	load func(path string)
	// loopbackWait is how long a loopback address waits for its redirect.
	loopbackWait = 10 * time.Minute
)

// UseLoader gives Loopback the function that loads a path of the app in the
// main window. Only the window with no port calls it.
func UseLoader(loadPath func(path string)) {
	load = loadPath
}

// Loopback opens a loopback address for one OAuth redirect, and returns it as
// the redirect URI, such as http://127.0.0.1:53124/auth/google/callback.
// Google and Microsoft Entra accept such an address for a desktop app, and
// not a deep link.
//
// The address takes one GET of path. It tells the browser that the end user
// can close the tab, loads the path and its query in the window, and closes.
// So the app's own callback route gets the code, with the session of the
// window. The address also closes when no redirect comes in 10 minutes.
// See docs/guide/oauth.md.
func Loopback(path string) (string, error) {
	loadPath := load
	if loadPath == nil {
		return "", ErrNoWindow
	}
	if !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("laravel-pack: the loopback path %q does not start with /", path)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := listener.Addr().String()
	wait := loopbackWait

	done := make(chan struct{})
	var once sync.Once
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The Host check stops a site whose DNS name points at 127.0.0.1.
		if r.Method != http.MethodGet || r.URL.Path != path || r.Host != host {
			http.NotFound(w, r)
			return
		}
		taken := false
		once.Do(func() { taken = true })
		if !taken {
			http.Error(w, "This sign-in is over.", http.StatusGone)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = w.Write([]byte(signedInPage))
		loadPath(r.URL.RequestURI())
		close(done)
	})

	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("laravel-pack: loopback %s: %v", host, err)
		}
	}()
	go func() {
		select {
		case <-done:
		case <-time.After(wait):
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	return "http://" + host + path, nil
}

const signedInPage = `<!doctype html>
<meta charset="utf-8">
<title>Signed in</title>
<p>The sign-in went back to the app. You can close this tab.</p>
`
