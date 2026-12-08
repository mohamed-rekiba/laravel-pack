package desktop

import (
	"context"
	"net"
	"net/http"
	"time"
)

// serveLocal serves the app on the local socket, for programs on the same
// computer. A request there carries no page secret, so the app sees it as a
// request from another site. It returns a function that stops the server,
// gives the requests still running timeout to finish, and calls cleanup.
func serveLocal(app http.Handler, host string, listener net.Listener, cleanup func()) func(time.Duration) {
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The framework answers only the host of APP_URL.
			r.Host = host
			r.RemoteAddr = "127.0.0.1:0"
			r.Header.Del("Sec-Fetch-Site")
			app.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = srv.Serve(listener) }()
	return func(timeout time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			_ = srv.Close()
		}
		cleanup()
	}
}
