# A window with a port, or with none

## Status

accepted

## Decision

A desktop app shows its window in one of two modes, which `port` in the config chooses for each platform:

- **The port mode**, the default. The app's server listens on a free port of `127.0.0.1`, and the window loads it. A launch secret, made on each start, guards the server: a middleware refuses each request without it. The same middleware answers the ready check on `/_laravel-pack/ready`, so the window opens with no route of the app.
- **The no-port mode.** The window loads a custom scheme, and a bridge hands each request to the app's handler in the same process. No TCP port is open.

## Why

A port on `127.0.0.1` is open to every program on the computer, and to each page in the end user's browser. The launch secret closes it to them, but the port is still there, and a firewall may ask the end user about it. With no port, only the window reaches the app.

The webview gives a custom scheme less than a web page: it keeps no cookie, does not follow a redirect, sends no `Sec-Fetch-Site`, and has no WebSocket. The bridge and a script in each page, the shim, do each of these for the app's one origin. The [protocol of the window](../window-protocol.md) says what each part does, so the Go and the Rust runtime libraries do the same.

The no-port mode is a choice for each platform, and not the default, because it is verified only where its conformance suite passes on a real computer.

We weighed:

- **The port mode only.** Nothing new to keep, but the port stays open.
- **The no-port mode only.** A platform where the mode fails would have no window.
- **Both, chosen for each platform.** This is the choice.

## Cost

- The bridge does parts of a browser, and each part is code to keep. [The limits](../guide/limits.md) list what the no-port mode can't do.
- WebView2 and wry stream nothing on a custom scheme, so the bridge sends the messages of a channel through calls into the page.
- In the no-port mode, a program that is not the window reaches the app only through the local socket, which the config turns on.
- Reverb listens only on TCP. An app that uses Reverb keeps a port for it.

## Where

- [The guide: desktop apps](../guide/desktop-apps.md)
- [The protocol of the window](../window-protocol.md)
- `desktop/`, `rust/src/window/`, `rust/src/launch.rs`
