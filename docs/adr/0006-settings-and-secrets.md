# Settings and secrets

## Status

accepted

## Decision

The binary never holds a secret. Each setting comes from the source that owns it:

- **Env defaults**, the `env` object of the config, hold the settings that are not secret, such as `APP_ENV`. The generated file embeds them.
- **`APP_KEY` in desktop mode** is made on the first start, for each install, and kept in the keychain of the operating system. Without a keychain, it is kept in `.env` in the data directory.
- **Every other secret** comes from the place where the app runs: the process environment, or the `.env` in the data directory.

## Why

Anyone with the binary can read the files it embeds. See [Securing an app](../securing-an-app.md#what-the-binary-shows). An `.env` in the binary would give every end user the database password and the API keys of the app. Encrypting it does not help: the key to decrypt it ships in the same binary.

We weighed:

- **Embed `.env`, encrypted.** It hides nothing from a person who looks, and it gives every install the same `APP_KEY`.
- **A `.env` next to the binary only.** It works on a server, where an operator writes it. A desktop app has no operator, so the end user would have to write it.
- **Defaults in the config, secrets at run time, and `APP_KEY` made on each install.** Each setting has one owner. The keychain keeps `APP_KEY` encrypted on disk, and out of backups and synced folders of the data directory.

A desktop app that calls a paid service, such as a payment or an AI API, cannot keep that key on the end user's computer. Such an app calls a server that the developer runs, and that server holds the key.

## Cost

- The CLI refuses an env default whose name looks like a secret, such as `MAIL_PASSWORD`. A setting that is not secret but has such a name must come from the environment.
- The keychain adds a dependency, `github.com/zalando/go-keyring`. On Linux it needs a Secret Service, which GNOME and KDE run. A computer with none uses the `.env` file.
- When the end user deletes the data directory but not the keychain entry, the app keeps the old `APP_KEY`. Cookies stay valid. Nothing else uses the key.

## Where

- [Configuration: env defaults](../configuration.md#env-defaults)
- [Architecture: what pack.Run does](../architecture.md#what-packrun-does)
- [Securing an app](../securing-an-app.md)
- `pack.go`, `key.go`, `internal/config`
