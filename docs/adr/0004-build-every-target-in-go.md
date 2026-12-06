# Build every target in Go

## Status

superseded by 0011

## Decision

The CLI makes the icons, the Windows resources, the app bundle, the archives, and the OS packages with Go libraries. It needs no tool besides Go itself.

## Why

The usual tools differ on each platform: `iconutil` runs only on macOS, `png2icns` and ImageMagick are not on every computer, and `dpkg-deb` and `rpmbuild` run only on Linux. A developer on any platform should build every target that CGO does not stop.

The CLI uses:

- `github.com/goreleaser/nfpm/v2` for the `.deb` and the `.rpm`;
- `github.com/tc-hib/winres` for the icon, the version, and the manifest inside the `.exe`;
- `github.com/jackmordaunt/icns/v3` for the `.icns`;
- the standard library for PNG sizes, `.ico`, `.zip`, and `.tar.gz`.

## Cost

- Three more dependencies in the CLI. The app does not link them, because the app imports only the runtime library.
- The CLI does not sign or notarize targets. Those need the tools and the accounts of each platform.

## Where

- [Targets](../targets.md)
- `internal/icons`, `internal/targets`
