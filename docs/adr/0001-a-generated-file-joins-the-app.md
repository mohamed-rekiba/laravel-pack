# A generated file joins the app

## Status

accepted

## Decision

The CLI writes `laravelpack_gen.go` into the root of a Go app before each build, with the build tag `laravelpack`. The file embeds the config, the app icon, and the env file, and hands them to the runtime library. When `assets.embed` is `true`, it also embeds the assets folder. For a desktop app, it imports `desktop`.

## Why

`go:embed` embeds only files in the folder of its own package, or below it. The config and the assets folder are in the app, so the embed must be in the app's `main` package. The runtime library cannot hold it.

We weighed:

- **The developer writes the embed file.** Each app copies the same code, and the copy drifts from the config.
- **The runtime library reads every file from a path at run time.** Then the binary cannot carry its own config and icon.
- **The CLI writes the file.** The developer writes one line in `main.go`, and the file always matches the config. This is the choice.

The build tag keeps `go build`, `go test`, and `go run .` of the app as they are without laravel-pack. Only the CLI builds with the tag.

## Cost

- The app has a file that the developer does not edit, but must commit. Without it, `go mod tidy` removes the modules that only the file imports, such as Wails.
- A build with the tag but not through `laravel-pack build`, such as `go build -tags laravelpack`, uses a generated file that may not match the config.

## Where

- [Architecture: the generated file](../architecture.md#the-generated-file)
- `internal/generate`, `pack.go`
