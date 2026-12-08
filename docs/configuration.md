# Configuration

The config is `laravel-pack.json`, in the root of the app. The CLI reads it on each build. The runtime library reads the copy that the generated file embeds.

Set `$schema` to the schema of laravel-pack, and your editor completes and checks each field. Each release holds the schema as the file `laravel-pack.schema.json`:

- The latest release: `https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json`
- One release: `https://github.com/mohamed-rekiba/laravel-pack/releases/download/v0.5.1/laravel-pack.schema.json` <!-- x-release-please-version -->

Use the URL of the version that the `go.mod` of your app requires. Then your editor checks the fields that this version knows, and no field that a later version adds.

`go tool laravel-pack init` writes the URL of the CLI's own version. `check` and `build` warn when `$schema` is not set, or pins another release. A CLI built from source uses the URL of the latest release.

## A small example

The smallest config of a server has the five fields of the app:

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes"
}
```

A `window` block makes it a desktop app, which also needs an app icon:

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes",
  "icon": "resources/images/app-icon.png",
  "window": {}
}
```

## A full example

```json
{
  "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
  "name": "Notes",
  "slug": "notes",
  "version": "1.2.0",
  "identifier": "com.example.notes",
  "description": "Notes for your team",
  "publisher": "Example Ltd <dev@example.com>",
  "homepage": "https://example.com/notes",
  "license": "MIT",
  "icon": "resources/images/app-icon.png",
  "assets": {
    "command": ["npm", "run", "build"],
    "dir": "public",
    "embed": false
  },
  "output": "dist",
  "env": {
    "APP_ENV": "production",
    "LOG_LEVEL": "info"
  },
  "window": {
    "title": "Notes",
    "width": 1280,
    "height": 800,
    "minWidth": 800,
    "minHeight": 600,
    "resizable": true,
    "port": false,
    "localSocket": true,
    "externalLinks": "browser"
  },
  "deepLink": {
    "scheme": "notes"
  },
  "linux": {
    "targets": ["binary", "tar.gz", "deb", "rpm"],
    "arch": ["amd64", "arm64"],
    "categories": ["Office"]
  },
  "windows": {
    "port": true,
    "targets": ["exe", "zip"],
    "arch": ["amd64"],
    "sign": ["scripts/sign-windows.sh", "{file}"]
  },
  "macos": {
    "targets": ["app", "zip"],
    "arch": ["arm64", "amd64"],
    "minimumSystemVersion": "11.0",
    "sign": ["scripts/sign-macos.sh", "{file}"]
  }
}
```

## The app

| Field | Required | Default | Meaning |
|---|---|---|---|
| `name` | Yes | | The name the end user sees: in the window title, the app menu, and the OS package. |
| `slug` | Yes | | Lowercase letters, digits, and `-`, starting with a letter. It names the binary, the data directory, and the files in the output folder. |
| `version` | Yes | | The version, in the form `1.2.0`. The OS packages and the app bundle show it. |
| `identifier` | Yes | | The reverse domain name, such as `com.example.notes`. It is `CFBundleIdentifier` on macOS, the app ID on Linux, and the name of the desktop entry. |
| `description` | No | `""` | One line about the app, for the OS packages and the desktop entry. |
| `publisher` | For `deb` and `rpm` | | Who ships the app, in the form `Name <email>`. |
| `homepage` | No | `""` | A URL, for the OS packages. |
| `license` | No | `""` | A license name, for the OS packages. |
| `icon` | For a desktop app | | The app icon: a square PNG, at least 512 by 512 pixels. Use 1024 by 1024 for a sharp icon on macOS. |

## The build

