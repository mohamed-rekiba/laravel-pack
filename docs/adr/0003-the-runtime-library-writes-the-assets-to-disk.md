# The runtime library writes the assets to disk

## Status

accepted

## Decision

On each start, the runtime library copies the assets to `public/` in the data directory, and the app serves them from there. The assets come from the assets folder, or from the binary when it embeds them. When the assets folder is that `public/`, the runtime library uses it as it is.

## Why

The Laravel for Go framework reads `public/` and the Vite manifest from disk, from the app's root. It has no option to read them from an `fs.FS` in memory, or from a second folder.

We weighed:

- **Serve the files from memory.** It needs a change to the framework, or a copy of its code for static files and Vite.
- **Write them to disk.** It works with the framework as it is. This is the choice.

The runtime library writes only the files that changed, and the Vite manifest last, so a page never asks for a file that is not there yet.

## Cost

- The data directory holds a copy of the assets, a few megabytes for a usual app.
- The data directory must be writable. A read-only container needs `APP_BASE_PATH` set to a writable volume.

## Where

- [Architecture: what `pack.Run` does](../architecture.md#what-packrun-does)
- `assets.go`, `rust/src/files.rs`
