package config

import "testing"

func TestSchemaURLPinsAReleaseOnly(t *testing.T) {
	for version, want := range map[string]string{
		"v0.1.0":                             releases + "download/v0.1.0/laravel-pack.schema.json",
		"v1.12.3":                            releases + "download/v1.12.3/laravel-pack.schema.json",
		"":                                   latestSchema,
		"(devel)":                            latestSchema,
		"v0.1.1-0.20261206000000-abcdef1234": latestSchema,
	} {
		if got := SchemaURL(version); got != want {
			t.Errorf("SchemaURL(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestSchemaVersionReadsTheReleaseOfAURL(t *testing.T) {
	for url, want := range map[string]string{
		SchemaURL("v0.2.0"): "v0.2.0",
		latestSchema:        "",
		"https://example.com/laravel-pack.schema.json":                                                   "",
		"https://raw.githubusercontent.com/mohamed-rekiba/laravel-pack-go/main/laravel-pack.schema.json": "",
	} {
		if got := SchemaVersion(url); got != want {
			t.Errorf("SchemaVersion(%q) = %q, want %q", url, got, want)
		}
	}
}
