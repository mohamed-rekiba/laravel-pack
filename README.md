# laravel-pack

laravel-pack builds a Laravel for Go app, or a Laravel for Rust app, into a server or a desktop app with a native window, and packs it for Linux, Windows, and macOS from one config file.

Site and guide: [mohamed-rekiba.github.io/laravel-pack](https://mohamed-rekiba.github.io/laravel-pack/), in English and Arabic.

![How laravel-pack builds your app](docs/diagrams/how-it-builds.svg#gh-light-mode-only)
![How laravel-pack builds your app](docs/diagrams/how-it-builds-dark.svg#gh-dark-mode-only)

## Why it exists

A Laravel for Go app reads `public/` from disk and needs a server to run. To ship it, a developer copies the built frontend next to the binary, writes build flags for each platform, makes an icon in three formats, and builds each OS package by hand. laravel-pack does all of that from one file, `laravel-pack.json`.

- **A server.** The app ships as its binary with the assets folder next to it, or as one binary with the assets inside.
- **A desktop app.** Add a `window` block to the config, and the app opens in a native window. The end user needs no browser and no terminal.
- **Every platform from one config.** The CLI makes each target: a binary, an `.exe`, an app bundle, a `.zip` or `.tar.gz`, a `.deb`, and an `.rpm`.
- **No app code to write.** The app's `main.go` holds one call. The runtime library does the rest.

## Start

In the root of a Laravel for Go app:

```sh
go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
go tool laravel-pack init --desktop
go tool laravel-pack doctor
go tool laravel-pack build
```

Leave out `--desktop` for a server. The targets are in `dist/`. [Getting started](docs/guide/getting-started.md) walks through each step.

## When to use it

Use laravel-pack when:

- you ship a Laravel for Go or Laravel for Rust app to people who install software;
- you deploy a binary with its assets, to a server you run;
- you want the same app on Linux, Windows, and macOS.

Do not use it when:

- the app runs only in your own containers. The `Dockerfile` of a Laravel for Go app already does that;
- the app needs a mobile build, a Windows installer, or a macOS disk image. laravel-pack builds none of them.

A desktop app for Linux needs CGO and the WebKitGTK headers to build, and the end user needs the WebKitGTK library. Each desktop binary is about 40 MB.

## Documents

- [The guide](docs/guide/index.md): getting started, servers, desktop apps, the assets folder, configuration, the CLI, targets, security, OAuth, Rust apps, and limits.
- [Architecture](docs/architecture.md): the parts, and what happens when the app runs.
- [The protocol of the window](docs/window-protocol.md): how the window shows the app with no port.
- [Decisions](docs/adr/): one record for each choice that is costly to undo.
- [Word list](CONTEXT.md): the terms these documents use.
- [Schema](laravel-pack.schema.json): the JSON Schema of `laravel-pack.json`, for your editor.
- [Contributing](CONTRIBUTING.md) and [Security](SECURITY.md).

## License

[MIT](LICENSE)
