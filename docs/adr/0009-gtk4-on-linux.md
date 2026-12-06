# GTK4 on Linux

## Status

accepted

## Decision

Desktop mode on Linux builds Wails with its default stack: GTK4 and WebKitGTK 6.0. The CLI sets no `gtk3` tag.

## Why

Wails v3 uses GTK4 and WebKitGTK 6.0 on Linux by default. Its release notes keep the GTK3 stack, behind the `gtk3` tag, only for a time. An app that builds on GTK3 would have to move when Wails drops it.

We weighed:

- **GTK3 and WebKitGTK 4.1, with the `gtk3` tag.** It runs on more old Linux releases, such as Debian 11. Wails keeps it only for a time.
- **GTK4 and WebKitGTK 6.0.** The default of Wails, and the stack it develops. Fedora, Debian 12 and later, and Ubuntu 22.04 and later ship WebKitGTK 6.0.

## Cost

- A desktop build does not run on a Linux release without WebKitGTK 6.0, such as Debian 11.
- The C code of Wails calls X11 functions that GTK4 marks deprecated, so the C compiler prints warnings. The CLI turns off that warning for desktop builds on Linux.

## Where

- [Architecture: what the CLI does](../architecture.md#what-the-cli-does)
- [Configuration: the platforms](../configuration.md#the-platforms)
- [Targets](../targets.md)
- `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml`
