# A generated file joins the app and laravel-pack-go

## Status

accepted

## Decision

The CLI writes `laravelpack_gen.go` into the app before each build, with the build tag `laravelpack`. The file embeds `public/`, the app icon, and the config, and hands them to the runtime library. In desktop mode it also imports `desktop`.

## Why

`go:embed` can only embed files in the folder of its own package, or below it. The app's `public/` is in the app, so the embed has to be in the app's `main` package. The runtime library cannot hold it.

We weighed three ways:

- The developer writes the embed file by hand. Every app would copy the same code, and get it wrong when the config changes.
- The runtime library reads `public/` from a path at run time. Then the app is not one file.
- The CLI writes the file. The developer writes no code besides the one line in `main.go`, and the file always matches the config.

The build tag keeps `go build`, `go test`, and `go run .` of the app as they are without laravel-pack-go. Only the CLI builds with the tag.

## Cost

- The app has a file that the developer does not edit, but must commit. Without the file, `go mod tidy` removes the modules that only the file imports, such as Wails.
- A build with the tag but without `laravel-pack build`, such as `go build -tags laravelpack`, uses a stale generated file.

## Where

- [Architecture: the generated file](../architecture.md#the-generated-file)
- `cmd/laravel-pack`, `internal/generate`
