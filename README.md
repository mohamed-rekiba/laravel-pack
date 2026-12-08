# laravel-pack

laravel-pack builds a Laravel for Go app into a server binary with its frontend, or into a desktop app with a native window, and packs it for Linux, Windows, and macOS from one config file.

Site: [mohamed-rekiba.github.io/laravel-pack](https://mohamed-rekiba.github.io/laravel-pack/), in English and Arabic.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/diagrams/how-it-builds-dark.svg">
  <img alt="How laravel-pack builds your app" src="docs/diagrams/how-it-builds.svg">
</picture>

## Why it exists

A Laravel for Go app reads `public/` from disk and needs a server to run. To ship it to an end user, a developer has to copy the built frontend next to the binary, write build flags for each platform, make an icon in three formats, and build each OS package by hand. laravel-pack does all of that from one file, `laravel-pack.json`.

What you get:

- **A server.** The app ships as its binary with the assets folder next to it, or as one binary with `assets.embed` set to `true`. Copy it to a server and run it.
- **A desktop app.** Add a `window` block to the config, and the app also opens a native window. The end user needs no browser and no terminal.
- **Every platform from one config.** The CLI makes each target: a binary, an `.exe`, an app bundle, a `.zip` or `.tar.gz`, a `.deb`, and an `.rpm`.
- **No app code to write.** The app's `main.go` holds one line. The runtime library holds the rest.

## Start

1. Add the CLI to your app. This also adds the runtime library:

   ```sh
   go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
   ```

2. Set up the app:

   ```sh
   go tool laravel-pack init --desktop
   ```

   `init` makes every change the app needs, and prints each one:

   - It writes `laravel-pack.json`, with `$schema` pinned to the CLI's own version.
   - For a desktop app, it writes a placeholder app icon, when the icon is not there.
   - It changes `main.go` to call `pack.Run` in place of `laravel.Run`.
   - It writes the generated file, `laravelpack_gen.go`. Commit it with the app.
   - It adds the output folder to `.gitignore`, and runs `go mod tidy`.

   It does not replace a file that is there, so you can run it again. `--dry-run` prints the changes and makes none. Leave out `--desktop` for a server. When `laravel-pack.json` has the shape of an older release, `init` moves it to the new shape.

3. In `laravel-pack.json`, set the name, the identifier, and the app icon, and add the platforms:

   ```json
   {
     "$schema": "https://github.com/mohamed-rekiba/laravel-pack/releases/latest/download/laravel-pack.schema.json",
     "name": "Notes",
     "slug": "notes",
     "version": "1.0.0",
     "identifier": "com.example.notes",
     "icon": "resources/images/app-icon.png",
     "window": {},
     "linux": { "targets": ["binary", "deb"] },
     "windows": { "targets": ["exe"] },
     "macos": { "targets": ["app"] }
   }
   ```

4. Check the app and this computer, then build:

   ```sh
   go tool laravel-pack doctor
   go tool laravel-pack build
   ```

   The targets are in `dist/`. Run `go tool laravel-pack build --platform linux` to build one platform.

[Configuration](docs/configuration.md) lists every field. [Targets](docs/targets.md) says what each target needs on your computer and on the end user's computer.

### Install the CLI on its own

`go get -tool` pins the CLI's version in the app's `go.mod`, so each developer of the app runs the same version. To run the CLI outside an app, or to start an app with it, install the release binary.

On Linux and macOS:

```sh
curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
```

On Windows:

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"
```

The script checks the binary against the release's `SHA256SUMS`, and installs nothing when they do not match. Set `LARAVEL_PACK_VERSION` to install one release, such as `v0.3.0`, and `LARAVEL_PACK_INSTALL_DIR` to pick the folder. Then run `laravel-pack` in place of `go tool laravel-pack`.

## When to use it

Use laravel-pack when:

- you ship a Laravel for Go app to people who install software, not to a server you run;
- you want to deploy one binary, with its assets folder next to it or inside it;
- you want the same app on Linux, Windows, and macOS.

Do not use it when:

- the app runs only in your own containers. The `Dockerfile` of a Laravel for Go app already does that;
- the app needs a mobile build. laravel-pack builds nothing for Android or iOS yet;
- you need a Windows installer or a macOS disk image. laravel-pack builds no `.msi` or `.dmg`.

What it costs:

- A desktop app for Linux needs CGO, a C compiler, and the WebKitGTK headers on your computer. The end user needs the WebKitGTK library.
- Each desktop binary is about 40 MB.

## Documents

- [Architecture](docs/architecture.md): the parts, and what happens when the end user opens the app.
- [Configuration](docs/configuration.md): every field of `laravel-pack.json`.
- [Targets](docs/targets.md): each target, and what it needs.
- [Securing an app](docs/securing-an-app.md): what the binary shows, where secrets go, and how to sign a release.
- [Rust apps](docs/rust.md): how to build a Laravel for Rust app, and what the runtime library for Rust does.
- Decisions, one record each:
  [the generated file](docs/adr/0001-a-generated-file-joins-the-app.md),
  [Wails for the window](docs/adr/0002-wails-for-the-window.md),
  [the embedded assets on disk](docs/adr/0003-write-embedded-assets-to-disk.md),
  [build and sign every target in Go](docs/adr/0004-build-and-sign-every-target-in-go.md),
  [a local server for the window](docs/adr/0005-a-local-server-for-the-window.md),
  [settings and secrets](docs/adr/0006-settings-and-secrets.md),
  [hardening and signing each build](docs/adr/0007-harden-and-sign-each-build.md),
  [a launch secret for the window](docs/adr/0008-a-launch-secret-for-the-window.md),
  [GTK4 on Linux](docs/adr/0009-gtk4-on-linux.md),
  [no direct connection for the window](docs/adr/0010-no-direct-connection-for-the-window.md),
  [a Rust runtime library](docs/adr/0011-a-rust-runtime-library.md),
  [the Rust runtime library behind a feature](docs/adr/0012-the-rust-runtime-library-behind-a-feature.md),
  [a window with no port](docs/adr/0013-a-window-with-no-port.md),
  [the launch secret answers the ready check](docs/adr/0014-the-launch-secret-answers-the-ready-check.md), and
  [a simpler config, and the assets folder beside the binary](docs/adr/0015-a-simpler-config-and-the-assets-folder-beside-the-binary.md).
- [Upgrading](docs/upgrading.md): the changes an app needs for a release that breaks it.
- [Word list](CONTEXT.md): the terms these documents use.
- [Schema](laravel-pack.schema.json): the JSON Schema of `laravel-pack.json`, for your editor.
- [Contributing](CONTRIBUTING.md): how to set up, check a change, try it in an app, change the site, and write a commit message.
- [Security](SECURITY.md): how to report a security problem.

## License

[MIT](LICENSE)
