# Targets

A target is one output for one platform. The CLI writes each target to the output folder, with a name made from the slug, the version, the platform, and the architecture. For an app with the slug `notes` at version `1.2.0`, the Linux binary for `amd64` is in `dist/notes-1.2.0-linux-amd64`.

By default the binary does not embed the assets folder, so a binary target is a folder that holds the binary and the assets folder:

```text
dist/notes-1.2.0-linux-amd64/
  notes
  public/
```

With `assets.embed` set to `true`, the binary target is one file, `dist/notes-1.2.0-linux-amd64`, and the archives hold that one file. The tables below show the default.

## Linux

| Target | What the CLI writes | What it holds |
|---|---|---|
| `binary` | `notes-1.2.0-linux-amd64/` | The app, as `notes`, and the assets folder. |
| `tar.gz` | `notes-1.2.0-linux-amd64.tar.gz` | The folder of the `binary` target. For a desktop app, the app writes its desktop entry and icon to `~/.local/share` when it first runs. |
| `deb` | `notes_1.2.0_amd64.deb` | An OS package for Debian and Ubuntu. |
| `rpm` | `notes-1.2.0-1.x86_64.rpm` | An OS package for Fedora, RHEL, and openSUSE. |

The OS packages install these files:

| File | Installed at | Mode |
|---|---|---|
| The app | `/usr/lib/notes/notes` | Both |
| The assets folder | `/usr/lib/notes/public/` | Both |
| A symlink to the app | `/usr/bin/notes` | Both |
| The desktop entry | `/usr/share/applications/com.example.notes.desktop` | Desktop |
| The app icon, in each size | `/usr/share/icons/hicolor/<size>/apps/com.example.notes.png` | Desktop |

The app follows the symlink to find its assets folder. With `assets.embed` set to `true`, the app is at `/usr/bin/notes`, and there is no `/usr/lib/notes`.

For a desktop app, the OS packages depend on the webview libraries, so the package manager installs them with the app. A Go app loads GTK4 and WebKitGTK 6.0. A [Rust app](rust.md) loads GTK3, WebKitGTK 4.1, and libdbus for the keychain.

| Package | A Go app depends on | A Rust app depends on |
|---|---|---|
| `.deb`: the Debian and Ubuntu packages | `libgtk-4-1` and `libwebkitgtk-6.0-4` | `libgtk-3-0`, `libwebkit2gtk-4.1-0` 2.40 or later, and `libdbus-1-3` |
| `.rpm`: the library names that each rpm distribution provides | `libgtk-4.so.1()(64bit)` and `libwebkitgtk-6.0.so.4()(64bit)` | `libgtk-3.so.0()(64bit)`, `libwebkit2gtk-4.1.so.0()(64bit)`, and `libdbus-1.so.3()(64bit)` |

`linux.depends` adds more. When the app finds its desktop entry installed, it does not write one to `~/.local/share`.

## Windows

| Target | What the CLI writes | What it holds |
|---|---|---|
| `exe` | `notes-1.2.0-windows-amd64/` | The app as `notes.exe`, and the assets folder. The `.exe` has the app icon, the version, and a manifest for screens with high DPI inside it. A [Rust app](rust.md#windows) has none of the three. A desktop app starts with no console window. |
| `zip` | `notes-1.2.0-windows-amd64.zip` | The folder of the `exe` target. |

The end user of a desktop app needs the WebView2 runtime. Windows 10 and 11 include it.

## macOS

| Target | What the CLI writes | What it holds |
|---|---|---|
| `binary` | `notes-1.2.0-macos-arm64/` | The app, as `notes`, and the assets folder. For a server. |
| `app` | `Notes-1.2.0-macos-arm64.app` | The app bundle: the app, `Info.plist`, the app icon as `.icns`, and the assets folder in `Contents/Resources`. For a desktop app only. |
| `zip` | `notes-1.2.0-macos-arm64.zip` | For a desktop app, the app bundle as `Notes.app`. For a server, the folder of the `binary` target. |

macOS blocks an app bundle that is not notarized when the end user downloads it. To ship to other Macs, set `macos.sign` to a command that signs and notarizes the app bundle with your Apple Developer account. See [Securing an app: signing](securing-an-app.md#signing).

## What the CLI adds to each build

| What | Why |
|---|---|
| `-trimpath` and `-ldflags="-s -w -buildid= -B none"` | The binary holds no paths of your computer, no symbol table, no debug data, and no build ID of Go or of the C linker. |
| The same bytes from the same source | Anyone can build a release again and compare it. Archive and package entries are in a fixed order, with the time from `SOURCE_DATE_EPOCH`, or else from the last commit. With neither, the CLI warns and uses the time of the build. A signed target differs each time, because the signature holds its own time. |
| `SHA256SUMS` in the output folder | One line for each target file, so an end user can check a download. A target folder has a line for its binary, such as `notes-1.2.0-linux-amd64/notes`. The app bundle has no line: ship the `.zip`. |
| A check of each binary for the home folder | The CLI stops when a binary holds the path of your home folder, and names the path. It shows your user name. |
| A signature, when you set it up | See [Securing an app: signing](securing-an-app.md#signing). |

See [decision 0007](adr/0007-harden-and-sign-each-build.md) and [decision 0004](adr/0004-build-and-sign-every-target-in-go.md).

## What each build needs on your computer

| Build | Needs |
|---|---|
| A server, any platform | Go and the frontend tools of the app, such as Node and npm. |
| A desktop app, Linux | The same, plus CGO, a C compiler, and the GTK4 and WebKitGTK 6.0 headers (`gtk4-devel` and `webkitgtk6.0-devel` on Fedora, `libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian and Ubuntu). It builds on Linux only. |
| A desktop app, Windows or macOS | The same as a server. It builds on any platform. |

## Not supported

laravel-pack does not build these targets: a Windows installer (`.msi`, or one made with NSIS), a macOS disk image (`.dmg`), an AppImage, a Flatpak, a Snap, an Android app, or an iOS app. It signs a target only as [Securing an app](securing-an-app.md#signing) says.
