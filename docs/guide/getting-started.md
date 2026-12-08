# Getting started

This page sets up a Laravel for Go app and builds it. For a Laravel for Rust app, see [Rust apps](rust.md).

## 1. Add the CLI to the app

Run this in the root of the app:

```sh
go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack
```

It adds the CLI as a tool of the app, and the runtime library as a dependency. `go.mod` pins both, so each developer of the app runs the same version. Run the CLI with `go tool laravel-pack`.

To run the CLI outside an app, install the release binary. On Linux and macOS:

```sh
curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
```

On Windows:

```powershell
powershell -ExecutionPolicy Bypass -c "irm https://mohamed-rekiba.github.io/laravel-pack/install.ps1 | iex"
```

The script checks the binary against the release's `SHA256SUMS`, and installs nothing when they do not match. Set `LARAVEL_PACK_VERSION` to install one release, such as `v0.6.0`, and `LARAVEL_PACK_INSTALL_DIR` to pick the folder. Then run `laravel-pack` in place of `go tool laravel-pack`.

## 2. Set up the app

For a desktop app:

```sh
go tool laravel-pack init --desktop
```

For a server, leave out `--desktop`. `init` makes each change that the app needs, and prints each one:

- It writes `laravel-pack.json`, with `$schema` pinned to the CLI's version.
- For a desktop app, it writes a placeholder app icon, when there is none.
- It changes `laravel.Run` in `main.go` to `pack.Run`.
- It writes the generated file, `laravelpack_gen.go`. Commit it with the app.
- It adds the output folder to `.gitignore`, and runs `go mod tidy`.

`init` does not replace a file that is there, so you can run it again. `--dry-run` prints the changes and makes none.

After `init`, `main.go` holds one call:

```go
func main() {
	pack.Run(bootstrap.Options())
}
```

`go run .` and `go test ./...` work as before. Only `laravel-pack build` turns laravel-pack on.

## 3. Fill in the config

Open `laravel-pack.json`. Set the name, the identifier, and the app icon, and add the platforms that you ship:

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

With `$schema`, your editor completes and checks each field. [Configuration](configuration.md) lists every field.

## 4. Check and build

```sh
go tool laravel-pack doctor
go tool laravel-pack build
```

`doctor` checks the app and this computer, and prints the fix of each problem. `build` builds the frontend, then each target of each platform, into `dist/`. To build one platform, add `--platform linux`, `--platform windows`, or `--platform macos`.

## 5. Run it

Each binary target is a folder that holds the binary and the assets folder:

```text
dist/notes-1.0.0-linux-amd64/
  notes
  public/
```

Run the binary in that folder:

```sh
./dist/notes-1.0.0-linux-amd64/notes
```

A desktop app opens its window. A server listens on `127.0.0.1:8000`. To ship one file with the assets inside it, see [The assets folder](assets.md).

## Next

- [Servers](servers.md) or [Desktop apps](desktop-apps.md), for the kind of app you ship.
- [Targets](targets.md), for what the end user installs.
- [Security](security.md), before you ship a release.
