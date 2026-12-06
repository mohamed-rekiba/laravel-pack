# Wails for the window

## Status

accepted

## Decision

Desktop mode opens the window with Wails v3, and points it at the app's server on `127.0.0.1`.

## Why

The window has to use the webview of each platform, so the app does not ship a web engine of its own.

We weighed:

- **A Chromium-based browser started with `--app`.** No new dependency, but the end user must have Chrome, Edge, or Brave, and a new profile on each start loses every login.
- **Electron or Tauri.** Both ship a second runtime: Node for Electron, Rust for Tauri. The app would need two languages and two build systems.
- **Wails v3.** A Go library over WebKitGTK, WebView2, and WKWebView. It opens a window from Go, and its window can load any URL. Windows and macOS builds need no CGO.

## Cost

- Desktop mode on Linux needs CGO and the WebKitGTK headers at build time, and the WebKitGTK library at run time.
- Wails is a large dependency. Only the generated file of desktop mode imports it, so embed mode does not link it.
- On Linux, Wails does not keep cookies after the app closes, so an end user logs in again on each start.

## Where

- [Architecture: desktop mode](../architecture.md#desktop-mode)
- `desktop/`
