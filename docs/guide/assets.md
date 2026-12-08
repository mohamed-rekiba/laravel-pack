# The assets folder

The assets folder holds the built frontend and the other files of `public/`, such as `favicon.ico`. `assets.dir` names it: `public` by default. It must hold `build/manifest.json`, which the Vite build writes.

## Next to the binary, or inside it

| `assets.embed` | The binary target | Use it to |
|---|---|---|
| `false`, the default | A folder with the binary and the assets folder | Change a file of the frontend with no new build, serve the files with a web server in front of the app, or keep the binary small. |
| `true` | One file that holds the assets | Deploy by copying one file. |

```json
{ "assets": { "embed": true } }
```

With the default, the build writes:

```text
dist/notes-1.2.0-linux-amd64/
  notes
  public/
```

With `assets.embed` set to `true`, it writes one file, `dist/notes-1.2.0-linux-amd64`. The archives and the packages follow the same choice. See [Targets](targets.md).

## Where the app looks

When the binary does not embed the assets, the app looks in this order:

1. The folder that `LARAVEL_PACK_ASSETS` names, as a path from the folder the app starts in.
2. `assets.dir` next to the binary. The app follows symlinks to the binary first, so a symlink in `/usr/bin` finds the folder in `/usr/lib/<slug>`. In a macOS app bundle, the place is `Contents/Resources/<assets.dir>`.

For example, to keep the assets in a shared folder:

```sh
LARAVEL_PACK_ASSETS=/srv/notes/public ./notes
```

When the folder it finds has no `build/manifest.json`, the app stops with an error that names the folder and `LARAVEL_PACK_ASSETS`.

## How the app uses it

The framework reads `public/` only from the app's root, the data directory. So on each start, the app copies the assets to `public/` in the data directory. It writes only the files that changed, and the Vite manifest last, so a page never asks for a file that is not there yet. When the assets folder is that `public/`, the app uses it as it is, and copies nothing.

## The frontend build

`laravel-pack build` runs `assets.command`, `npm run build` by default, before it builds the app. Set `assets.command` to `[]` to skip it, or pass `--skip-assets` to `build` once. The build stops when `public/hot` is there, because then the Vite dev server runs, and the assets would point at it.
