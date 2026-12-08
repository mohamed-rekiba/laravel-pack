# Architecture

laravel-pack has two parts: the CLI, which runs on the developer's computer, and the runtime library, which runs inside the built app. The CLI joins them through the generated file.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/overview-dark.svg">
  <img alt="Container diagram for laravel-pack" src="diagrams/overview.svg">
</picture>

## The parts

| Part | Where it runs | What it does |
|---|---|---|
| CLI | Developer's computer | Reads the config, writes the generated file, runs `go build`, and makes each target. |
| Runtime library | End user's computer, inside the app | Copies the assets folder to the data directory, starts the app's server, and in a desktop app opens the window. |
| Generated file | Compiled into the app | Embeds `public/`, the app icon, and the config, and hands them to the runtime library. |

The module is `github.com/mohamed-rekiba/laravel-pack`. It holds these Go packages:

| Package | Holds |
|---|---|
| `.` (package `pack`) | `Run`, the data directory, the assets folder, the env defaults, and `APP_KEY`. It does not import Wails. |
| `desktop` | The window, through Wails, the launch secret, and the desktop entry on Linux. Only the generated file of a desktop app imports it. |
| `cmd/laravel-pack` | The CLI. |
| `internal/...` | The config, the icons, and the code that makes each target. |

## The generated file

The CLI writes `laravelpack_gen.go` into the root of the app before each build, and builds with the tag `laravelpack`. Without that tag, `go build` and `go test` skip the file, so the app builds and runs from source as it does without laravel-pack.

For a server with the default config, the generated file looks like this:

```go
//go:build laravelpack

package main

import (
	"embed"

	pack "github.com/mohamed-rekiba/laravel-pack"
)

//go:embed laravel-pack.json
var packFiles embed.FS

func init() { pack.Embed(packFiles) }
```

The `//go:embed` line also names the app icon when the config sets one, the env file when `env` is a path, and `all:` and `assets.dir` when `assets.embed` is `true`. For a desktop app, the file also imports `desktop` and calls `desktop.Enable()` in `init`. So a server never links Wails, and its binary needs no CGO.

Commit `laravelpack_gen.go` with the app. `init` writes it first, and the CLI writes it again on each build, so do not edit it. Do not add it to `.gitignore`: `go mod tidy` reads files of every build tag, and without the file it removes the `go.mod` lines for Wails. Then the next desktop build fails on missing `go.sum` lines.

## What `pack.Run` does

`pack.Run(options)` replaces `laravel.Run(options)` in `main.go`. It does these steps, in this order:

