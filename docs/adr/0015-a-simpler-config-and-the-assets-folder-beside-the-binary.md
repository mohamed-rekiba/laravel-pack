# A simpler config, and the assets folder beside the binary

## Status

accepted

## Decision

The binary does not embed the assets folder by default. The build ships the folder next to the binary, and `assets.embed: true` puts it inside the binary, as before.

With this change, the config drops what it no longer needs:

- A `window` block makes the app a desktop app, and an app with no `window` block is a server. There is no `mode` field.
- `assets.dir` is the one field for the assets folder: in the app at build time, and next to the binary at run time.
- The `android` and `ios` blocks go. laravel-pack builds nothing for them.
- `env` is an object, or the path of a file in the `.env` format.
- `icon` is required only for a desktop app.

`laravel-pack init` moves a config of an older release to the new shape, and sets `assets.embed: true` on it, so its build still makes one file.

This keeps [decision 0003](0003-write-embedded-assets-to-disk.md): the runtime library still copies the assets to `public/` in the data directory, because the framework reads them only from there.

## Why

A developer may keep the assets folder as a folder: to change a file of the frontend with no new build, to serve it with a web server in front of the app, or to keep the binary small. One file stays the choice for a deploy that copies one file.

`mode` said the same thing as the `window` block, and a config could set one without the other. The `android` and `ios` blocks set only `port`, for platforms that the CLI does not build. Each of these was a field to read and a rule to check, with no effect on the build.

We weighed:

- **Embed by default, as before.** No change for current apps, but the folder that a developer wants is the choice they must find.
- **Ship the folder by default.** A current app changes, so `init` moves its config and keeps one file. A new app gets the folder.
- **An env file as a second field, `envFile`.** Two fields can conflict. One field that takes an object or a path cannot.

## Cost

- A binary target is a folder, and the archives hold that folder. A deploy copies the folder, not one file.
- The app needs its assets folder at run time. It stops with an error when the folder is not next to the binary and `LARAVEL_PACK_ASSETS` names no other place.
- The `.deb` and `.rpm` install the app in `/usr/lib/<slug>`, with a symlink at `/usr/bin/<slug>`.
- A config of an older release that has `mode`, `android`, or `ios` fails `check` and `build` until `init` moves it.
- A config of an older release with none of these fields looks like a new one, so `init` leaves it, and its next build ships the folder. The developer adds `assets.embed: true` to keep one file. [Upgrading](../upgrading.md) says so.

## Where

- [Configuration: the assets folder](../configuration.md#the-assets-folder)
- [Targets](../targets.md)
- [Upgrading](../upgrading.md)
- `assets.go`, `internal/config/config.go`, `internal/config/env.go`, `cmd/laravel-pack/moveconfig.go`, `cmd/laravel-pack/targets.go`
- `rust/src/files.rs`
