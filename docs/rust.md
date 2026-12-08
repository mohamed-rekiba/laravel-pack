# Rust apps

laravel-pack builds a Laravel for Rust app the same way as a Laravel for Go app: from the same `laravel-pack.json`, with the same CLI, into the same targets. The runtime library for Rust is the crate `laravel-pack`, in `rust/`. See decisions [0011](adr/0011-a-rust-runtime-library.md) and [0012](adr/0012-the-rust-runtime-library-behind-a-feature.md).

## What a Rust app adds

| Part | Go app | Rust app |
|---|---|---|
| The runtime library | The Go package `github.com/mohamed-rekiba/laravel-pack` | The crate `laravel-pack`, an optional dependency |
| The call in `main` | `pack.Run(options)` in `main.go` | `laravel_pack::run(app::configure, laravelpack_gen::ASSETS)` in `src/main.rs` |
| The generated file | `laravelpack_gen.go`, committed | `src/laravelpack_gen.rs`, in `.gitignore` |
| The CLI | `go tool laravel-pack`, pinned in `go.mod` | `laravel-pack`, from the [install script](../README.md#install-the-cli-on-its-own) |
| A desktop app | The `production` build tag | The `desktop` feature of the crate |

The CLI finds the language from the root of the app: `go.mod` for Go, and else `Cargo.toml` for Rust.

## Start

1. Install the CLI:

   ```sh
   curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
   ```

2. Set up the app:

   ```sh
   laravel-pack init --desktop
   ```

   `init` writes `laravel-pack.json` and the placeholder app icon, as for Go. Then it:

   - runs `cargo add laravel-pack@<version of the CLI> --optional`. When crates.io has no such release, it adds the crate from the tag of the release in this repository: `cargo add laravel-pack --git https://github.com/mohamed-rekiba/laravel-pack --tag v<version> --optional`;
   - changes `src/main.rs`, as the next section shows;
   - adds the output folder and `src/laravelpack_gen.rs` to `.gitignore`.

   A CLI built from source has no release of the crate to add. Then `init` lists the dependency under "Left to do". Add a local copy with `cargo add --path <your copy>/rust --optional`. See [Try a change in an app](../CONTRIBUTING.md#a-rust-app).

3. Check and build:

   ```sh
   laravel-pack doctor
   laravel-pack build
   ```

## The change to `main`

The crate is an optional dependency, so Cargo makes a feature with its name: `laravel-pack`. `init` puts the runtime library behind that feature. A plain `cargo build` or `cargo run` builds the app as before, and only `laravel-pack build` turns the feature on.

`init` changes `main` only when it is in the form of a new app, `fn main() -> ExitCode { app::configure().run() }`. It changes it to:

```rust
#[cfg(feature = "laravel-pack")]
mod laravelpack_gen;

#[cfg(feature = "laravel-pack")]
fn main() -> ExitCode {
    laravel_pack::run(app::configure, laravelpack_gen::ASSETS)
}

#[cfg(not(feature = "laravel-pack"))]
fn main() -> ExitCode {
    app::configure().run()
}
```

When `main` has another form, `init` changes nothing in it, and lists the change under "Left to do".

## The generated file

`src/laravelpack_gen.rs` holds the config, the app icon, and one `include_bytes!` line for each file of `resources/views`, with its path. laravel-rust reads the views at run time, so the binary must embed them. With `assets.embed` set to `true`, it also has a line for each file of the assets folder. Else the app reads the assets folder next to the binary, as a Go app does: see [the assets folder](configuration.md#the-assets-folder). `laravel-pack build` writes the file again before each build, so it lists the files that the frontend build made. The file changes with each frontend build, so it stays out of git. The constant has `#[rustfmt::skip]`, so the app's `cargo fmt --check` passes after a build.

laravel-rust's `embed!` cannot do this job: it gives an app no way to list its files, and the runtime library must write each file to the data directory.

## What `laravel_pack::run` does

It does the steps of [Architecture: what `pack.Run` does](architecture.md#what-packrun-does), in the same order:

1. It finds the data directory: `APP_BASE_PATH` when it is set. Else, in a desktop app, the folder of the slug in the user's config folder, the same folder as for a Go app. In a server, it is the working directory.
2. It writes the embedded files, and the files of the assets folder when the binary does not embed it, to the data directory when they changed, the Vite manifest last. It makes `storage/app` and `storage/logs`, because a new data directory has neither, and SQLite does not make the folder of its database file.
3. It applies the env defaults. In a desktop app, it reads `APP_KEY` from the keychain, or makes one for the cipher in `APP_CIPHER` and stores it there.
4. In a desktop app, it sets `APP_BASE_PATH` to the data directory, so laravel-rust reads `public/`, `resources/`, and `storage/` from there.
5. When the process has arguments, such as `migrate`, it runs them as a console command, as `run()` does.
6. In a server, it runs the server, as `main` did before.
7. In a desktop app, it adds the launch secret as the first global middleware, and serves the app on a free port of `127.0.0.1`. It opens the window at once, with wry and tao, and loads the open path of the launch secret when the server answers on `/_laravel-pack/ready`. The open path sets the secret cookie and redirects to the start path: `/`, or the path of a deep link. When the server does not answer in 60 seconds, the process ends with an error. When the end user closes the window, the process ends.

With `port: false`, the window has no port: wry serves a custom scheme, and the bridge of [the protocol of the window](window-protocol.md) hands each request to the app's router, in the process. The library puts its own `serve` command, with ticks, in place of Laravel's, so the app's ticks run while the window is open. When the last window closes, the bridge ends the channels, gives the other requests `SERVER_SHUTDOWN_TIMEOUT`, and saves the cookies. A deep link that starts the app restarts it once with no argument, because Laravel would read the link as the name of a command. See [the limits](no-port-limits.md#the-rust-runtime-library).

One copy of the app runs at a time, in each mode. The first copy takes the lock `storage/window.lock` in the data directory, and listens for later copies: on the Unix socket `storage/window.sock` on Linux and macOS, and on Windows on a named pipe with a random name, which `storage/window.pipe` holds. A later copy sends its start path to the first copy and ends. The first copy shows its window, and loads the path of a deep link in it. So a deep link reaches the open app on each OS. A later copy with no deep link only brings the open window to the front. The compositor can refuse the focus.

On Linux and macOS, only the user's programs reach the socket, because the data directory is private to the user. On Windows, any local user can list the names of pipes. The pipe's default access list lets only the user who made it, the administrators, and the system write to it, and the first copy makes it with a random name, so no other program can take the name first. The first copy takes only an empty message or a path of the app that starts with one `/`, of at most 8 KiB.

The launch secret middleware answers `/_laravel-pack/ready` itself, with 204, when the request carries the secret. So the ready check needs no route of the app, and learns only that this start's server runs.

## Building

For each platform and architecture, `laravel-pack build` runs:

```sh
cargo build --release --target <triple> --bin <bin> --features laravel-pack[,laravel-pack/desktop]
```

It makes the same targets from the binary as for Go. See [Targets](targets.md).

| Platform | Target triple for amd64 | For arm64 |
|---|---|---|
| Linux | `x86_64-unknown-linux-gnu` | `aarch64-unknown-linux-gnu` |
| Windows | `x86_64-pc-windows-msvc` | `aarch64-pc-windows-msvc` |
| macOS | `x86_64-apple-darwin` | `aarch64-apple-darwin` |

Before it builds, the CLI checks these items. `laravel-pack doctor` checks them too, and builds nothing:

- `Cargo.toml` depends on `laravel-pack`, as an optional dependency, by that name;
- `src/main.rs` calls `laravel_pack::run`;
- `rustup` installed the target of each platform and architecture;
- each platform is the OS of this computer. Each OS needs its own linker and SDK, and the CLI does not set up a cross-build;
- for a desktop app on Linux, each architecture is the one of this computer, because the binary links GTK and WebKitGTK.

For a desktop app on Linux, the app needs WebKitGTK 2.40 or later, in each mode: the runtime library turns on wry's `linux-body`, so the bridge gets the body of a request. The build needs the GTK3 and WebKitGTK 4.1 headers: `gtk3-devel` and `webkit2gtk4.1-devel` on Fedora, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Debian and Ubuntu. The `.deb` and `.rpm` of a Rust desktop app depend on GTK3, WebKitGTK 4.1, and libdbus. See [Targets](targets.md#linux).

### Local paths in the binary

The binary holds no path of the home folder of the computer that built it. The CLI does three things for that:

- rustc writes the path of each source file into the binary, for panic messages. The CLI maps those paths to fixed names with `--remap-path-prefix`, and strips the symbols.
- Cargo sets `CARGO_MANIFEST_DIR` of each crate to its folder in the cargo home, and a flag cannot map that string. laravel-rust 0.2 writes it into the binary twice: with `env!("CARGO_MANIFEST_DIR")`, for its error page, and with `embed!`, for its own views. So the CLI runs cargo with `CARGO_HOME` set to a symlink to your cargo home: `/tmp/laravel-pack-<user ID>/cargo` on Linux and macOS, and `%SystemDrive%\laravel-pack\cargo` on Windows. The binary then holds that path, with no user name. Cargo reads its config and the source of each crate through the link, so the CLI stops when the folder of the link is not a real folder that only you own and can change. On Windows, the CLI does not check the owner.
- After the build, the CLI stops when the binary still holds your home folder, and names the path. A crate in your home folder that writes its own folder into the binary causes this, for example a path dependency. Move that crate out of the home folder.

The CLI passes its rustflags as `target.<triple>.rustflags` in `--config`, and Cargo joins them with the developer's own target rustflags. Cargo has two other rules here:

- When `CARGO_ENCODED_RUSTFLAGS` or `RUSTFLAGS` is set, Cargo reads no rustflags from its config. Then the CLI adds its flags to those, and passes them all in `CARGO_ENCODED_RUSTFLAGS`, which keeps a path with a space in one flag.
- When target rustflags are set, Cargo does not read `build.rustflags`. The CLI warns when a cargo config file sets `build.rustflags`. Move those flags to `[target.<triple>]`.

Two builds of the same source on the same computer gave the same bytes. Two computers give the same paths when the user ID is the same. Builds on two computers are not compared.

### Windows

A Rust `.exe` has no icon and no version information, because the CLI links the Windows resources only into a Go binary. For a desktop app, the CLI links the `.exe` as a GUI program with `/SUBSYSTEM:WINDOWS`, so it starts with no console window.

Windows lets a user make a symlink only in Developer Mode or as an administrator. Without either, the CLI stops before the build, when it makes the link to the cargo home.

The Windows and macOS builds of a Rust app are not tested yet: the CLI was run on Linux only.

### Linux on Wayland

On KDE Plasma on Fedora, the window shows the app on native Wayland. With no `DISPLAY` and no `GDK_BACKEND`, so that GTK can use only Wayland, the app starts, the server answers the ready check, and a request without the launch secret gets 403. Other Wayland desktops are not tested.

The compositor takes the icon of a window from the desktop entry whose file name matches the Wayland app ID of the window. GTK3 sends the program name as the app ID, and the program name is the file name of the binary by default. So before GTK starts, the runtime library sets the program name to the identifier, and the window sends `<identifier>` to match `<identifier>.desktop`.

## Versions

The crate and the CLI have the same version: release-please changes both. `laravel-pack check` warns when `Cargo.toml` requires a release of the crate other than the CLI's, as it does for the Go runtime library in `go.mod`. For a git dependency, it compares the tag with the version of the CLI, and warns on a branch or a commit. A path dependency, such as a local copy, gets no warning.
