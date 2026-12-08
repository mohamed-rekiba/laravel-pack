# The launch secret answers the ready check

## Status

accepted

## Decision

In desktop mode, the app's server answers only the window. On each start, the runtime library makes a random launch secret, and a middleware refuses each request that does not carry it. The same middleware answers the ready check on `/_laravel-pack/ready`, so the window opens with no route of the app.

This keeps the launch secret of [decision 0008](0008-a-launch-secret-for-the-window.md), and moves its ready check from `/up` to a path of the middleware.

## Why

Decision 0008 had the window wait for `/up`. The framework answers `/up` only when the app sets a health route: `Routes.Health` in Go, `.health("/up")` in Rust. An app with no health route got 403 from the middleware, and the window did not open. The runtime library must not ask the app for a route that only the window needs.

We weighed:

- **Take any answer on `/up` below 500.** An app with no route answers 404, so the window opens. But another program on the port also answers, and the check still names a route of the app.
- **A path of the middleware.** The runtime library adds the middleware to each app, first in the global stack, so the middleware answers before routing. The path exists in each app, and only a server with this start's secret answers it.

The window opens `/_laravel-pack/open?secret=<launch secret>`. The middleware sets the launch secret in a cookie with `HttpOnly` and `SameSite=Strict`, and sends the window to `/`, or to the path of a deep link. Each later request must carry that cookie, or the header `X-Laravel-Pack-Secret`. The ready check sends the header to `/_laravel-pack/ready`, and the middleware answers 204. The middleware compares the secret in constant time, and answers any other request with 403.

## Cost

- A link that the app opens in the end user's browser, and not in the window, gets 403. An app that needs this must send the end user to a URL outside the app.
- The launch secret is in the URL of the first page of the window, once. The webview keeps it in its history until the window closes.
- The app can't use a route on `/_laravel-pack/ready`, or `/_laravel-pack/open`.

## Where

- [Architecture: desktop mode](../architecture.md#desktop-mode)
- [Securing an app](../securing-an-app.md#the-running-app)
- [The Rust runtime library](../rust.md)
- `desktop/desktop.go`, `internal/native/launch.go`, `rust/src/launch.rs`, `rust/src/window/port.rs`
