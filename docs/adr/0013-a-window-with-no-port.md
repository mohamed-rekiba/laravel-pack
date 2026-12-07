# A window with no port

## Status

accepted

## Decision

In desktop mode, the window can show the app with no TCP port. The runtime library hands each request of the window to the app's handler, in the same process, through a bridge on the custom scheme of the webview. This is the no-port mode. The local server of decision 0005 stays as the port mode.

The config chooses the mode for each platform with `port`. `port` is `true` by default on each platform until the conformance suite passes there on a real computer. The same field holds a place for Android and iOS, which have no runtime yet.

## Why

A port on `127.0.0.1` is open to every program on the computer, and to each page in the end user's browser. Decision 0008 closes it with the launch secret, but the port is still there, and a firewall or a security tool may ask the end user about it.

Decision 0010 found that the webview gives a custom scheme less than a web page: it keeps no cookie, does not follow a redirect, sends no `Sec-Fetch-Site`, and has no WebSocket. A prototype on Linux showed that a bridge can do each of these parts for one origin:

| Gap | What the bridge does |
|---|---|
| Cookies | It keeps a cookie jar by the rules of RFC 6265 for one host, and saves it encrypted with the app's key. A script in each page, the shim, gives `document.cookie` and `cookieStore` the same jar. |
| Redirects | It follows a redirect for `fetch` and XHR, and sends a page load to the target. It sends a 307 or 308 body again, up to 1 MiB. |
| CSRF | It sets `Sec-Fetch-Site: same-origin` only on a request from a page of the window, which carries the page secret. |
| WebSocket | The shim runs each WebSocket of the app's origin through the bridge, with the close codes of both sides. |
| Ticks and shutdown | The window runs inside a long-running console command, so the framework runs the app's ticks, and a clean shutdown, as it does for its own server. |

The prototype passed 37 of 37 checks in the window on Linux. The [protocol of the window](../window-protocol.md) says what the bridge, the shim, and each host do, so the Go and the Rust runtime libraries do the same.

We weighed:

- **Keep the port.** It needs nothing new, but leaves the port open.
- **The no-port mode only.** WebView2 can't stream a response on a custom scheme, and other parts are not tested on each platform. A platform where the mode fails would have no window.
- **The no-port mode, with the port mode as the fallback for each platform.** This is the choice.

## Cost

- The bridge does parts of a browser, and each one is code to keep. The [limits of the no-port mode](../no-port-limits.md) list what it can't do.
- Each platform needs its own binding: WebView2 and Android stream nothing on a custom scheme, so the bridge sends the messages of a WebSocket or an event stream through the host's call into the page.
- A program that is not the window reaches the app only through the local socket, which the config turns on.
- Reverb listens only on TCP. An app that uses Reverb keeps a port for it.

## Where

- [Protocol of the window](../window-protocol.md)
- [Limits of the no-port mode](../no-port-limits.md)
- [Configuration: the window](../configuration.md#the-window)
- [Decision 0005](0005-a-local-server-for-the-window.md), [decision 0008](0008-a-launch-secret-for-the-window.md), [decision 0010](0010-no-direct-connection-for-the-window.md)
- `desktop/`, `rust/src/window/`