| Field | Default | Meaning |
|---|---|---|
| `assets.command` | `["npm", "run", "build"]` | The command that builds the frontend, before `go build`. Set `[]` to skip it. |
| `assets.dir` | `"public"` | The assets folder: in the app at build time, and next to the binary at run time. It must hold `build/manifest.json`. |
| `assets.embed` | `false` | `true` puts the assets folder inside the binary. `false` ships it next to the binary. See [The assets folder](#the-assets-folder). |
| `output` | `"dist"` | The output folder. |
| `env` | `{}` | Env defaults: settings that are not secret, as an object or as the path of a file. See [Env defaults](#env-defaults). |

The app is a desktop app when the config has a `window` block, and a server when it has none.

### The assets folder

The assets folder holds the built frontend and the other files of `public/`. By default the build ships it next to the binary, so each binary target is a folder:

```text
dist/notes-1.2.0-linux-amd64/
  notes
  public/
```

At run time, the app reads the folder that `LARAVEL_PACK_ASSETS` names, a path from the folder the app starts in. Without it, the app reads `assets.dir` next to the binary, after it follows symlinks to the binary. In a macOS app bundle, that place is `Contents/Resources/<assets.dir>`.

The app copies the folder to `public/` in its data directory, and writes only the files that changed. When the folder is that `public/`, the app uses it as it is. The app stops with an error when the folder has no `build/manifest.json`. Set `assets.embed` to `true` for one file that holds the folder. See [Targets](targets.md) for the layout of each target, and [decision 0015](adr/0015-a-simpler-config-and-the-assets-folder-beside-the-binary.md).

## The window

The `window` block makes the app a desktop app. `{}` takes each default.

| Field | Default | Meaning |
|---|---|---|
| `window.title` | `name` | The title of the window. |
| `window.width`, `window.height` | `1280`, `800` | The size of the window when it opens, in pixels. |
| `window.minWidth`, `window.minHeight` | `0`, `0` | The smallest size the end user can drag the window to. `0` means no limit. |
| `window.resizable` | `true` | Whether the end user can resize the window. |
| `window.port` | `true` | `true` is the port mode: the window loads the app from a local server on a port of `127.0.0.1`. `false` is the no-port mode: the window hands each request to the app in the same process. A platform block's `port` wins. See [The port](#the-port). |
| `window.localSocket` | `false` | Also serve the app on a local socket, for programs on the same computer: `run/app.sock` in the data directory, or the named pipe `\\.\pipe\<identifier>-<SID>` on Windows, with the user's SID. Only the end user can connect. |
| `window.externalLinks` | `"browser"` | Where a link, a redirect, or `window.open` to another site goes in the no-port mode: `"browser"` opens the end user's browser, and `"window"` goes there in the window. |
| `deepLink.scheme` | None | A URL scheme for the app, such as `notes`. The OS opens the app for a URL such as `notes://auth/callback?code=1`, and the window loads `/auth/callback?code=1`. See [Sign-in with OAuth](oauth.md). |

### The port

`port` chooses the mode of the window on each platform. The block of a platform wins over `window.port`:

```json
{
  "window": { "port": false },
  "windows": { "port": true }
}
```

This config uses the no-port mode on Linux and macOS, and the port mode on Windows.

`port` is `true` by default, because the no-port mode is verified only where its conformance suite passes on a real computer:

| Platform | Go | Rust |
|---|---|---|
| Linux | Verified | Not verified |
| macOS | Not verified | Not verified |
| Windows | Not verified | Not verified |

`check` and `build` warn when `port` is `false` on a platform that is not verified. See [the limits of the no-port mode](no-port-limits.md) before you turn it on.

## The platforms

The CLI builds each platform that the config names. Leave a platform out to skip it. When the config names no platform, the CLI builds the binary for the computer it runs on, such as `binary` for Linux on `amd64`.

| Field | Default | Meaning |
|---|---|---|
| `linux.port`, `windows.port`, `macos.port` | `window.port` | The mode of the window on that platform. See [The port](#the-port). |
| `linux.targets` | `["binary"]` | Any of `binary`, `tar.gz`, `deb`, `rpm`. |
| `linux.arch` | `["amd64"]` | Any of `amd64`, `arm64`. |
| `linux.categories` | `["Utility"]` | The menu categories of the desktop entry, from the freedesktop.org list. |
| `linux.depends` | See below | Extra packages the OS packages depend on, as `{"deb": [...], "rpm": [...]}`. |
| `windows.targets` | `["exe"]` | Any of `exe`, `zip`. |
| `windows.arch` | `["amd64"]` | Any of `amd64`, `arm64`. |
| `windows.sign` | None | The sign command for each `.exe`. See [Sign commands](#sign-commands). |
| `macos.targets` | `["app"]` for a desktop app, `["binary"]` for a server | Any of `binary`, `app`, `zip`. `app` needs a `window` block. |
| `macos.arch` | `["arm64"]` | Any of `arm64`, `amd64`. |
| `macos.minimumSystemVersion` | `"11.0"` | The oldest macOS that runs the app. |
| `macos.sign` | None | The sign command for each app bundle. See [Sign commands](#sign-commands). |

For a desktop app, the `.deb` depends on `libwebkitgtk-6.0-4`, and the `.rpm` on `webkitgtk6.0`. `linux.depends` adds packages to these.

## Env defaults

`env` sets settings that are not secret, such as `APP_ENV` or `LOG_LEVEL`. It is an object, or the path of a file in the `.env` format, from the root of the app:

```json
{ "env": "env/desktop.env" }
```

```sh
# env/desktop.env
APP_ENV=production
LOG_LEVEL="info"
```

In the file, a line that starts with `#` is a comment. The binary holds the comments too, so the CLI also checks a comment that has the form `NAME=value`. A value in quotes is taken as it is, and a value with no quotes ends at ` #`. The CLI refuses `.env` itself, because it holds the app key and the secrets.

The generated file embeds the env defaults, so anyone who has the binary can read them. The process environment and `.env` in the data directory win over them. See [decision 0006](adr/0006-settings-and-secrets.md).

A name is uppercase letters, digits, and `_`, starting with a letter or `_`. The CLI and the runtime library refuse, and for a file name the line:

- `APP_KEY`;
- a name that ends in `_KEY`, `_SECRET`, `_PASSWORD`, `_PASS`, or `_TOKEN`;
- a value that is a URL with a password in it, such as `postgres://app:secret@db/app`.

Give secrets to the app where it runs. See [Securing an app](securing-an-app.md#settings-and-secrets).

## Sign commands

`windows.sign` and `macos.sign` are commands that the CLI runs on each file it signs: each `.exe` on Windows, and each app bundle on macOS. The first item is the program, and the others are its arguments. The CLI puts the path of the file in place of `{file}`, runs the command with no shell, from the root of the app, and stops the build when the command fails. The command signs the file in place.

Do not put a key or a password in the config. The command reads them from the environment, as in this script for `signtool`:

```sh
#!/bin/sh
signtool sign /fd sha256 /tr http://timestamp.digicert.com /td sha256 \
  /f "$WINDOWS_CERT_FILE" /p "$WINDOWS_CERT_PASSWORD" "$1"
```

The CLI signs the `.deb` and `.rpm` with GPG when `LARAVEL_PACK_GPG_KEY` is set. See [Securing an app: signing](securing-an-app.md#signing).

## Rules the CLI checks

The CLI stops with an error, and names the field, when:

- a required field is missing, such as `icon` in a desktop app;
- the config has `mode`, `android`, or `ios`, which older releases read. `init` moves the config to the new shape;
- `env` names `.env`, or a line of the env file is not `NAME=value`;
- `slug` or `identifier` has a character it does not allow;
- an env default breaks a rule of [Env defaults](#env-defaults);
- a sign command is empty, or does not hold `{file}`;
- the app icon is not a square PNG of at least 512 by 512 pixels;
- `deb` or `rpm` is a target and `publisher` is missing;
- `macos.targets` names `app` and the config has no `window` block;
- `window.externalLinks` is not `"browser"` or `"window"`;
- `deepLink.scheme` is not a valid scheme, is one that a browser or the OS owns, such as `https`, or is set with no `window` block;
- a target or an architecture is not one that its platform lists, or is there twice;
- a desktop app builds for Linux on a computer that is not Linux, because that build needs CGO and the WebKitGTK headers;
- a desktop app builds for Linux on another architecture and `CC` does not name a C compiler for it;
- `main.go` does not call `pack.Run`;
- `public/hot` is there, because the Vite dev server runs.

The last four rules are about the computer and the files of the app, not the config, so only `build` and `doctor` apply them. `check` applies the others.

The CLI warns, and goes on, when:

- `$schema` is not set, or pins a release other than the CLI's own;
- the app's `go.mod` requires a release of the runtime library other than the CLI's own. A CLI installed with `go tool` always matches. A CLI installed with the install script may not. A `replace` of the runtime library, such as a local copy, gets no warning.
