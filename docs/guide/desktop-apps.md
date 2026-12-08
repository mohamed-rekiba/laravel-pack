# Desktop apps

An app whose config has a `window` block is a desktop app. It opens the app in a native window on the end user's computer, through the webview of the operating system. The end user needs no browser and no terminal.

```json
{
  "icon": "resources/images/app-icon.png",
  "window": {
    "title": "Notes",
    "width": 1280,
    "height": 800
  }
}
```

`"window": {}` takes each default. A desktop app needs an app icon: a square PNG of at least 512 by 512 pixels. [Configuration: the window](configuration.md#the-window) lists each field.

## What happens when the end user opens the app

1. The runtime library finds the data directory, and makes it the app's root.
2. It copies the assets to `public/` there, and sets the env defaults.
3. It reads `APP_KEY` from the keychain of the operating system, or makes one on the first start and stores it there.
4. It opens the window on `/`, or on the path of the deep link that started the app.

When the end user closes the window, the app stops cleanly. With arguments, such as `migrate`, the app runs that console command and opens no window.

## The data directory

A desktop app keeps its `.env`, `public/`, and `storage/` in a folder for its slug, in the user's config folder. `APP_BASE_PATH` sets another folder.

| Platform | Data directory of an app with the slug `notes` |
|---|---|
| Linux | `~/.config/notes` |
| Windows | `%AppData%\notes` |
| macOS | `~/Library/Application Support/notes` |

The folder has mode `700`, so other users of the computer cannot read it.

## The two modes of the window

`port` in the config chooses how the window reaches the app, for each platform.

| | The port mode | The no-port mode |
|---|---|---|
| Set with | `"port": true`, the default | `"port": false` |
| How it works | The app's server listens on a free port of `127.0.0.1`, and the window loads it. A launch secret, made on each start, makes the server refuse each request that does not come from the window. | The window loads a custom scheme, and a bridge hands each request to the app's handler in the same process. No port is open. |
| Other programs on the computer | Can reach the port, and get `403` | Cannot reach the app, unless `localSocket` is on |

The block of a platform wins over `window.port`:

```json
{
  "window": { "port": false },
  "windows": { "port": true }
}
```

This config uses the no-port mode on Linux and macOS, and the port mode on Windows.

The no-port mode is verified on a platform when its conformance suite passes there on a real computer:

| Platform | Go | Rust |
|---|---|---|
| Linux | Verified | Not verified |
| macOS | Not verified | Not verified |
| Windows | Not verified | Not verified |

`check` and `build` warn when `port` is `false` on a platform that is not verified. Read [the limits of the no-port mode](limits.md#the-no-port-mode) before you turn it on.

## One copy of the app

One copy of the app runs at a time. When the end user starts it again, the open window comes to the front, and the new copy ends.

## Deep links

`deepLink.scheme` gives the app its own URL scheme:

```json
{ "deepLink": { "scheme": "notes" } }
```

The operating system opens the app for a URL such as `notes://notes/42`, and the window loads `/notes/42`. When the app is open already, the link goes to the open window. The window loads a deep link once, even when the OS sends it twice.

| Platform | Where the scheme is registered |
|---|---|
| Linux | In the desktop entry, which the `.deb`, the `.rpm`, or the first start of the app installs |
| macOS | In the app bundle's `Info.plist` |
| Windows | In the registry of the user, which the app writes on start |

Deep links are the usual way back from an OAuth sign-in. See [Sign-in with OAuth](oauth.md).

## Links to other sites

In the no-port mode, a link, a redirect, or a `window.open` to another site opens the end user's browser. Set `window.externalLinks` to `"window"` to open such a site in the window.

## The local socket

In the no-port mode, `window.localSocket: true` also serves the app to programs on the same computer, with no port: on the Unix socket `run/app.sock` in the data directory, or on Windows on the named pipe `\\.\pipe\<identifier>-<SID>`, where the SID is the user's. Only the end user can connect. The Rust runtime library has no local socket.

## Each platform

| Platform | Webview | App icon in the window and the taskbar | Logs |
|---|---|---|---|
| Linux | WebKitGTK 6.0 with GTK4 for Go, WebKitGTK 4.1 with GTK3 for Rust | From the desktop entry. An OS package installs it. A binary from an archive writes it to `~/.local/share` on its first start. | `stderr` |
| Windows | WebView2, which Windows 10 and 11 include | From the icon inside the `.exe` | Daily files in `storage/logs`, because the app has no console. `LOG_CHANNEL` in `.env` wins. |
| macOS | WKWebView | From the app bundle | `stderr` |

On Linux, the webview keeps the cookies of the port mode in `~/.local/share/<identifier>/cookies`, in a private folder. In the no-port mode, the runtime library keeps the cookies itself, encrypted with the app's key.

## What a desktop build needs

A desktop app for Linux needs CGO, a C compiler, and the GTK and WebKitGTK headers, so it builds on Linux only. A desktop app for Windows or macOS builds on any computer. See [Targets: what each build needs](targets.md#what-each-build-needs-on-your-computer).
