# Upgrading

Each section lists the changes an app needs for a release that breaks it. Run the commands from the root of the app.

## 0.3.0

The module path is now `github.com/mohamed-rekiba/laravel-pack`. It was `github.com/mohamed-rekiba/laravel-pack-go`.

1. Replace the CLI. While `go.mod` lists both, `go tool laravel-pack` names two tools, so remove the old one first:

   ```sh
   go mod edit -droptool=github.com/mohamed-rekiba/laravel-pack-go/cmd/laravel-pack
   go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack@latest
   ```

2. Run `init`:

   ```sh
   go tool laravel-pack init
   ```

   It changes the import in `main.go`, writes the generated file with the new imports, and runs `go mod tidy`, which removes the old module from `go.mod`. Until then, `build` stops and names this step.

3. In `laravel-pack.json`, set `$schema` to the URL that `check` prints. `init` does not change an existing config.

4. Run `go tool laravel-pack check`. Then commit `main.go`, `go.mod`, `go.sum`, and `laravelpack_gen.go`.
