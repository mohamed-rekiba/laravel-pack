# Rust apps

laravel-pack builds a Laravel for Rust app the same way as a Laravel for Go app: from the same `laravel-pack.json`, with the same CLI, into the same targets. This document is the design of the Rust runtime library. It is not built yet. See [decision 0012](adr/0012-a-rust-runtime-library.md).

## What a Rust app adds

| Part | Go app | Rust app |
|---|---|---|
| The runtime library | The Go package `github.com/mohamed-rekiba/laravel-pack` | The crate `laravel-pack`, from `rust/` |
| The call in `main` | `pack.Run(options)` in `main.go` | `laravel_pack::run(app::configure(), laravelpack_gen::ASSETS)` in `src/main.rs` |
| The generated file | `laravelpack_gen.go` | `src/laravelpack_gen.rs` |
| The CLI | `go tool laravel-pack`, pinned in `go.mod` | `laravel-pack`, from the [install script](../README.md#install-the-cli-on-its-own) |
| Desktop mode | The `production` build tag | The `desktop` feature of the crate |

The CLI finds the language from the root of the app: `go.mod` for Go, and `Cargo.toml` for Rust.

## Start

1. Add the crate, and install the CLI:

   ```sh
   cargo add laravel-pack
   curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
   ```

2. Set up the app:

   ```sh
   laravel-pack init --mode desktop
   ```

   `init` writes `laravel-pack.json` and the placeholder app icon, as for Go. It changes `src/main.rs`: it adds `mod laravelpack_gen;`, and changes `app::configure().run()` to `laravel_pack::run(app::configure(), laravelpack_gen::ASSETS)`. It writes `src/laravelpack_gen.rs`, and adds the output folder to `.gitignore`.

3. Check and build:

   ```sh
   laravel-pack check
   laravel-pack build
   ```

## The generated file

`src/laravelpack_gen.rs` holds the config and one `include_bytes!` line for each file of `public/build`, with its path. `laravel-pack build` writes it again before each build, so it lists the files that the frontend build made. laravel-rust's `embed!` cannot do this job: it gives an app no way to list its files, and the runtime library must write each file to the data directory.

## What `laravel_pack::run` does

It does the steps of [Architecture: what `pack.Run` does](architecture.md#what-packrun-does), in the same order:

1. It finds the data directory from the identifier, and writes the embedded files of `public/build` to it when they changed.
2. It applies the env defaults, and reads `APP_KEY` from the keychain, or makes one and stores it there.
3. It sets `APP_BASE_PATH` to the data directory, so laravel-rust reads `public/`, `resources/`, and `storage/` from there.
4. In embed mode, it calls `run()` on the app, as `main` did before.
5. In desktop mode, it adds the launch secret as the first global middleware, serves the app on a free port of `127.0.0.1`, waits for `/up`, and opens the window with wry and tao on the open path of the launch secret. When the end user closes the window, the process ends.

## Building

`laravel-pack build` runs `cargo build --release --target <triple>` for each platform and architecture, with `--features laravel-pack/desktop` in desktop mode. It makes the same targets from the binary as for Go. See [Targets](targets.md).

| Platform | Target triple for amd64 | For arm64 |
|---|---|---|
| Linux | `x86_64-unknown-linux-gnu` | `aarch64-unknown-linux-gnu` |
| Windows | `x86_64-pc-windows-msvc` | `aarch64-pc-windows-msvc` |
| macOS | `x86_64-apple-darwin` | `aarch64-apple-darwin` |

Before it builds, the CLI checks that `rustup` has each target installed. A target for another platform also needs that platform's linker and system libraries. The CLI stops with the target that it cannot build, and does not try to set up a cross-build.

In desktop mode on Linux, the build needs the GTK3 and WebKitGTK 4.1 headers: `gtk3-devel` and `webkit2gtk4.1-devel` on Fedora, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Debian and Ubuntu. The `.deb` and `.rpm` of a Rust desktop app depend on GTK3 and WebKitGTK 4.1.

## Versions

The crate and the CLI have the same version. `laravel-pack check` warns when `Cargo.toml` requires a release of the crate other than the CLI's, as it does for the Go runtime library in `go.mod`.
