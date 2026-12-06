# Build and sign every target in Go

## Status

accepted

## Decision

The CLI makes the icons, the Windows resources, the app bundle, the archives, and the OS packages with Go libraries, and signs the `.deb` and `.rpm` with GPG in Go. It needs no tool besides Go itself. It runs the sign command of the config for each Windows `.exe` and each macOS app bundle.

## Why

The usual tools differ on each platform: `iconutil` runs only on macOS, `png2icns` and ImageMagick are not on every computer, and `dpkg-deb` and `rpmbuild` run only on Linux. A developer on any platform should build every target that CGO does not stop.

The CLI uses:

- `github.com/goreleaser/nfpm/v2` for the `.deb` and the `.rpm`, and for their GPG signatures;
- `github.com/tc-hib/winres` for the icon, the version, and the manifest inside the `.exe`;
- `github.com/jackmordaunt/icns/v3` for the `.icns`;
- `golang.org/x/image/draw` to scale the app icon;
- the standard library for `.zip` and `.tar.gz`.

Windows Authenticode and macOS notarization have no Go tool we can trust, so the developer's sign command runs the vendor tool, as [decision 0007](0007-harden-and-sign-each-build.md) says.

Each target holds the same bytes when it is made again from the same source. The archives and the packages take their time from `SOURCE_DATE_EPOCH`, or else from the last commit of the app. The `.rpm` names a fixed build host.

This record replaces [decision 0004](0004-build-every-target-in-go.md). That record said the CLI does not sign targets, which stopped being true with decision 0007.

## Cost

- The CLI and the runtime library are one Go module. So the `go.mod` and `go.sum` of each app list the modules of nfpm, winres, and icns, though the app binary does not link them.
- nfpm sets the lowest Go version of this module. The CLI pins an nfpm release that needs no newer Go than this module does.
- An app with no commit and no `SOURCE_DATE_EPOCH` gets the time of the build in its archives, so two builds differ. The CLI warns about it.
- The `.deb` names the Debian and Ubuntu packages of GTK4 and WebKitGTK. Another Debian-based distribution with other package names needs `linux.depends.deb`.
- A signed target differs from one build to the next, because a signature holds the time it was made.

## Where

- [Targets](../targets.md)
- [Architecture: what the CLI does](../architecture.md#what-the-cli-does)
- [Securing an app: signing](../securing-an-app.md#signing)
- `cmd/laravel-pack/targets.go`, `internal/icons`, `internal/targets`
