# Word list

One word for each thing. Use the term in bold. Do not use the words after
_Avoid_ for the same thing.

**laravel-pack-go**
The project: the runtime library and the CLI together.
_Avoid_: the packager, the toolkit

**App**
The Laravel for Go application that laravel-pack-go builds.
_Avoid_: webapp, website

**Developer**
The person who builds the app with laravel-pack-go.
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
The Go file `laravelpack_gen.go` that the CLI writes into the app before each build. It embeds the assets, the app icon, and the config.
_Avoid_: stub, glue code

**Mode**
What the CLI builds: embed mode or desktop mode.
_Avoid_: flavor

**Embed mode**
The app as one server binary, with `public/` inside it.

**Desktop mode**
Embed mode, plus a window that shows the app on the end user's computer.

**Embedded assets**
The files of `public/`, held inside the binary: the built frontend and the favicon.
_Avoid_: bundled assets

**Window**
The native window that shows the app in desktop mode.
_Avoid_: frame

**Webview**
The web engine of the operating system that draws the app inside the window: WebKitGTK on Linux, WebView2 on Windows, and WKWebView on macOS.
_Avoid_: browser engine

**Platform**
An operating system that laravel-pack-go builds for: Linux, Windows, or macOS.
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
The settings that are not secret, in the `env` object of the config. The generated file embeds them.
_Avoid_: embedded env, baked env

**Keychain**
The store of secrets of the operating system: Keychain on macOS, Credential Manager on Windows, and the Secret Service on Linux.
_Avoid_: keyring, vault

**Launch secret**
The random value that the runtime library makes on each start in desktop mode. Only the window knows it.
_Avoid_: session token, window token

**Sign command**
The command in the config that the CLI runs to sign each `.exe` or app bundle.
_Avoid_: signing hook
