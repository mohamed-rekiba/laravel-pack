# A window block makes a desktop app

## Status

accepted

## Decision

An app whose config has a `window` block is a desktop app. An app with no `window` block is a server. The config has no other field for the kind of app.

## Why

The `window` block holds the settings of the window. A separate field for the kind of app would say the same thing, and a config could set one without the other. One source for one fact leaves nothing to check.

An empty block, `"window": {}`, takes each default, so a desktop app needs no more than a server and an app icon.

## Cost

- An app cannot set the window up and build it as a server. To build a server from the same app, use a second config, or remove the block.

## Where

- [The guide: configuration](../guide/configuration.md)
- `internal/config/config.go`
