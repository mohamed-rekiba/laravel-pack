# Protocol of the window

This document says how the window shows the app in the no-port mode. The Go runtime library and the Rust runtime library both follow it, so an app behaves the same in each. See [decision 0013](adr/0013-a-window-with-no-port.md) for why the mode exists, and [the limits](no-port-limits.md) for what it can't do.

## The parts

| Part | What it is |
|---|---|
| **Host** | The runtime library's code for one webview library: Wails for Go, wry for Rust. It opens the window, serves the custom scheme, and calls into the page. |
| **Bridge** | The code between the webview and the app's handler. It keeps the cookie jar, follows redirects, puts the shim in each page, and runs the channels. |
| **Shim** | A script that the bridge puts first in each page of the app. It gives the page the parts of a browser that a custom scheme lacks. |
| **Binding** | How the bridge sends a channel's messages to the page: as an HTTP stream, or as calls into the page. |
| **Channel** | One WebSocket or one event stream of a page, run through the bridge. |
| **Local socket** | A Unix socket, or a named pipe on Windows, where a local program reaches the app with no port. |

## Origins

The page origin is the origin of the custom scheme. The app origin is the origin that the app sees in each request.

| Runtime and platform | Page origin | App origin | Binding |
|---|---|---|---|
| Go on Linux | `wails://localhost` | `http://localhost` | Messages |
| Go on macOS | `wails://localhost` | `http://localhost` | HTTP stream |
| Go on Windows | `http://wails.localhost` | `http://wails.localhost` | Messages |
| Rust on Linux and macOS | `laravel-pack://localhost` | `http://localhost` | Messages |
| Rust on Windows | `http://laravel-pack.localhost` | `http://laravel-pack.localhost` | Messages |
| Android, iOS | Not built yet | | |

