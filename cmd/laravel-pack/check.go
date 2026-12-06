package main

import (
	"errors"
	"fmt"
	"image"
	_ "image/png" // The app icon is a PNG.
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// minIconSize is the smallest width of the app icon, in pixels.
const minIconSize = 512

func checkCommand(args []string, dir string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		say(stderr, "laravel-pack check: takes no arguments\n")
		return 2
	}
	_, warnings, err := checkApp(dir)
	for _, warning := range warnings {
		say(stderr, "warning: %s\n", warning)
	}
	if err != nil {
		say(stderr, "laravel-pack check: %v\n", err)
		return 1
	}
	say(stdout, "%s is valid.\n", config.File)
	return 0
}

// checkApp reads the config of the app in dir and checks it and the app icon.
// An error stops a build. A warning does not.
func checkApp(dir string) (config.Config, []string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, config.File))
	if errors.Is(err, os.ErrNotExist) {
		return config.Config{}, nil, fmt.Errorf("%s is not there: run go tool laravel-pack init", config.File)
	}
	if err != nil {
		return config.Config{}, nil, err
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		return config.Config{}, nil, err
	}
	if err := checkIcon(filepath.Join(dir, filepath.FromSlash(cfg.Icon))); err != nil {
		return config.Config{}, nil, fmt.Errorf("%s: icon: %w", config.File, err)
	}
	return cfg, schemaWarnings(cfg.Schema, moduleVersion()), nil
}

// checkIcon checks that the app icon is a square PNG of at least 512 pixels.
func checkIcon(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	icon, format, err := image.DecodeConfig(file)
	if err != nil || format != "png" {
		return fmt.Errorf("%s is not a PNG", path)
	}
	if icon.Width != icon.Height || icon.Width < minIconSize {
		return fmt.Errorf("%s is %dx%d: it must be square, and at least %dx%d", path, icon.Width, icon.Height, minIconSize, minIconSize)
	}
	return nil
}

// schemaWarnings warns when $schema is not set, or pins a release other than
// the one of the CLI. Then the editor checks fields that this CLI does not
// read, or misses fields that it does.
func schemaWarnings(schema, cliVersion string) []string {
	want := config.SchemaURL(cliVersion)
	if schema == "" {
		return []string{fmt.Sprintf("$schema is not set: set it to %s", want)}
	}
	if strings.HasPrefix(schema, "https://"+oldModule+"/") {
		return []string{fmt.Sprintf("$schema points at %s, the module path before %s: set it to %s", oldModule, oldModuleUntil, want)}
	}
	pinned := config.SchemaVersion(schema)
	if pinned == "" || !config.IsRelease(cliVersion) || pinned == cliVersion {
		return nil
	}
	return []string{fmt.Sprintf("$schema is the schema of %s, but this CLI is %s: set it to %s", pinned, cliVersion, want)}
}
