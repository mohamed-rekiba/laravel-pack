# A Rust runtime library, behind a feature

## Status

accepted

## Decision

laravel-pack ships a second runtime library, the crate `laravel-pack` in `rust/`, for Laravel for Rust apps. It does what the Go runtime library does, and its window uses wry and tao. The same CLI builds both kinds of app from the same `laravel-pack.json`.

A Rust app depends on the crate as an optional dependency. `src/main.rs` calls `laravel_pack::run` only with the `laravel-pack` feature, which `laravel-pack build` turns on. The generated file, `src/laravelpack_gen.rs`, stays out of git.

## Why

A Laravel for Rust app has the same needs as a Laravel for Go app: it reads `public/`, `resources/`, and `storage/` from disk, and it needs a server to run. One CLI and one config keep one way to ship an app.

- **wry and tao.** The webview and window crates of Tauri, without Tauri's build tool, config, and bundler, which would compete with laravel-pack's.
- **A plain `cargo build` still works.** Without the feature, `main` names neither the generated file nor the crate, so `cargo build`, `cargo run`, and `cargo test` work on a fresh clone.
- **The generated file changes with each frontend build.** It lists each embedded file, and laravel-rust reads its views at run time, so the binary embeds `resources/views`. A committed file would change with each frontend build.

## Cost

- Two runtime libraries to keep in step. A change to one needs the same change in the other.
- The crate has its own releases on crates.io, with the same version as the CLI.
- A Rust desktop app for Linux uses GTK3 and WebKitGTK 4.1, not the GTK4 and WebKitGTK 6.0 of a Go app.
- `main` has two forms, one for each side of the feature. The app cannot rename the dependency, because the CLI turns on the feature by its name.

## Where

- [The guide: Rust apps](../guide/rust.md)
- `rust/`, `cmd/laravel-pack/rust.go`, `internal/generate/rust.go`
