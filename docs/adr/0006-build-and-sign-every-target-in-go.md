# Build and sign every target in Go

## Status

accepted

## Decision

The CLI makes the icons, the Windows resources, the app bundle, the archives, and the OS packages with Go libraries, and signs the `.deb` and `.rpm` with GPG in Go. It runs the sign command of the config on each Windows `.exe` and each macOS app bundle.

Each build is hardened the same way: `-trimpath` and `-ldflags="-s -w -buildid= -B none"`, the same bytes from the same source, a check that the binary holds no home folder, and `SHA256SUMS` in the output folder. The CLI does not obfuscate or pack the binary.

## Why

The usual tools differ on each platform: `iconutil` runs only on macOS, and `dpkg-deb` and `rpmbuild` run only on Linux. A developer on any platform should build every target that CGO does not stop. The CLI uses:

- `github.com/goreleaser/nfpm/v2` for the `.deb` and the `.rpm`, and their GPG signatures;
- `github.com/tc-hib/winres` for the icon, the version, and the manifest inside the `.exe`;
- `github.com/jackmordaunt/icns/v3` for the `.icns`;
- `golang.org/x/image/draw` to scale the app icon;
- the standard library for `.zip` and `.tar.gz`.

Windows Authenticode and macOS notarization have no Go tool we can trust, so the developer's sign command runs the vendor tool, such as `signtool` or `rcodesign`.

A build cannot hide the code or the embedded files. It can show less, and prove where a file came from: anyone can build a release again and compare the bytes, and an end user can check a download against `SHA256SUMS`.

We weighed:

- **Obfuscate with garble.** It slows a reader down but does not stop one, and it can break code that uses reflection.
- **Pack with UPX.** Antivirus tools often flag packed Go binaries.

## Cost

- The CLI and the Go runtime library are one module, so the `go.mod` of each app lists the modules of nfpm, winres, and icns, though the app binary does not link them.
- An app with no commit and no `SOURCE_DATE_EPOCH` gets the time of the build in its archives, so two builds differ. The CLI warns about it.
- A signed target differs from one build to the next, because a signature holds its own time.
- A crash shows function names but no file paths.
- Windows and macOS signing need the developer's own certificates.

## Where

- [The guide: targets](../guide/targets.md) and [signing](../guide/security.md#signing)
- `internal/targets`, `internal/icons`, `cmd/laravel-pack/targets.go`
