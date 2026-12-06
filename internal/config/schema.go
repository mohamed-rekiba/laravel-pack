package config

import (
	"regexp"
	"runtime/debug"
	"strings"
)

const (
	// Module is the module path of laravel-pack-go.
	Module = "github.com/mohamed-rekiba/laravel-pack-go"

	releases     = "https://github.com/mohamed-rekiba/laravel-pack-go/releases/"
	schemaFile   = "/laravel-pack.schema.json"
	latestSchema = releases + "latest/download" + schemaFile
)

// releasePattern matches a release tag. A pseudo-version, such as
// v0.1.1-0.20261206000000-abcdef123456, names a commit and not a release.
var releasePattern = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// SchemaURL returns the URL of the schema of a release, such as v0.1.0. For
// a version that is not a release, it returns the URL of the latest release.
func SchemaURL(version string) string {
	if !IsRelease(version) {
		return latestSchema
	}
	return releases + "download/" + version + schemaFile
}

// SchemaVersion returns the release that a schema URL pins, or "" for the
// latest release or a URL that is not a release URL.
func SchemaVersion(url string) string {
	version, ok := strings.CutPrefix(url, releases+"download/")
	if !ok {
		return ""
	}
	version, ok = strings.CutSuffix(version, schemaFile)
	if !ok || !IsRelease(version) {
		return ""
	}
	return version
}

// IsRelease reports whether version names a release, such as v0.1.0, and not
// a pseudo-version or a build from source.
func IsRelease(version string) bool {
	return releasePattern.MatchString(version)
}

// ModuleVersion returns the version of laravel-pack-go that the running
// binary was built from: the main module under go run or go install, or a
// dependency under go tool. It is "" for a build from source.
func ModuleVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	modules := append([]*debug.Module{&info.Main}, info.Deps...)
	for _, m := range modules {
		if m.Path != Module {
			continue
		}
		if m.Replace != nil {
			return m.Replace.Version
		}
		return m.Version
	}
	return ""
}
