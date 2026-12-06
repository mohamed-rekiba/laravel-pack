# A local server for the window

## Status

accepted

## Decision

In desktop mode, the app's server listens on `127.0.0.1` on a free port, and the window loads `http://127.0.0.1:<port>`.

## Why

We weighed:

- **Hand the app's HTTP handler to Wails**, so the window loads pages with no port at all. The framework starts its own server, and does not expose a handler that runs without it. The window would also use a custom scheme, which changes how cookies and `APP_URL` work.
- **A local server.** The app runs as it does on a server. Cookies, sessions, and redirects work as they do in a browser.

## Cost

- Other programs on the same computer can reach the app's server while it runs.
- The port changes on each start. Cookies do not depend on the port, but storage in the page, such as `localStorage`, does: it starts empty on each start.

## Where

- [Architecture: desktop mode](../architecture.md#desktop-mode)
- `desktop/`