The runtime library sets `APP_URL` to the app origin. The framework builds absolute URLs from the host of the request, so an absolute URL in a page names the app origin. Where the two origins differ, the shim treats a URL of the app origin as a URL of the page origin. See [Absolute URLs](#absolute-urls).

## A request from the page

The bridge makes the request that the app gets:

1. The URL is the app origin and the path and query of the page's request. The bridge removes the worker mark from the query. See [Workers](#workers).
2. The headers are the page's, with these changes:
   - `Cookie` comes from the jar, for the path of the request.
   - `Origin` and `Referer` of the page origin become the app origin.
   - `Sec-Fetch-Site` is `same-origin` when the request carries the page secret, or when `Origin` is the page origin. Else the bridge removes it.
   - The bridge removes `Accept-Encoding`, so the app sends no compressed page. Compression saves nothing inside one process.
   - On Windows, the bridge removes `If-None-Match` and `If-Modified-Since`, because WebView2 can't take a `304` from a custom scheme.
   - The bridge removes the page secret header.
3. `RemoteAddr` is `127.0.0.1:0`.

## The page secret

The bridge makes a random page secret on each start. Only the shim knows it, and the shim sends it in the header `X-Laravel-Pack-Page` with each `fetch` and XHR to the page origin. Inertia sends neither `Origin` nor `Referer`, so the secret is how the bridge knows that a page of the window sent a request.

The shim reaches the page as a script file, `/_laravel-pack/shim.js?t=<token>`. The token is new for each page, and the bridge accepts it once. The answer carries `Cross-Origin-Resource-Policy: same-origin` and `Cache-Control: no-store`. So a frame of another origin can't load the shim and read the secret.

## A page load or a fetch

The bridge must know whether a request loads a page, because a redirect of a page load changes the address of the page. A request loads a page when:

- `Sec-Fetch-Mode` is `navigate`, where the webview sends it; or
- the webview sends no `Sec-Fetch-Mode`, the request carries no page secret, no `X-Inertia`, and no `X-Requested-With`, and `Accept` holds `text/html`.

The shim sends the page secret with each `fetch` and XHR, so the second rule fails only for a request that the shim did not see.

## Cookies

The jar holds the cookies of the one host, by the rules of RFC 6265:

- A cookie is keyed by its name and path. Its path defaults to the folder of the request's path. A request gets only the cookies whose path matches its own, the longest path first.
- A `Domain` other than `localhost` is refused, as a browser refuses a cookie for another site.
- The `__Secure-` and `__Host-` prefixes are checked. The origin counts as secure, so `Secure` is allowed.
- A script can't set an `HttpOnly` cookie, and can't replace one.
- `Max-Age` becomes an expiry. A cookie with a past expiry, or a negative `Max-Age`, is deleted.

The jar saves the cookies that have an expiry to `storage/window-cookies` in the data directory, encrypted with the app's key, with mode `600`. It saves at most once in 2 seconds, and once when the window closes. A cookie with no expiry lives until the app ends.

After each response, the bridge sends the cookies that a script may read in the header `X-Laravel-Pack-Cookies`: URL-escaped JSON, a list of `{"name", "value", "path"}`. The shim keeps this copy. `document.cookie` reads the copy for the page's path. Setting `document.cookie` sends a synchronous `POST /_laravel-pack/cookie?path=<page path>` with the line as the body. `cookieStore` sends the same request with `fetch`. When a cookie changes, the bridge tells each other window, so each copy stays the same.

## Redirects

A response with a `3xx` status and a `Location`:

| Target | Page load | `fetch` or XHR |
|---|---|---|
| The page origin or the app origin | The bridge answers a small page that calls `location.replace` with the target, so the address of the page is the target. | The bridge follows it, up to 10 hops, and then answers `502`. `301`, `302`, and `303` send a `GET` with no body. `307` and `308` send the body again. In Go, the body must be 1 MiB or less, or the bridge answers `502`. |
| Another origin | The link policy applies. See [Links that leave the app](#links-that-leave-the-app). | The response goes to the page as it is. |

The bridge changes `Location` and `X-Inertia-Location` of the app origin to a path, so Inertia stays in the window.

## HTML pages

The bridge puts the shim in each HTML page, as the first element of `<head>`. With no `<head>`, it goes after `<html>`. With neither, it goes after the doctype. So the page never leaves standards mode.

The bridge reads the first 4 KiB of the page to find the place, and streams the rest.

When the app sends a `Content-Security-Policy` with a nonce in `script-src` or `default-src`, the shim's tag carries that nonce. Else the tag needs `'self'`, which a policy for an app's own scripts allows.

## Workers

Before it starts a `Worker` or a `SharedWorker` of the page origin, the shim gets a token from `POST /_laravel-pack/worker`, and adds `_laravel_pack_worker=<token>` to the worker's URL. The bridge accepts the token once. It puts `worker.js` first in that script, so the worker's `fetch` and XHR carry the page secret. The script carries `Cross-Origin-Resource-Policy: same-origin` and `Cache-Control: no-store`, as the shim does. A token of the shim does not load a worker, and a token of a worker does not load the shim.

The bridge refuses each request that carries the `Service-Worker` header, on each platform. Registering a service worker in the shim fails with `NotSupportedError`.

## Channels

A channel is one WebSocket or one event stream of a page, through the bridge. Each WebSocket is a channel. An `EventSource` is a channel on the message binding only: on the HTTP stream binding, the webview streams the event stream itself, and the shim only moves its URL to the page origin.

| Request | What it does |
|---|---|
| `POST /_laravel-pack/ws/open?path=<path>&protocols=<list>&page=<page>` | Opens a WebSocket to the app on `path`, with the jar's cookies and the subprotocols. |
| `POST /_laravel-pack/events/open?path=<path>&page=<page>&lastId=<id>` | Opens an event stream to the app on `path`. `lastId` becomes `Last-Event-ID`. |
| `POST /_laravel-pack/ws/send?id=<id>` | Sends messages. The body is JSON lines: `{"t":"text","d":...}` or `{"t":"binary","d":<base64>}`. |
| `POST /_laravel-pack/ws/close?id=<id>&code=<code>&reason=<reason>` | Closes the WebSocket with the page's code. |
| `POST /_laravel-pack/events/close?id=<id>` | Ends the event stream. |
| `POST /_laravel-pack/page/leave?page=<page>` | Closes each channel of the page with `1001`. The shim sends it on `pagehide`. |

`page` is the token of the page's shim, so it names one page.

Each request needs the page secret, and else gets `403`.

### Lines

The bridge sends the page one JSON line for each event:

| Line | Meaning |
|---|---|
| `{"t":"open","id":"7","protocol":"chat"}` | The channel is open, with the subprotocol that the app chose. |
| `{"t":"text","d":"hello"}` | A text message. |
| `{"t":"binary","d":"aGk="}` | A binary message, in base64. |
| `{"t":"event","d":"...","event":"update","lastId":"3"}` | One event of an event stream. |
| `{"t":"retry","d":"3000"}` | The app's `retry` time of an event stream, in milliseconds. |
| `{"t":"close","code":4001,"reason":"bye"}` | The channel is closed. `1005` means no code, and `1006` means no close frame. An event stream that the app ends closes with `1000`, and `EventSource` tries again after the retry time. |

The bridge joins a fragmented message before it sends the line.

### Bindings

WebKitGTK streams a response from the custom scheme, but an open stream can stall after a large write, so Linux uses messages. `LARAVEL_PACK_BINDING=stream` or `message` picks a binding, for the conformance suite.

- **HTTP stream.** The answer to `open` is a stream of the lines. The webview gives each line to the page as it comes. The page leaving cancels the request, and the WebSocket closes with `1001`.
- **Messages.** The answer to `open` is the `open` line alone. The host sends each later line with a call into the page: `window[hook].deliver(id, line)`. `hook` is a random name for each start, which the bridge puts in the shim, so a page of another site in the window can't take the calls. A line can come before the page has read the `open` line, so the shim keeps it until then. When the page leaves, the shim sends `page/leave`, and the bridge closes the channels of that page with `1001`.

`bufferedAmount` counts the bytes that the page sent and the bridge has not yet acknowledged. The shim batches the messages that wait into one `send` request.

## A body in lines

WebView2 and wry give the page a response from a custom scheme only when it is whole, and WebKitGTK can stall an open stream. On the message binding, a `fetch` of the page can take the rest of a body that is not whole in lines, so a streamed response reaches the page in parts.

1. The shim's `fetch` sends `X-Laravel-Pack-Stream: <page>`. The bridge removes it before the app.
2. The bridge holds the answer while the body comes at once:
   - In Go, until the app flushes. A body over 64 KiB that has not flushed goes on whole.
   - In Rust, while each part comes within 50 ms, up to 64 KiB.
3. A body that ends in that time goes whole, as before. A body with a `Content-Length` is finite, so it goes whole too, as a file does. Else the bridge answers with what it has, and `X-Laravel-Pack-Body: <id>`, with no `Content-Length`.
4. The host sends each later part as `{"t":"data","b":<base64>}`, and the end as `{"t":"close","code":1000}`. Another code means the body broke off, and the page's read fails.
5. The shim gives the page a `Response` whose body is the first part, then each `data` line. It keeps the `url`, `redirected` and `status` of the answer.

| Request | What it does |
|---|---|
| `POST /_laravel-pack/body/close?id=<id>&code=1000` | Ends the body: the page cancelled its reader, or aborted the fetch. The app's request ends. |

The page leaving, and the app stopping, end the body too, as a channel. Only the page's `fetch` takes a body in lines: an XHR, a page load, and a worker's `fetch` get the whole response.

## Absolute URLs

Where the page origin and the app origin differ, the shim changes a URL of the app origin to the page origin in:

- `fetch`, XHR, `WebSocket`, `EventSource`, and `window.open`;
- a click on a link, and a form that is sent.

A script that sets `location` to an absolute URL of the app origin is outside the shim's reach. The Rust host checks each navigation, so there it works. See [the limits](no-port-limits.md).

## Links that leave the app

`window.externalLinks` in the config sets the policy for a link, a redirect, or `window.open` to another origin:

| Value | What happens |
|---|---|
| `"browser"` (default) | The host opens the URL in the end user's browser. A page load answers `204`, so the window stays on its page. |
| `"window"` | The window goes to the URL. |

A link of the page origin with `target="_blank"`, a click on such a link with Ctrl, Cmd, or Shift held, or `window.open` of the page origin, opens a new window of the app.

## Downloads

The bridge saves a file, and the page stays where it is, in two cases:

- A page load gets a `2xx` response with `Content-Disposition: attachment`. The file name is the `filename` of the header, else the last part of the path.
- A link with the `download` attribute is clicked. The webview does not save a response of a custom scheme, so the shim posts the link's path to `/_laravel-pack/download`. The bridge sends the app a `GET` of that path, and saves any `2xx` answer. The file name is the value of the `download` attribute, else the `filename` of the header, else the last part of the path.

The host asks the end user where to save the file, and the bridge writes the body there. When the end user cancels, the bridge drops the body.

## Local socket

With `localSocket` on, the app also listens on:

| Platform | Where | Who can connect |
|---|---|---|
| Linux, macOS | `run/app.sock` in the data directory | The user: the folder has mode `700`, and the socket `600`. |
| Windows | `\\.\pipe\<identifier>-<SID>`, with the user's SID, because pipe names are the same for each user | The user: the pipe's ACL gives access to the user's SID alone. |

A request on the local socket goes to the app's handler with the host `localhost`, with no bridge. It carries no page secret, so it gets no `Sec-Fetch-Site`.

## Deep links

`deepLink.scheme` in the config registers a URL scheme for the app, such as `notes`. The OS starts the app, or sends the URL to the copy that runs, for a URL such as `notes://auth/callback?code=1`. The window loads the path and query, `/auth/callback?code=1`, as a page load. See [Sign-in with OAuth](oauth.md).

This holds in each mode, with a port or without, in both runtime libraries. One copy of the app runs at a time: a later copy gives its deep link to the first one and ends. Go uses the single-instance lock of Wails. Rust uses a lock file and a local socket or named pipe in the data directory: see [the Rust runtime library](rust.md). With a port, the first window opens on `/_laravel-pack/open`, which sets the launch cookie and then redirects to the path of the deep link.

| Platform | Where the scheme is registered |
|---|---|
| Linux | `MimeType=x-scheme-handler/<scheme>` in the desktop entry |
| macOS | `CFBundleURLTypes` in the app bundle's `Info.plist` |
| Windows | `HKEY_CURRENT_USER\Software\Classes\<scheme>`, which the app writes on start |

## Loopback sign-in

`pack.Loopback(path)` opens an address on `127.0.0.1`, on a free port, and returns `http://127.0.0.1:<port><path>`. The address answers one `GET` of the path whose `Host` is the address. It answers the browser with a page that says to close the tab, loads the path and query in the main window as a page load, and closes. Any other request gets `404`. With no such request in 10 minutes, the address closes. See [Sign-in with OAuth](oauth.md).

The window with no port gives `pack` the function that loads a path. In any other mode, `pack.Loopback` returns `pack.ErrNoWindow`.

## The life of the window

The Go window runs inside the console command `laravel-pack:window`. The command is long-running and has ticks, so the framework runs the app's ticks while the window is open.

When the window closes, or the process gets `SIGINT` or `SIGTERM`:

1. The bridge ends each channel at once: a WebSocket closes with `1001`, and an event stream ends.
2. The bridge gives the other requests the shutdown timeout, `SERVER_SHUTDOWN_TIMEOUT`, and then cancels them.
3. The jar saves the cookies.
4. The local socket stops and its file is removed.
5. The framework waits for background work and runs the ticks that run on shutdown.

## Each platform

| Platform | Go runtime | Rust runtime |
|---|---|---|
| Linux | Tested: the conformance suite passes. | Built, not verified. `rust/examples/window.rs` passes in a real window. |
| macOS | Built, not verified. | Built, not verified. |
| Windows | Built, not verified. | Built, not verified. |
| Android | A placeholder: `port: false` stops the build. | A placeholder. |
| iOS | A placeholder: `port: false` stops the build. | A placeholder. |

`port` stays `true` by default on a platform that is not verified. `check` warns when the config sets `port: false` for one.
