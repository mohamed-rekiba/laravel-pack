# The assets folder ships beside the binary

## Status

accepted

## Decision

By default, the binary does not embed the assets folder. Each binary target is a folder that holds the binary and the assets folder. `assets.embed: true` puts the assets folder inside the binary, and the binary target is one file.

At run time, the app reads the folder that `LARAVEL_PACK_ASSETS` names. Without it, the app reads `assets.dir` next to the binary, after it follows symlinks to the binary. In a macOS app bundle, the folder is in `Contents/Resources`.

## Why

A developer may want the assets folder as files on disk: to change a file of the frontend with no new build, to serve it with a web server in front of the app, or to keep the binary small. One file suits a deploy that copies one file. Both are common, so the config chooses.

We weighed:

- **Embed by default.** A deploy is one file, but a developer who wants the folder must find the setting.
- **The folder by default.** The binary stays small, and the files of the frontend stay visible and replaceable. This is the choice.

## Cost

- A deploy copies a folder, not one file. The `.tar.gz` and `.zip` pack the folder.
- The app stops with an error when it finds no assets folder.
- The `.deb` and `.rpm` install the app in `/usr/lib/<slug>`, with a symlink at `/usr/bin/<slug>`.

## Where

- [The guide: the assets folder](../guide/assets.md)
- `assets.go`, `cmd/laravel-pack/targets.go`, `rust/src/files.rs`
