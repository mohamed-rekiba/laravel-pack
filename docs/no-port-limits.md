# Limits of the no-port mode

The no-port mode shows the app in the window with no TCP port. See [decision 0013](adr/0013-a-window-with-no-port.md) and [the protocol of the window](window-protocol.md). This page lists what the mode can't do, and what to do instead. Set `port: true` for an app that needs one of these.

Both runtime libraries have the no-port mode. The Rust runtime library has a few more limits, in [The Rust runtime library](#the-rust-runtime-library). See [the support of each platform](window-protocol.md#each-platform).

## Nothing outside the computer reaches the app

The app has no port, so no other computer, and no browser, can call it.

- **Webhooks** from a payment service, a Git host, or any other service can't reach the app. Poll the service, or receive the webhook on a server and have the app fetch it.
- **A link in an email** opens the end user's browser, not the app. Use a deep link: see [Sign-in with OAuth](oauth.md).
- **A program on the same computer** reaches the app only through the local socket, which `localSocket` turns on.

## Reverb needs a port

Reverb, the WebSocket server of Laravel for Go, listens only on TCP. An app that broadcasts through Reverb keeps a port for Reverb. A WebSocket route of the app's own, served by its handler, works with no port.

## Service workers

A service worker can't run on a custom scheme in WebKit, and the bridge refuses its requests on each platform. `navigator.serviceWorker.register` fails with `NotSupportedError`. The app keeps its data in the data directory, and shows notifications through its own code.

## OAuth providers that need a loopback address

Google and Microsoft Entra accept, for a desktop app, a redirect to `http://127.0.0.1:<port>` and not to a custom URL scheme. For these, `pack.Loopback` opens a loopback address for one sign-in, and closes it after the one request. See [Sign-in with OAuth](oauth.md).

## The shim's reach

The bridge puts the shim in each HTML page of the app. These pages get no shim, so they have no cookies of the jar, no page secret, and no WebSocket:

- a frame with `srcdoc`, or a frame or worker from a `blob:` URL;
- a popup of `about:blank` that a script writes into.

A script that sets `location` to an absolute URL of `http://localhost` leaves the app. Use a path, such as `location.assign("/notes")`. The Rust host checks each navigation, so there it works.

## A shared worker is shared within one page

Each worker loads with a token that works once, so the URL of a `SharedWorker` differs for each page. Two pages, or two windows, get two copies of the worker. Use a `BroadcastChannel` to share state between pages.

## Setting `document.cookie` waits

Setting `document.cookie` sends a synchronous request to the bridge, so the next request carries the cookie. The page waits for that request, which takes less than a millisecond. `cookieStore.set` does not wait.

## Errors from the bridge

An error of the bridge itself is plain text, not the app's error page. For example: in Go, a body of more than 1 MiB that a `307` or `308` must send again gets `502` with the text "the request body is too large to send again after a redirect".

## Streams on Linux, on Windows, and in Rust

WebView2 and wry give the page a response from a custom scheme only when it is whole. WebKitGTK streams it, but an open stream can stall after a large write, until the response ends. So these platforms use the message binding.

- A WebSocket and an `EventSource` work, through the message binding.
- A streamed response to the page's `fetch` reaches the page in parts, in lines: see [a body in lines](window-protocol.md#a-body-in-lines). Each part goes through a call into the page, in base64, so a large streamed download is slower than a whole one.
- An HTML page, an XHR, and a worker's `fetch` take no lines: the webview loads a page itself, and the shim can't build the body of an XHR or of a worker's `fetch` from lines. On Windows and in Rust, they arrive whole, when the app ends them. On Linux in Go, WebKitGTK streams them, but a large part can wait until the response ends.

## The Rust runtime library

- **Ticks for the server only.** The window runs the app's ticks with the host `Host::Command("serve")`, not `Host::Server`. A tick with `.when(|host| host.is_server())` does not run in the window. Use `.when(|host| !host.is_worker())` for a tick that runs in the window and on the server.
- **No local socket.** `window.localSocket` stops the build of a Rust app with no port.
- **No loopback sign-in.** `pack.Loopback` is in the Go runtime library only. Use a deep link or the device flow. See [Sign-in with OAuth](oauth.md).
- **No check of the auth pages.** Laravel's `serve` stops when a `#[laravel::auth::page(..)]` handler has a problem. The window's `serve` does not check them, so test the auth pages with `serve` in a browser.
- **A long data directory on Linux and macOS.** A later copy reaches the first one on the Unix socket `storage/window.sock` in the data directory. A socket path has a limit: 108 bytes on Linux, 104 on macOS. With a longer path, the first copy logs that a later copy cannot reach it, and a later copy ends with an error, so a deep link to the open app is lost.
- **Each body in memory.** The bridge reads each response whole before the page gets it, and so does a download before it is saved. A body in lines is the one case where it doesn't: see [streams](#streams-on-linux-on-windows-and-in-rust).

## Upload progress

The webview gives the custom scheme the whole request body at once, so `xhr.upload.onprogress` may go from 0 to 100 in one event.

## The Vite dev server

`npm run dev` serves the frontend from Vite's own port, with hot reload. The no-port mode does not run it. Develop with `go run .` and a browser, and build the window with `laravel-pack build`.
