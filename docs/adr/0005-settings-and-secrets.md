# Settings and secrets

## Status

accepted

## Decision

The binary never holds a secret. Each setting comes from the source that owns it:

- **Env defaults**, the `env` field of the config, hold the settings that are not secret, such as `APP_ENV`. The field is an object, or the path of a file in the `.env` format. The generated file embeds them.
- **`APP_KEY` of a desktop app** is made on the first start, for each install, and kept in the keychain of the operating system. Without a keychain, it goes to `.env` in the data directory.
- **Every other secret** comes from the place where the app runs: the process environment, or `.env` in the data directory.

The CLI and the runtime library refuse an env default that looks like a secret, and an env file named `.env`.

## Why

Anyone with the binary can read the files it embeds. An `.env` in the binary gives every end user the database password and the API keys of the app. Encryption does not help, because the key to decrypt it ships in the same binary.

We weighed:

- **Embed `.env`, encrypted.** It hides nothing from a person who looks, and it gives every install the same `APP_KEY`.
- **A `.env` next to the binary only.** It works on a server, where an operator writes it. A desktop app has no operator.
- **Defaults in the config, secrets at run time, and `APP_KEY` made for each install.** Each setting has one owner, and the keychain keeps `APP_KEY` out of backups of the data directory. This is the choice.

A desktop app that calls a paid service, such as a payment or an AI API, cannot keep that key on the end user's computer. It calls a server that the developer runs, and that server holds the key.

## Cost

- A setting that is not secret but has a name like a secret, such as `MAIL_PASSWORD`, must come from the environment.
- The keychain needs a Secret Service on Linux, which GNOME and KDE run. A computer with none uses `.env` in the data directory.
- When the end user deletes the data directory but not the keychain entry, the app keeps the old `APP_KEY`.

## Where

- [The guide: settings and secrets](../guide/security.md#settings-and-secrets)
- `internal/config/env.go`, `key.go`, `rust/src/env.rs`, `rust/src/key.rs`
