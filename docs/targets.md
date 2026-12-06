# Targets

A target is one output for one platform. The CLI writes each target to the output folder, with a name made from the slug, the version, the platform, and the architecture. For an app with the slug `notes` at version `1.2.0`, the Linux binary for `amd64` is `dist/notes-1.2.0-linux-amd64`.

## Linux

| Target | What the CLI writes | What it holds |
|---|---|---|
| `binary` | `notes-1.2.0-linux-amd64` | The app. |
| `tar.gz` | `notes-1.2.0-linux-amd64.tar.gz` | The app. In desktop mode, also the desktop entry and the app icon. |
| `deb` | `notes_1.2.0_amd64.deb` | An OS package for Debian and Ubuntu. |
| `rpm` | `notes-1.2.0.x86_64.rpm` | An OS package for Fedora, RHEL, and openSUSE. |

The OS packages install these files:

| File | Installed at | Mode |
|---|---|---|
| The app | `/usr/bin/notes` | Both |
| The desktop entry | `/usr/share/applications/com.example.notes.desktop` | Desktop |
| The app icon, in each size | `/usr/share/icons/hicolor/<size>/apps/com.example.notes.png` | Desktop |

In desktop mode, the OS packages depend on the WebKitGTK library, so the package manager installs it with the app. When the app finds its desktop entry installed, it does not write one to `~/.local/share`.

## Windows

| Target | What the CLI writes | What it holds |
|---|---|---|
| `exe` | `notes-1.2.0-windows-amd64.exe` | The app, with the app icon, the version, and a manifest for screens with high DPI inside it. In desktop mode it starts with no console window. |
| `zip` | `notes-1.2.0-windows-amd64.zip` | The `.exe`. |

The end user needs the WebView2 runtime in desktop mode. Windows 10 and 11 include it.

## macOS

| Target | What the CLI writes | What it holds |
|---|---|---|
| `binary` | `notes-1.2.0-macos-arm64` | The app, in embed mode. |
| `app` | `Notes-1.2.0-macos-arm64.app` | The app bundle: the app, `Info.plist`, and the app icon as `.icns`. Desktop mode only. |
| `zip` | `notes-1.2.0-macos-arm64.zip` | The app bundle in desktop mode, the binary in embed mode. |

macOS blocks an app bundle that is not notarized when the end user downloads it. To ship to other Macs, set `macos.sign` to a command that signs and notarizes the app bundle with your Apple Developer account. See [Securing an app: signing](securing-an-app.md#signing).

## What the CLI adds to each build

| What | Why |
|---|---|
| `-trimpath` and `-ldflags="-s -w -buildid= -B none"` | The binary holds no paths of your computer, no symbol table, no debug data, and no build ID of Go or of the C linker. |
| The same bytes from the same source | Anyone can build a release again and compare it. Archive entries are in a fixed order, with the time from `SOURCE_DATE_EPOCH`, or else from the last commit. |
| `SHA256SUMS` in the output folder | One line for each target, so an end user can check a download. |
| A signature, when you set it up | See [Securing an app: signing](securing-an-app.md#signing). |

See [decision 0007](adr/0007-harden-and-sign-each-build.md).

## What each build needs on your computer

| Build | Needs |
|---|---|
| Embed mode, any platform | Go and the frontend tools of the app, such as Node and npm. |
| Desktop mode, Linux | The same, plus CGO, a C compiler, and the GTK4 and WebKitGTK 6.0 headers (`gtk4-devel` and `webkitgtk6.0-devel` on Fedora, `libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian and Ubuntu). It builds on Linux only. |
| Desktop mode, Windows or macOS | The same as embed mode. It builds on any platform. |

## Not supported

laravel-pack-go does not build these targets: a Windows installer (`.msi`, or one made with NSIS), a macOS disk image (`.dmg`), an AppImage, a Flatpak, a Snap, an Android app, or an iOS app. It signs a target only as [Securing an app](securing-an-app.md#signing) says.
