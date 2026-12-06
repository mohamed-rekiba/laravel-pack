# Contributing

## Set up

You need:

- Go, at the version in `go.mod`.
- [pre-commit](https://pre-commit.com).
- A C compiler and the GTK3 and WebKitGTK 4.1 headers: `webkit2gtk4.1-devel` on Fedora, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Debian and Ubuntu. `make test` builds the desktop package with CGO, so it needs them.

Then install the Git hooks:

```sh
make hooks
```

## Check a change

```sh
make check
```

It runs gofmt, `go vet` for Linux, Windows, and macOS, golangci-lint, and the tests. CI runs the same checks, plus every pre-commit hook on all files.

When you change a field of `laravel-pack.json`, change these together. A test fails when they differ:

- `internal/config/config.go`
- `laravel-pack.schema.json`
- the full example in `docs/configuration.md`, and its copy in `internal/config/testdata/full.json`

## Commit messages

Write each commit message as a [Conventional Commit](https://www.conventionalcommits.org): `type(scope): subject`, such as `feat(config): add linux.depends`. The commit-msg hook checks it.

Release Please reads these messages. It opens a release pull request with the next version and the changelog:

- `feat` raises the minor version.
- `fix` raises the patch version.
- `!` after the type, or a `BREAKING CHANGE:` footer, raises the major version. Before 1.0.0 it raises the minor version.

Merge pull requests with a squash merge, and give the pull request a title in the same form. The title becomes the commit message on `main`.
