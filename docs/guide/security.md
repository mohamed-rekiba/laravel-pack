# Security

Treat the binary as public. Anyone who has it can read what it holds, so keep every secret out of it, and prove that each file you ship is yours.

## What the binary shows

| Part | Who can read it | How |
|---|---|---|
| The config, the app icon, and the assets folder | Anyone | `go:embed` keeps the files as they are, so simple tools copy them out. By default the assets folder ships next to the binary, where anyone can read it. The app also writes `public/` to the data directory on each start. A browser downloads the same files from any web app. |
| The Go code | A person with reverse engineering tools | Go compiles to machine code, but the binary keeps the names of functions and types. Tools such as Ghidra rebuild a readable outline from them. |
| Env defaults | Anyone | The binary embeds them: the `env` object of the config, or the env file it names. |

So the binary must not hold a password, an API key, or `APP_KEY`. See [decision 0005](../adr/0005-settings-and-secrets.md).

## Settings and secrets

The app reads each setting from the first of these sources that sets it:

1. The process environment.
2. `.env` in the data directory.
3. In a desktop app, for `APP_KEY` only: the keychain of the operating system.
4. The env defaults of the config.

| Setting | Example | Where it comes from |
|---|---|---|
| A setting that is not secret | `APP_ENV=production`, `LOG_CHANNEL` | The `env` field of the config: an object, or the path of an env file such as `.env.desktop`. The CLI refuses `.env`, which holds the secrets. See [Configuration: env defaults](configuration.md#env-defaults). |
| `APP_KEY` in a desktop app | | The runtime library makes it on the first start and keeps it in the keychain: Keychain on macOS, Credential Manager on Windows, and the Secret Service on Linux. Without a keychain, it appends it to `.env` in the data directory, with mode `600`. |
| A secret of a server | `APP_KEY`, `DATABASE_URL`, `MAIL_PASSWORD` | The operator sets it where the app runs: in the environment, a systemd `EnvironmentFile`, a Docker or Kubernetes secret, or `.env` in the data directory. |
| A secret of a paid service in a desktop app | A payment or an AI API key | It cannot live on the end user's computer. Run a server that holds the key, and have the app call that server with the end user's own login. |

The data directory has mode `700`, so other users of the computer cannot read it.

## The build

The CLI always:

- builds with `-trimpath`, so the binary holds no paths of your computer;
- stops when a binary still holds your home folder, and names the path. A `replace` line in `go.mod` with an absolute path to a folder in your home folder writes that path into the binary: use a relative path;
- builds with `-ldflags="-s -w -buildid= -B none"`, so the binary holds no symbol table, no debug data, and no build ID;
- makes the same bytes from the same source, Go version, and config. A desktop build for Linux also needs the same C compiler and libraries;
- writes `SHA256SUMS` to the output folder, with one line for each target.

It does not obfuscate or pack the binary. See [decision 0006](../adr/0006-build-and-sign-every-target-in-go.md).

## Signing

Signing proves that you made a file, and that no one changed it. Each platform checks it before it runs the app.

| Platform | How the CLI signs | What you provide |
|---|---|---|
| Linux | It signs the `.deb` and `.rpm` with GPG. | `LARAVEL_PACK_GPG_KEY`: the path of an armored private key. `LARAVEL_PACK_GPG_PASSPHRASE`: its passphrase, when it has one. |
| Windows | It runs `windows.sign` on each `.exe`, before it makes the `.zip`. | A code signing certificate, and a sign command, such as one that runs `signtool`. |
| macOS | It runs `macos.sign` on each app bundle, before it makes the `.zip`. | An Apple Developer ID certificate, and a sign command that signs and notarizes, such as one that runs `rcodesign`. |

Keep keys and passwords out of the config and the repository. A sign command reads them from the environment. See [Configuration: sign commands](configuration.md#sign-commands).

## Shipping a release

Publish `SHA256SUMS` with each release, and attest it on GitHub, so an end user can check where each file came from:

```yaml
permissions:
  contents: read
  id-token: write
  attestations: write
  artifact-metadata: write

steps:
  - uses: actions/checkout@v7
  - uses: actions/setup-go@v7
    with:
      go-version-file: go.mod
  - run: go run github.com/mohamed-rekiba/laravel-pack/cmd/laravel-pack@latest build
  - uses: actions/attest@v4
    with:
      subject-checksums: dist/SHA256SUMS
```

An end user checks a file with:

```sh
gh attestation verify notes-1.2.0-linux-amd64 --repo example/notes
```

## Installing the CLI

The install scripts on the site, `install.sh` and `install.ps1`, download the CLI binary and `SHA256SUMS` from the GitHub release, over HTTPS. They compare the SHA-256 of the binary with its line in `SHA256SUMS`, and stop before they install when the two differ. Both files come from the same release, so this check finds a broken or changed download, not a changed release. To check where the binary came from, read the script first, then compare the sums with the release page on GitHub.

## The running app

In the port mode, the app's server listens on `127.0.0.1` and answers only the window. On each start, the runtime library makes a launch secret that only the window knows, and the server answers `403` to each request without it. In the no-port mode, the app has no port, and only the window reaches it. See [decision 0008](../adr/0008-a-window-with-a-port-or-with-none.md).

In the port mode, the webview keeps the app's cookies, among them the session cookie. On Linux, WebKitGTK keeps them as plain text in `~/.local/share/<identifier>/cookies`. The runtime library makes that folder private, mode `700`, so only the user can read the file. In the no-port mode, the runtime library keeps the cookies itself, encrypted with the app's key.
