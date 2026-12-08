# The guide

laravel-pack builds a Laravel for Go app, or a Laravel for Rust app, into a server or a desktop app, and packs it for Linux, Windows, and macOS from one config file, `laravel-pack.json`.

It has two parts:

- **The CLI**, the `laravel-pack` command. It runs on your computer. It reads the config, builds the frontend and the app, and makes each target, such as a `.deb` or a `.zip`.
- **The runtime library**, which the app imports. It runs inside the built app. It puts the assets where the framework reads them, applies the settings of the config, and for a desktop app opens the window.

## Two kinds of app

| | A server | A desktop app |
|---|---|---|
| The config has | No `window` block | A `window` block |
| It runs | On a server that you run, as the framework's own server | On the end user's computer, in a native window |
| It needs | Nothing more | An app icon |
| The end user needs | A browser | Nothing: no browser and no terminal |

## The pages

1. [Getting started](getting-started.md): install the CLI, set up an app, and build it.
2. [Servers](servers.md): ship an app to a server.
3. [Desktop apps](desktop-apps.md): the window, its two modes, deep links, and each platform.
4. [The assets folder](assets.md): next to the binary, or inside it.
5. [Configuration](configuration.md): every field of `laravel-pack.json`.
6. [The CLI](cli.md): each command and flag.
7. [Targets](targets.md): what each target holds, and what each build needs.
8. [Security](security.md): settings and secrets, signing, and shipping a release.
9. [Sign-in with OAuth](oauth.md): OAuth in a desktop app.
10. [Rust apps](rust.md): build a Laravel for Rust app.
11. [Limits and help](limits.md): what laravel-pack does not do, and how to fix common errors.