1. With no generated file, it calls `laravel.Run(options)` and does nothing else.
2. It finds the data directory, and makes the app's root point at it. See [The data directory](#the-data-directory).
3. It writes the assets to `public/` in the data directory: the embedded assets, or the files of the assets folder next to the binary. See [the assets folder](configuration.md#the-assets-folder). When the assets folder is that `public/`, it uses the folder as it is. It writes only the files that changed, and the Vite manifest last, so a page never asks for a file that is not there yet. It makes `storage/app` and `storage/logs`, because a new data directory has neither, and SQLite does not make the folder of its database file.
4. It sets each env default of the config that neither the process environment nor `.env` in the data directory sets.
5. In a desktop app, when neither the process environment nor that `.env` sets `APP_KEY`, it reads `APP_KEY` from the keychain, under the identifier. When the keychain has none, it makes one and stores it there. Without a keychain, it appends a new `APP_KEY` to `.env`, with mode `600`. See [decision 0006](adr/0006-settings-and-secrets.md).
6. With arguments, such as `migrate`, it runs that console command and exits. With no arguments, it starts the app: the server for a server, and the server and the window for a desktop app.

The Laravel for Go framework reads `public/` and `.env` from disk, from the app's root. It has no hook for files in memory. This is why the runtime library writes the assets to disk, and does not serve them from memory. See [decision 0003](adr/0003-write-embedded-assets-to-disk.md).

## The data directory

| App | Data directory |
|---|---|
| A server | `APP_BASE_PATH` when it is set, else the working directory. |
| A desktop app | `APP_BASE_PATH` when it is set, else the folder for the slug in the user's config folder. |

The user's config folder is the one Go's `os.UserConfigDir` returns:

| Platform | Data directory of an app with the slug `notes` |
|---|---|
| Linux | `~/.config/notes` |
| Windows | `%AppData%\notes` |
| macOS | `~/Library/Application Support/notes` |

The data directory holds `.env`, `public/`, and `storage/`, and has mode `700`. In a server, the operator sets `DATABASE_URL` and the other secrets in the environment or in that `.env`. [Securing an app](securing-an-app.md#settings-and-secrets) lists where each setting comes from.

## A desktop app

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/how-it-runs-dark.svg">
  <img alt="What happens when the end user opens the app" src="diagrams/how-it-runs.svg">
</picture>

A desktop app has two forms, which `port` in the config chooses for each platform:

- **The port mode**, below: the app's server on a port of `127.0.0.1`, which the window loads.
- **The no-port mode**: the window hands each request to the app's handler in the same process, with no port. See [the protocol of the window](window-protocol.md) and [decision 0013](adr/0013-a-window-with-no-port.md).

In the port mode, the app is one process with two parts: the app's server and the window.

- **The app's server** listens on `127.0.0.1`, on a free port that the runtime library picks on each start. The runtime library sets `APP_URL` to that address, because the framework answers only the host in `APP_URL` in production.
- **The launch secret** is a random value that the runtime library makes on each start. A middleware answers 403 to each request that does not carry it, so only the window can use the app's server. See [decision 0008](adr/0008-a-launch-secret-for-the-window.md).
- **The window** opens when the server answers on `/_laravel-pack/ready`, and shows the app through the webview of the platform. The launch secret middleware answers that path itself, with 204, when the request carries the secret in `X-Laravel-Pack-Secret`, so the check needs no route of the app. The window's first page is `/_laravel-pack/open`, which gives the window the launch secret in a cookie. When the server does not answer in 30 seconds, the app logs an error and ends with code 1. See [decision 0014](adr/0014-the-launch-secret-answers-the-ready-check.md). It runs on the main thread, as the operating system requires.
- **Cookies** stay in the webview, as in a browser. WebView2 and WKWebView keep them on disk on their own. WebKitGTK keeps them in memory only, so on Linux the runtime library tells it to keep them in the file `cookies` of WebKit's data folder, `~/.local/share/<identifier>`, which it makes private. Without the file, the window lost the session of the app on each start.
- **`cookieStore`** on Linux is a script that the window puts at the start of each document. WebKitGTK's own `cookieStore` resolves `set` and stores nothing. The script reads and writes `document.cookie`.
- **Closing the window** stops the server. When the server stops on its own, the window closes. The process exits with the server's exit code.

The window uses Wails v3. See [decision 0002](adr/0002-wails-for-the-window.md).

### Each platform

| Platform | Webview | App icon in the window and the taskbar | Logs |
|---|---|---|---|
| Linux | WebKitGTK 6.0, with GTK4 | From the desktop entry. On the first start of a raw binary, the runtime library writes a desktop entry and the icon to `~/.local/share`. An OS package installs them for every user. | `stderr` |
| Windows | WebView2 | From the icon inside the `.exe`. | Daily files in `storage/logs`, because a GUI program has no console. `LOG_CHANNEL` in `.env` wins. |
| macOS | WKWebView | From the app bundle. | `stderr` |

On Linux, the Wayland compositor takes the icon of a window from the desktop entry whose name matches the window's app ID. GTK cannot send the icon itself. The runtime library sets the app ID to the identifier, so the desktop entry is `<identifier>.desktop`.

## What the CLI does

| Command | What it does |
|---|---|
| `laravel-pack init` | Sets up the app: it writes the config with `$schema` pinned to the CLI's version, for a desktop app a placeholder app icon when there is none, and the generated file. It changes the one `laravel.Run` call in `main.go` to `pack.Run`, adds the output folder to `.gitignore`, and runs `go mod tidy`. It does not replace a file that is there. `--desktop` writes the config of a desktop app, with a `window` block and an app icon. When the config has the shape of an older release, `init` moves it to the new shape. `--dry-run` prints the changes and makes none. |
| `laravel-pack check` | Checks the config and the app icon, with the rules of [Configuration](configuration.md#rules-the-cli-checks). It warns when `$schema` pins another release, and when the app's `go.mod` requires another release of the runtime library. |
| `laravel-pack doctor` | Runs each check of `build` and builds nothing: the config, the app icon, `main`, and the platforms, then this computer: `go`, or `cargo` and `rustup`, the command of `assets.command`, and the Rust target of each platform. For a desktop app on Linux, it also checks the C compiler of a Go app, and the GTK and WebKitGTK headers with `pkg-config`. It goes on after a failed check, prints the fix of each, and ends with 1 when one failed. |
| `laravel-pack build` | Checks as `check` does, then builds each target. |
| `laravel-pack version` | Prints the version of the CLI. |

The CLI reads its own version from the Go build information. So it knows the version under `go tool`, `go run`, and `go install`, with no flags at build time.

`laravel-pack build` does these steps for each platform in the config, or for the one that `--platform` names:

1. It reads and checks the config and `main.go`. An error names the field and the rule.
2. It runs the frontend build command of the config, `npm run build` by default, unless `--skip-assets` is set. It stops when `public/hot` is there, because then the Vite dev server runs and the build would point at it. Then it checks that `public/build/manifest.json` is there.
3. It writes the generated file.
4. For a Windows binary, it writes `laravelpack_windows_<arch>.syso` to the root of the app. The file holds the app icon as an `.ico`, the version, and a manifest for screens with high DPI. `go build` links it into the `.exe`, and the CLI removes it after the build. The CLI stops when the app holds a `.syso` file of its own, because the linker fails on two sets of resources.
5. It runs `go build` with the tags of the app and the platform, for each architecture in the config, with `-trimpath` and `-ldflags="-s -w -buildid= -B none"`. For a desktop app on Windows it adds `-H=windowsgui`, so the app starts with no console window. For a desktop app on Linux, it sets `CGO_CFLAGS=-Wno-deprecated-declarations`: the C code of Wails calls X11 functions that GTK4 marks deprecated, and the warnings are not about the app. The binary goes to a temporary folder. The CLI stops when the binary holds the home folder of this computer.
6. It runs `windows.sign` on each `.exe`, when the config sets it.
7. It makes each target from the binary, and writes it to the output folder. Unless `assets.embed` is `true`, each target holds the assets folder next to the binary. See [Targets](targets.md). For a desktop app on macOS, it writes the app bundle with the `.icns`, runs `macos.sign` on it, and then makes the `.zip` from the signed bundle. For the `.deb` and `.rpm` of a desktop app, it adds the desktop entry and the app icon in each size. It signs the `.deb` and `.rpm` when `LARAVEL_PACK_GPG_KEY` is set.
8. It writes `SHA256SUMS` to the output folder.

The CLI makes the icons, the app bundle, the Windows resources, and the OS packages in Go, so it needs no tools besides Go itself. See [decision 0004](adr/0004-build-and-sign-every-target-in-go.md).

| App and platform | Go build tags | CGO | Builds on |
|---|---|---|---|
| A server, any platform | `laravelpack` | Off | Any platform |
| A desktop app, Linux | `laravelpack production` | On | Linux only |
| A desktop app, Windows | `laravelpack production` | Off | Any platform |
| A desktop app, macOS | `laravelpack production purego` | Off | Any platform |

The `production` tag builds Wails without its dev tools: without it, the end user can open the web inspector, and Wails loads the frontend from a dev server that the environment names. A desktop app on Linux uses GTK4 and WebKitGTK 6.0. See [decision 0009](adr/0009-gtk4-on-linux.md).

[Targets](targets.md) lists each target.
