# A launch secret for the window

## Status

superseded by 0014

## Decision

In desktop mode, the app's server answers only the window. On each start, the runtime library makes a random launch secret, and a middleware refuses each request that does not carry it.

## Why

The app's server listens on `127.0.0.1`, so any program on the same computer can call it. See [decision 0005](0005-a-local-server-for-the-window.md). A page in the end user's browser can also send requests to it.

We weighed:

- **Hand the app's HTTP handler to Wails, with no port.** The framework's `App` is an `http.Handler`, but its server also runs the scheduled ticks, a clean shutdown, and a request context that a handler alone does not get. The webview would also load the app from a custom scheme, where cookies and WebSockets do not work the same on each platform.
- **A launch secret.** The server stays as it is. Only the window knows the secret, because the runtime library keeps it in memory and gives it only to the window.

The window opens `/_laravel-pack/open?secret=<launch secret>`. The middleware sets the launch secret in a cookie with `HttpOnly` and `SameSite=Strict`, and sends the window to `/`. Each later request must carry that cookie, or the header `X-Laravel-Pack-Secret`, which the ready check on `/up` sends. The middleware compares the secret in constant time, and answers any other request with 403.

## Cost

- A link that the app opens in the end user's browser, and not in the window, gets 403. An app that needs this must send the end user to a URL outside the app.
- The launch secret is in the URL of the first page of the window, once. The webview keeps it in its history until the window closes.

## Where

- [Architecture: desktop mode](../architecture.md#desktop-mode)
- [Securing an app](../securing-an-app.md#the-running-app)
- `desktop/`, `internal/native`
