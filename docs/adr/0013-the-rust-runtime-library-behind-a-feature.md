# The Rust runtime library behind a feature

## Status

accepted

## Decision

A Rust app depends on the crate `laravel-pack` as an optional dependency. `src/main.rs` calls `laravel_pack::run` only with the `laravel-pack` feature, which Cargo makes for the optional dependency, and `laravel-pack build` turns it on. The generated file, `src/laravelpack_gen.rs`, stays out of git, and it embeds the assets folder and `resources/views`.

## Why

- **A plain `cargo build` still works.** The generated file lists each file of the frontend build, so it exists only after `laravel-pack build`. Without the feature, `main` neither names the file nor the crate, so `cargo build`, `cargo run`, and `cargo test` work on a fresh clone, with no generated file and no GTK headers.
- **The generated file changes with each frontend build.** Vite puts a hash in each file name. A committed file would change in each commit that touches the frontend. The Go generated file names only folders, so it stays the same and is committed, as [decision 0001](0001-a-generated-file-joins-the-app.md) says.
- **The views are read at run time.** laravel-rust reads the Blade views from `resources/views` in the data directory, so the binary must embed them with the assets.
- **We weighed** a `build.rs` that writes the file, as the Rust way to generate code. It would run in each `cargo build` of the app, read `laravel-pack.json`, and need the frontend build first. The CLI already holds the config code and runs the frontend build, so it writes the file.

## Cost

- `main` has two forms, one for each side of the feature. `init` writes both only when `main` is in the form of a new app, and else lists the change for the developer.
- The app cannot rename the dependency: the CLI turns on the feature by the name `laravel-pack`.
- A `cargo check --features laravel-pack` fails until `laravel-pack build` wrote the generated file once.

## Where

- [Rust apps](../rust.md)
- `cmd/laravel-pack/rust.go`, `internal/generate/rust.go`
