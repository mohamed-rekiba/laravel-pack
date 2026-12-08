# Contributing

## Set up

You need:

- Go, at the version in `go.mod`.
- [pre-commit](https://pre-commit.com).
- A C compiler and the GTK4 and WebKitGTK 6.0 headers: `gtk4-devel` and `webkitgtk6.0-devel` on Fedora, `libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian and Ubuntu. `make test` builds the desktop package with CGO, so it needs them.
- For a change to the Rust crate, or to code for Windows: Rust, the MinGW C compiler, and Wine. See [Check the Rust crate](#check-the-rust-crate).

Then install the Git hooks:

```sh
make hooks
```

## Check a change

```sh
make check
```

It runs gofmt, `go vet` for Linux, Windows, and macOS, golangci-lint, and the tests. CI runs the same checks, plus every pre-commit hook on all files.

## Try a change in an app

### A Go app

Point the app at your copy of laravel-pack with a `replace` line, then run the CLI from the root of the app:

```sh
go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
go mod edit -replace=github.com/mohamed-rekiba/laravel-pack=../laravel-pack
go tool laravel-pack build
```

The path is the folder of your copy, relative to the app. Do not commit the `replace` line: the build fails on any computer that does not have that folder. Remove it with:

```sh
go mod edit -dropreplace=github.com/mohamed-rekiba/laravel-pack
```

### A Rust app

You need Rust, from [rustup](https://rustup.rs). For a desktop app on Linux, you also need the GTK3 and WebKitGTK 4.1 headers: `gtk3-devel` and `webkit2gtk4.1-devel` on Fedora, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Debian and Ubuntu.

Build the CLI from your copy, point the app at your copy of the crate, then build the app:

```sh
# In your copy of laravel-pack
go build -o /tmp/laravel-pack ./cmd/laravel-pack

# In the root of the app
cargo add laravel-pack --path ../laravel-pack/rust --optional
/tmp/laravel-pack init --desktop
/tmp/laravel-pack build
./dist/<slug>-<version>-linux-amd64/<slug>
```

The path is the folder of your copy, relative to the app. `init` changes `src/main.rs` and `.gitignore`, and does not replace a `laravel-pack.json` or an app icon that is there.

For a desktop app, check that:

- the window shows the app;
- the app icon shows in the taskbar;
- when you start the app again while it is open, the second copy ends at once, and the first window comes to the front;
- with `deepLink.scheme` set, a deep link to the open app loads its path in the first window.

Do not commit the path dependency. Put back the release with:

```sh
cargo add laravel-pack@<version> --optional
```

## Check the Rust crate

`make check` does not build the crate. Run its checks in `rust/`:

```sh
cargo fmt --check
cargo clippy --all-targets --features desktop -- -D warnings
cargo test --features desktop
```

### For Windows, from Linux

The crate builds for Windows with the MinGW C compiler, and its tests run in Wine. You need:

- the Rust target: `rustup target add x86_64-pc-windows-gnu`;
- the MinGW C compiler and headers, which the `ring` crate needs: `mingw64-gcc` and `mingw64-headers` on Fedora, `gcc-mingw-w64-x86-64` on Debian and Ubuntu;
- Wine, to run the tests.

```sh
cargo clippy --target x86_64-pc-windows-gnu --all-targets --features desktop -- -D warnings
CARGO_TARGET_X86_64_PC_WINDOWS_GNU_RUNNER=wine cargo test --target x86_64-pc-windows-gnu --features desktop
```

The same tools run the Go tests for Windows: `GOOS=windows go test -exec wine ./...`.

A release builds for `x86_64-pc-windows-msvc`, which links the WebView2 loader into the app. A `-gnu` build needs `WebView2Loader.dll` next to the `.exe`. The build of `webview2-com-sys` writes it to `target/x86_64-pc-windows-gnu/debug/build/webview2-com-sys-*/out/x64/`.

The window opens in Wine when the WebView2 runtime is in the Wine folder. Install it in a separate Wine folder, so your own Wine setup stays as it is. `MicrosoftEdgeWebview2Setup.exe` is Microsoft's small setup program, from `https://go.microsoft.com/fwlink/p/?LinkId=2124703`. It downloads the runtime, about 200 MB, while it installs.

```sh
export WINEPREFIX=~/.cache/wine-webview2
wine MicrosoftEdgeWebview2Setup.exe /silent /install
cargo build --example window --features desktop --target x86_64-pc-windows-gnu
cp target/x86_64-pc-windows-gnu/debug/examples/window.exe path/to/WebView2Loader.dll /tmp/window-check-windows/
cd /tmp/window-check-windows
env -u WAYLAND_DISPLAY APP_BASE_PATH='Z:\tmp\window-check' xvfb-run -a wine window.exe
```

The Go lab runs the same way: build it with `--platform windows`, and add `"windows": {}` to its config. Under Wine, the WebView2 browser process sometimes ends during a page load. Wails then builds the webview again and loads `/`, so the lab starts its suite again. The app logs nothing for this. `navigator.serviceWorker.register` ends the browser process each time, so a `LAB_PORT=1` run can't pass under Wine. A run on a real Windows computer is the test for the support table.

### In a real window

`rust/examples/window.rs` opens the app in a real webview and runs its checks through the bridge. Its comment lists the checks. To keep the window off your desktop, run it in Xvfb, with X11:

```sh
mkdir -p /tmp/window-check
echo "APP_KEY=base64:$(head -c32 /dev/urandom | base64)" > /tmp/window-check/.env
env -u WAYLAND_DISPLAY GDK_BACKEND=x11 APP_BASE_PATH=/tmp/window-check \
    XDG_DATA_HOME=/tmp/window-check/share \
    xvfb-run -a cargo run --example window --features desktop
```

Without `env -u WAYLAND_DISPLAY`, GTK opens the window on your Wayland desktop. You need Xvfb (`xorg-x11-server-Xvfb` on Fedora, `xvfb` on Debian and Ubuntu).

Two checks need more than the example:

- **Close the window as a window manager does.** Send the window the `WM_DELETE_WINDOW` client message. With no window manager, `xdotool windowquit` does not close it.
- **The save dialog.** rfd asks the desktop portal over D-Bus. Run the example in `dbus-run-session`, with `XDG_CURRENT_DESKTOP=GNOME` and a `portals.conf` that picks the `gtk` portal, both set before `dbus-run-session` starts. Then start a second copy with `window-check://download`, and answer the dialog with `xdotool`.

## Change the site

Zensical builds the site from `docs/`. The English site is the home page `docs/index.md`, the guide in `docs/guide/`, and the reference: the architecture, the protocol of the window, and the decisions. The Arabic site is `docs/ar/`: its own home page and guide. `zensical.toml` and `zensical.ar.toml` hold the navigation of each. The theme files are in `docs/assets/`, and the install scripts are `docs/install.sh` and `docs/install.ps1`.

`make site` installs the pinned version of Zensical into `dist/`, builds both sites into `dist/site`, and writes the diagrams in the colors of the site. To preview the English site while you write, run `make site-serve`. To check both sites, build them and serve `dist/site` under the path of the published site:

```sh
make site-check
mkdir -p /tmp/preview && ln -sfn "$PWD/dist/site" /tmp/preview/laravel-pack
python3 -m http.server -d /tmp/preview 8000
```

Then open `http://127.0.0.1:8000/laravel-pack/`.

When you change a page of the guide, change its Arabic page in `docs/ar/guide/` in the same change. Each Arabic heading keeps the anchor of the English heading, such as `## النافذة {#the-window}`, so the links between pages are the same in both languages. The reference has no Arabic copy: an Arabic page links to it from its own folder, such as `../../architecture/#the-parts`, and Zensical turns that into the link to the English page.

The packing machine in the hero is written into both home pages by `scripts/site_machine.py`. After a change to the drawing, run `python3 scripts/site_machine.py`. Its colors come from the tokens in `docs/assets/tokens.css`. See [Design system of the site](docs/design.md) for the colors and the other tokens.

The build stops on a warning, such as a link to a page that is not there. `make site-check` then fails when a page links to a local file that is not there, or to an anchor that the page does not have. A link from the guide to a file outside `docs/` breaks on the site: use a full GitHub URL for it. CI also runs `shellcheck` on `install.sh` and PSScriptAnalyzer on `install.ps1`. The Pages workflow deploys the site from `main`.

The site serves its own fonts from `docs/assets/fonts/`, so a page sends no request to another host. The fonts are Ubuntu and Ubuntu Mono for Latin text and code, Noto Kufi Arabic for the Arabic interface, and Noto Naskh Arabic for Arabic paragraphs. `docs/assets/fonts/fonts.css` has one `@font-face` rule for each file. Each rule has a `unicode-range`, so a browser loads only the files for the characters of the page. The licenses are in the same folder: the SIL Open Font License for the Noto fonts, and the Ubuntu Font Licence for Ubuntu and Ubuntu Mono.

## Change the config

When you change a field of `laravel-pack.json`, change these together. A test fails when they differ:

- `internal/config/config.go`
- `laravel-pack.schema.json`
- the full example in `docs/guide/configuration.md`, and its copy in `internal/config/testdata/full.json`

## Commit messages

Write each commit message as a [Conventional Commit](https://www.conventionalcommits.org): `type(scope): subject`, such as `feat(config): add linux.depends`. The commit-msg hook checks it.

Release Please reads these messages. It opens a release pull request with the next version and the changelog:

- `feat` raises the minor version.
- `fix` raises the patch version.
- `!` after the type, or a `BREAKING CHANGE:` footer, raises the major version. Before 1.0.0 it raises the minor version.

Merge pull requests with a squash merge, and give the pull request a title in the same form. The title becomes the commit message on `main`.

When you merge the release pull request, the release workflow uploads the CLI binaries and the schema to the GitHub release. Then it starts `publish-crate.yml`, which publishes the crate `laravel-pack` to crates.io at the same version. `laravel-pack init` adds the crate at the CLI's version to a Rust app, so a release whose crate is not on crates.io breaks `init` for Rust apps. To publish a release again, run `gh workflow run publish-crate.yml -f tag=<tag>`. A version that is already on crates.io is not published again.

`publish-crate.yml` gets its crates.io token in one of two ways:

- Trusted publishing, when the crate's settings on crates.io name a trusted publisher: GitHub, the owner `mohamed-rekiba`, the repository `laravel-pack`, and the workflow `publish-crate.yml`. The run trades its GitHub identity for a token that lasts 30 minutes, so the repository keeps no token.
- The `CARGO_REGISTRY_TOKEN` secret, an API token from crates.io with the scopes `publish-new` and `publish-update` for the crate `laravel-pack`. crates.io allows trusted publishing only for a crate that exists, so the first release of the crate needs this secret. After it, set the trusted publisher, and delete the secret.
