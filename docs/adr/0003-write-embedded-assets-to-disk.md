# Write the embedded assets to disk

## Status

accepted

## Decision

On each start, the runtime library writes the embedded assets to `public/` in the data directory, and the app serves them from there.

## Why

The Laravel for Go framework reads `public/` and the Vite manifest from disk, at the app's root. It has no option to read them from an `fs.FS` in memory.

We weighed:

- **Serve the files from memory.** It needs a change to the framework, or a copy of its static file and Vite code.
- **Write them to disk.** It works with the framework as it is. The runtime library writes only the files that changed, so a start after the first one writes nothing.

## Cost

- The data directory holds a copy of `public/`, a few megabytes for a usual app.
- The data directory must be writable. A read-only container needs `APP_BASE_PATH` set to a writable volume.

## Where

- [Architecture: what pack.Run does](../architecture.md#what-packrun-does)
- `assets.go`
