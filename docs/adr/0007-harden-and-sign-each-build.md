# Harden and sign each build

## Status

accepted

## Decision

The CLI always builds with `-trimpath` and `-ldflags="-s -w -buildid="`, makes the same bytes from the same source, and writes a `SHA256SUMS` file to the output folder.

Signing is opt-in, because it needs the developer's own key:

- The CLI signs the `.deb` and `.rpm` with GPG when `LARAVEL_PACK_GPG_KEY` is set.
- The CLI runs the sign command of the config on each Windows `.exe` and each macOS app bundle.

The CLI does not obfuscate or pack the binary.

## Why

The Go code in the binary can be read with reverse engineering tools, and the embedded assets can be read with no tools at all. No build option changes that. What a build can do is:

- **Show less.** `-trimpath` removes the paths of the developer's computer. `-s -w` removes the symbol table and the debug data. An empty build ID removes the last value that changes from one build to the next.
- **Prove where a file came from.** The same source gives the same bytes, so anyone can build it again and compare. `SHA256SUMS` lets an end user check a download. A signature proves the developer made the file, and the operating system checks it: SmartScreen on Windows, Gatekeeper on macOS, and the package manager on Linux.

We weighed:

- **Obfuscate with garble.** It renames identifiers and encrypts strings. It slows a reader down but does not stop one, and it can break code that uses reflection, such as Wails bindings.
- **Pack with UPX.** Antivirus tools often flag packed Go binaries.
- **Sign in Go for every platform.** nfpm signs the `.deb` and `.rpm` in Go. Windows Authenticode and macOS notarization have no Go tool we can trust, so the developer's sign command runs the vendor tool, such as `signtool` or `rcodesign`.

## Cost

- A crash in a built app shows function names but no file paths. A crash report needs the version, so the developer can build that version again and read the lines.
- The sign command runs a program that the config names. The CLI runs it with no shell, but the program has the rights of the developer who runs the build.
- Windows and macOS signing need the developer's certificate, from Microsoft and Apple. laravel-pack-go does not provide them.

## Where

- [Targets: what the CLI adds to each build](../targets.md#what-the-cli-adds-to-each-build)
- [Configuration: sign commands](../configuration.md#sign-commands)
- [Securing an app](../securing-an-app.md)
- `cmd/laravel-pack`, `internal/build`
