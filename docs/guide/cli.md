# The CLI

Run the CLI from the root of the app. In a Go app, run it as `go tool laravel-pack`, so it matches the version in `go.mod`. With the release binary, run `laravel-pack`.

| Command | What it does |
|---|---|
| [`init`](#init) | Sets up the app. |
| [`check`](#check) | Checks the config and the app icon. |
| [`doctor`](#doctor) | Checks the app and this computer for a build, and builds nothing. |
| [`build`](#build) | Builds the frontend and each target. |
| `version` | Prints the version of the CLI. |

A command ends with `0` when it succeeds, `1` when a check or the build fails, and `2` for a wrong command or flag.

## init

```sh
laravel-pack init [--desktop] [--dry-run]
```

`init` makes each change that the app needs, and prints each one:

- It writes `laravel-pack.json`, with `$schema` pinned to the CLI's version. `--desktop` writes the config of a desktop app, with a `window` block.
- For a desktop app, it writes a placeholder app icon, when there is none.
- In a Go app, it changes the one `laravel.Run` call in `main.go` to `pack.Run`, writes the generated file `laravelpack_gen.go`, and runs `go mod tidy`.
- In a Rust app, it adds the crate and changes `main`. See [Rust apps](rust.md).
- It adds the output folder to `.gitignore`.

It does not replace a file that is there, so you can run it again. When it cannot make a change, such as in a `main` of another form, it lists the change under "Left to do". `--dry-run` prints the changes and makes none.

## check

```sh
laravel-pack check
```

`check` checks the config, the env file, and the app icon, with the rules of [Configuration](configuration.md#rules-the-cli-checks). It names the field and the rule of each error.

It warns, and goes on, when:

- `$schema` is not set, or pins a release other than the CLI's;
- the app requires a release of the runtime library other than the CLI's: in `go.mod`, or in `Cargo.toml` for a Rust app. A `replace` or a path dependency gets no warning;
- `port` is `false` on a platform where the no-port mode is not verified.

## doctor

```sh
laravel-pack doctor
```

`doctor` runs each check of `build`, and builds nothing. It checks the config, the app icon, `main`, and the platforms. Then it checks this computer:

- `go`, or `cargo` and `rustup` for a Rust app, and the Rust target of each platform;
- the command of `assets.command`;
- for a desktop app on Linux: the C compiler of a Go app, and the GTK and WebKitGTK headers, with `pkg-config`.

It goes on after a failed check, prints the fix of each problem, and ends with `1` when a check failed.

## build

```sh
laravel-pack build [--platform linux|windows|macos] [--skip-assets]
```

`build` builds each platform of the config, or the one that `--platform` names. When the config names no platform, it builds the binary for this computer. For each build, it:

1. checks the config and `main`, as `check` does;
2. runs `assets.command`, unless `--skip-assets` is set, and checks that the assets folder holds `build/manifest.json`;
3. writes the generated file;
4. builds the binary for each architecture, with the hardening flags. For Windows, it puts the app icon, the version, and a manifest into the `.exe`;
5. runs `windows.sign` on each `.exe`;
6. makes each target, and for macOS runs `macos.sign` on each app bundle before it makes the `.zip`. It signs the `.deb` and `.rpm` when `LARAVEL_PACK_GPG_KEY` is set;
7. writes `SHA256SUMS` to the output folder.

The targets are in the output folder, `dist/` by default. See [Targets](targets.md).

`build` stops when:

- a binary holds the path of your home folder, which shows your user name. A `replace` line in `go.mod` with a path in your home folder causes this. Use a relative path, or a module version;
- `public/hot` is there, because the Vite dev server runs;
- the app holds a `.syso` file of its own, because the CLI writes the Windows resources itself.
