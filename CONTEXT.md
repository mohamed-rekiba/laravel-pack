# Word list

One word for each thing. Use the term in bold. Do not use the words after
_Avoid_ for the same thing.

**laravel-pack**
The project: the runtime library and the CLI together.
_Avoid_: the packager, the toolkit

**App**
The Laravel for Go application that laravel-pack builds.
_Avoid_: webapp, website

**Developer**
The person who builds the app with laravel-pack.
_Avoid_: author

**End user**
The person who installs and runs the built app.
_Avoid_: customer, client

**Config**
The file `laravel-pack.json` in the root of the app. It says what to build.
_Avoid_: settings file

**CLI**
The `laravel-pack` command. It reads the config and builds the targets.
_Avoid_: packager, builder

**Runtime library**
The Go package `pack` that the app imports. It runs inside the built app.
_Avoid_: SDK, plugin

**Generated file**
The Go file `laravelpack_gen.go` that the CLI writes into the app before each build. It embeds the config, the app icon, the env file, and, when `assets.embed` is `true`, the assets folder.
_Avoid_: stub, glue code

**Server**
An app whose config has no `window` block. It serves the app over HTTP, as the framework does.
_Avoid_: embed mode, server mode

**Desktop app**
An app whose config has a `window` block. It also shows the app in a window on the end user's computer.
_Avoid_: desktop mode

**Assets folder**
The folder of the built frontend and the other files of `public/`, which `assets.dir` names. By default it ships next to the binary.
_Avoid_: static folder

**Embedded assets**
The assets folder, held inside the binary when `assets.embed` is `true`.
_Avoid_: bundled assets

**Window**
The native window that shows a desktop app.
_Avoid_: frame

**Webview**
The web engine of the operating system that draws the app inside the window: WebKitGTK on Linux, WebView2 on Windows, and WKWebView on macOS.
_Avoid_: browser engine

**Platform**
An operating system that laravel-pack builds for: Linux, Windows, or macOS. Android and iOS have a place in the config, and no runtime yet.
_Avoid_: target OS

**Target**
One output for one platform, such as an `.exe`, a `.deb`, or a `.zip`.
_Avoid_: artifact, output type

**Output folder**
The folder where the CLI writes every target: `dist/` by default.
_Avoid_: release folder

**OS package**
A `.deb` or `.rpm` file that the package manager of Linux installs.

**App bundle**
The `.app` folder that macOS runs as one app.

**Identifier**
The reverse domain name of the app, such as `com.example.notes`. macOS, Linux, and the OS packages use it.
_Avoid_: bundle ID, package name

**Slug**
The short name of the app, such as `notes`. It names the binary, the data directory, and the files in the output folder.
_Avoid_: short name

**App icon**
The square PNG that the config names. The CLI makes the icon of each platform from it.
_Avoid_: logo

**Data directory**
The folder on the end user's computer where the app keeps its `.env`, `public/`, and `storage/`.
_Avoid_: app folder

**Desktop entry**
The `.desktop` file that lists the app in the Linux app menu and gives the window its icon.
_Avoid_: launcher file

**Env defaults**
The settings that are not secret, in the `env` field of the config: an object, or the path of a file in the `.env` format. The generated file embeds them.
_Avoid_: embedded env, baked env

**Keychain**
The store of secrets of the operating system: Keychain on macOS, Credential Manager on Windows, and the Secret Service on Linux.
_Avoid_: keyring, vault

**Launch secret**
The random value that the runtime library makes on each start of a desktop app. Only the window knows it.
_Avoid_: session token, window token

**Sign command**
The command in the config that the CLI runs to sign each `.exe` or app bundle.
_Avoid_: signing hook

**Port mode**
A desktop app with the app's server on a port of `127.0.0.1`, which the window loads.
_Avoid_: server mode, TCP mode

**No-port mode**
A desktop app with no port: the window hands each request to the app's handler in the same process.
_Avoid_: scheme mode, portless mode, direct mode

**Bridge**
The code between the webview and the app's handler in the no-port mode.
_Avoid_: proxy, adapter

**Shim**
The script that the bridge puts first in each page of the app.
_Avoid_: polyfill, injected script

**Page secret**
The random value that the shim sends with each request, so the bridge knows that a page of the window sent it.
_Avoid_: CSRF token

**Host**
The runtime library's code for one webview library: Wails for Go, wry for Rust.
_Avoid_: backend, driver

**Binding**
How the bridge sends the messages of a channel to the page: as an HTTP stream, or as calls into the page.
_Avoid_: transport

**Channel**
One WebSocket or one event stream of a page, through the bridge.
_Avoid_: tunnel, pipe

**Local socket**
A Unix socket, or a named pipe on Windows, where a program on the same computer reaches the app with no port.
_Avoid_: IPC socket

**Deep link**
A URL of the app's own scheme, such as `notes://auth/callback`, which the OS gives to the app, and which the window loads as a page of the app.
_Avoid_: custom URL, protocol handler

**Loopback sign-in**
An OAuth sign-in whose redirect goes to an address on `127.0.0.1` that the app opens for one request.
_Avoid_: localhost server, callback server

**Conformance suite**
The lab app in `testdata/lab` and its checks, which say whether the no-port mode works on a platform.
_Avoid_: lab tests, e2e
