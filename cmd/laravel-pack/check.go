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
	_, warnings, err := checkApp(dir, detect(dir))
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
func checkApp(dir string, rt appRuntime) (config.Config, []string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, config.File))
	if errors.Is(err, os.ErrNotExist) {
		return config.Config{}, nil, fmt.Errorf("%s is not there: run %s init", config.File, rt.cliCommand())
	}
	if err != nil {
		return config.Config{}, nil, err
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		return config.Config{}, nil, err
	}
	// The binary embeds the env file as it is, so a secret in it must stop
	// the build here, not at the app's start.
	if _, err := cfg.EnvDefaults(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	}); err != nil {
		return config.Config{}, nil, fmt.Errorf("%s: %w", config.File, err)
	}
	if cfg.Icon != "" {
		if err := checkIcon(filepath.Join(dir, filepath.FromSlash(cfg.Icon))); err != nil {
			return config.Config{}, nil, fmt.Errorf("%s: icon: %w", config.File, err)
		}
	}
	warnings := schemaWarnings(cfg.Schema, moduleVersion())
	noPort, _ := cfg.NoPortProblems(rt.name())
	warnings = append(warnings, noPort...)
	more, err := rt.warnings()
	if err != nil {
		return config.Config{}, nil, err
	}
	return cfg, append(warnings, more...), nil
}

// runtimeWarnings warns when the app's go.mod requires a release of the
// runtime library other than the release of the CLI, because then the CLI may
// write a generated file that the library does not take. A replace of the
// runtime library, such as a local copy, gets no warning.
func runtimeWarnings(goMod []byte, cliVersion string) []string {
	if !config.IsRelease(cliVersion) {
		return nil
	}
	required, block := "", ""
	for line := range strings.Lines(string(goMod)) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "//") {
			continue
		}
		verb := block
		switch {
		case block != "" && fields[0] == ")":
			block = ""
			continue
		case block == "" && len(fields) == 2 && fields[1] == "(":
			block = fields[0]
			continue
		case block == "":
			verb, fields = fields[0], fields[1:]
		}
		if len(fields) == 0 || fields[0] != config.Module {
			continue
		}
		switch verb {
		case "replace":
			return nil
		case "require":
			if len(fields) > 1 {
				required = fields[1]
			}
		}
	}
	if required == "" || required == cliVersion {
		return nil
	}
	return []string{fmt.Sprintf("go.mod requires %s %s, but this CLI is %s: run go get -tool %s/cmd/laravel-pack@%s", config.Module, required, cliVersion, config.Module, cliVersion)}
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
	pinned := config.SchemaVersion(schema)
	if pinned == "" || !config.IsRelease(cliVersion) || pinned == cliVersion {
		return nil
	}
	return []string{fmt.Sprintf("$schema is the schema of %s, but this CLI is %s: set it to %s", pinned, cliVersion, want)}
}
