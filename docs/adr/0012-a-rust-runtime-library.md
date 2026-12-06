# A Rust runtime library

## Status

accepted

## Decision

laravel-pack ships a second runtime library, the crate `laravel-pack` in `rust/`, for Laravel for Rust apps. It does what the Go runtime library does: it applies the env defaults, keeps `APP_KEY` in the keychain, writes the embedded assets to the data directory, serves the app on a free port of `127.0.0.1`, checks the launch secret, and in desktop mode opens a window with wry and tao. The same CLI builds both kinds of app from the same `laravel-pack.json`.

## Why

A Laravel for Rust app has the same needs as a Laravel for Go app: it reads `public/`, `resources/`, and `storage/` from disk, and it needs a server to run. One CLI and one config for both keeps one way to ship an app.

- **wry and tao.** They are the webview and the window crates of Tauri. wry uses WebView2 on Windows and WKWebView on macOS, as Wails does. On Linux, wry 0.58 uses GTK3 and WebKitGTK 4.1, not GTK4 and WebKitGTK 6.0 as the Go runtime library does. Tauri itself brings its own build tool, config file, and bundler, which would compete with laravel-pack's.
- **A local server.** The window loads the app from its port, as [decision 0005](0005-a-local-server-for-the-window.md) says. wry serves a custom scheme through WebKitGTK's custom scheme API, as Wails does, so we expect the limits that [decision 0010](0010-no-direct-connection-for-the-window.md) found. We did not probe wry itself.
- **A generated file for the assets.** laravel-rust's `embed!` gives an app no way to list the embedded files, so the runtime library cannot write them to disk from it. The CLI writes `src/laravelpack_gen.rs`, which lists each file of `public/build` with `include_bytes!`, as the Go CLI writes `laravelpack_gen.go`. See [decision 0001](0001-a-generated-file-joins-the-app.md).
- **The same steps as Go.** The order of the steps, the data directory, the env defaults, the keychain entry, and the launch secret follow [Architecture](../architecture.md), so an app behaves the same in both languages.

## Cost

- Two runtime libraries to keep in step. A change to the behavior of one needs the same change in the other, and the tests of each check it.
- The Rust crate has its own releases on crates.io. The CLI warns when an app requires a release of the crate other than its own, as it does for Go.
- Laravel for Rust stops its server on a signal. When the end user closes the window, the process ends, and a request that still runs is cut off.
- A Rust desktop app for Linux needs GTK3 and WebKitGTK 4.1: their headers on the developer's computer, and their libraries on the end user's. The `.deb` and `.rpm` of a Rust app depend on those, not on the GTK4 and WebKitGTK 6.0 of a Go app.
- A Rust desktop app for Linux builds only on Linux, as in Go. For Windows and macOS, a desktop build of a Rust app needs the target's toolchain on the developer's computer. The CLI says which cross-builds it cannot do.

## Where

- [Rust apps](../rust.md)
- [Architecture](../architecture.md)
- `rust/`, `cmd/laravel-pack`
