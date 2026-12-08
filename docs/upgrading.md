# Upgrading

Each section lists the changes an app needs for a release that breaks it. Run the commands from the root of the app.

## The next release

The config has a simpler shape, and the binary no longer embeds the assets folder by default. See [decision 0015](adr/0015-a-simpler-config-and-the-assets-folder-beside-the-binary.md).

1. Update the CLI and the runtime library:

   ```sh
   go get -tool github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack@latest
   ```

2. Run `init`:

   ```sh
   go tool laravel-pack init
   ```

   When `laravel-pack.json` has `mode`, `android`, or `ios`, `init` moves it to the new shape and prints each change:

   - `"mode": "desktop"` becomes a `"window"` block. `"mode": "embed"` goes.
   - The `android` and `ios` blocks go.
   - `"assets": {"embed": true}` keeps the build of one file.

   Until then, `check` and `build` stop and name this step.

3. When the config has none of `mode`, `android`, or `ios`, `init` leaves it as it is. Its next build ships the assets folder next to the binary. To keep one file, add this to `laravel-pack.json`:

   ```json
   "assets": { "embed": true }
   ```

4. To ship the assets folder next to the binary, remove `"embed": true`. Then deploy each target folder, not one file. See [Targets](targets.md).

5. In scripts, use `init --desktop` in place of `init --mode desktop`.

6. Run `go tool laravel-pack check`. Then commit `laravel-pack.json` and `laravelpack_gen.go`.
