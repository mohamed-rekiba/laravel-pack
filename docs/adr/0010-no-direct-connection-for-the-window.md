# No direct connection for the window

## Status

superseded by 0013

## Decision

The window keeps loading the app from its local server, as decision 0005 says. The runtime library does not hand the window's requests straight to the app's HTTP handler, and the config has no field to choose that.

## Why

Both frameworks expose the app as a handler: `App.ServeHTTP` in Laravel for Go, and `Application::into_router()` in Laravel for Rust. Wails can pass each request of the window to an `http.Handler` through `AssetOptions.Handler`, on the custom scheme `wails://localhost` on Linux and macOS. That would open no port.

On Linux, with WebKitGTK 6.0, a Laravel for Go app served that way gives these results in the window:

| Check | Result |
|---|---|
| The app sets the session and `XSRF-TOKEN` cookies | The webview drops them: no request sends a cookie back. |
| The session holds a value between requests | No. |
| A form post | `419`: there is no session, and the webview sends no `Sec-Fetch-Site` header. |
| A redirect, from `fetch` or from a page | The webview does not follow it. A page stops on the `302`. |
| A streamed response | Works: the chunks arrive as the app writes them. |
| A WebSocket | Fails: the Wails asset server answers `501` to each one. |

A cookie jar in Go, and a `Sec-Fetch-Site` header added to each request from the app's own origin, make sessions and form posts work. Redirects still fail, and Inertia sends a redirect after each form. Each fix copies a part of the browser into the runtime library, and WebSockets have no fix. The local server needs none of this.

Laravel for Rust would use wry, which serves a custom scheme through the same WebKitGTK API on Linux, so it would meet the same limits.

## Cost

- The app's server listens on a port while the window is open, so the launch secret of decision 0008 stays.
- A later version of WebKitGTK, WKWebView, or Wails may store cookies and follow redirects on a custom scheme. Then this decision is worth checking again.
- These results are from Linux only. Windows, where Wails uses `http://wails.localhost`, is not tested.

## Where

- [Architecture: desktop mode](../architecture.md#desktop-mode)
- [Decision 0005](0005-a-local-server-for-the-window.md), [decision 0008](0008-a-launch-secret-for-the-window.md)
- `desktop/`
