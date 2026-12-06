# laravel-pack

The runtime library of [laravel-pack](https://github.com/mohamed-rekiba/laravel-pack) for Laravel for Rust apps. It runs the app as one binary with its frontend inside, or as a desktop app with a native window.

You do not call it by hand. The `laravel-pack` CLI adds the crate as an optional dependency, changes `main` to call `laravel_pack::run` with the `laravel-pack` feature, and writes the generated file that embeds the app's files:

```sh
curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
laravel-pack init --mode desktop
laravel-pack build
```

## Features

| Feature | What it adds |
|---|---|
| `desktop` | The native window, with wry and tao. `laravel-pack build` turns it on in desktop mode. On Linux, it needs the GTK3 and WebKitGTK 4.1 headers. |

## What `run` does

It writes the embedded files to the data directory, applies the env defaults, and in desktop mode keeps `APP_KEY` in the keychain of the operating system. Then it runs the app: a console command when the process has arguments, else the server, or in desktop mode the server and the window. See [Rust apps](https://github.com/mohamed-rekiba/laravel-pack/blob/main/docs/rust.md).

## License

MIT
