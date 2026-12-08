# Wails and GTK4 for the Go window

## Status

accepted

## Decision

The window of a Go desktop app uses Wails v3, over the webview of each platform. On Linux, it uses the default stack of Wails: GTK4 and WebKitGTK 6.0. The CLI sets no `gtk3` tag.

## Why

The window uses the webview of each platform, so the app ships no web engine of its own.

We weighed:

- **A Chromium-based browser started with `--app`.** The end user must have Chrome, Edge, or Brave, and the app gets no native window.
- **Electron or Tauri.** Both bring a second runtime and build system: Node for Electron, Rust for Tauri.
- **Wails v3.** A Go library over WebKitGTK, WebView2, and WKWebView. Windows and macOS builds need no CGO. This is the choice.

For Linux, Wails develops GTK4 and WebKitGTK 6.0, and keeps GTK3 behind a tag. Fedora, Debian 12 and later, and Ubuntu 22.04 and later ship WebKitGTK 6.0.

## Cost

- A desktop app for Linux needs CGO and the GTK4 and WebKitGTK 6.0 headers to build, so it builds on Linux only. The end user needs the WebKitGTK 6.0 library.
- It does not run on a Linux release without WebKitGTK 6.0, such as Debian 11.
- Wails is a large dependency. Only the generated file of a desktop app imports it, so a server does not link it.

## Where

- [Architecture: a desktop app](../architecture.md#a-desktop-app)
- `desktop/`
