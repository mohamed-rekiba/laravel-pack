// Package config reads laravel-pack.json.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// File is the name of the config in the root of the app.
const File = "laravel-pack.json"

// Mode says what the CLI builds.
type Mode string

const (
	Embed   Mode = "embed"
	Desktop Mode = "desktop"
)

type Config struct {
	Schema      string   `json:"$schema"`
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Version     string   `json:"version"`
	Identifier  string   `json:"identifier"`
	Description string   `json:"description"`
	Publisher   string   `json:"publisher"`
	Homepage    string   `json:"homepage"`
	License     string   `json:"license"`
	Icon        string   `json:"icon"`
	Mode        Mode     `json:"mode"`
	Assets      Assets   `json:"assets"`
	Output      string   `json:"output"`
	Window      Window   `json:"window"`
	Linux       *Linux   `json:"linux"`
	Windows     *Windows `json:"windows"`
	MacOS       *MacOS   `json:"macos"`
}

type Assets struct {
	// Command is nil when the config leaves it out, and empty when the
	// developer sets [] to skip the frontend build.
	Command []string `json:"command"`
	Dir     string   `json:"dir"`
}

type Window struct {
	Title     string `json:"title"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	MinWidth  int    `json:"minWidth"`
	MinHeight int    `json:"minHeight"`
	Resizable *bool  `json:"resizable"`
}

type Linux struct {
	Targets    []string `json:"targets"`
	Arch       []string `json:"arch"`
	Categories []string `json:"categories"`
	Depends    Depends  `json:"depends"`
}

type Depends struct {
	Deb []string `json:"deb"`
	RPM []string `json:"rpm"`
}

type Windows struct {
	Targets []string `json:"targets"`
	Arch    []string `json:"arch"`
}

type MacOS struct {
	Targets              []string `json:"targets"`
	Arch                 []string `json:"arch"`
	MinimumSystemVersion string   `json:"minimumSystemVersion"`
}

var (
	slugPattern       = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	identifierPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z][A-Za-z0-9-]*)+$`)
	versionPattern    = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// Parse reads a config, fills in the defaults, and checks the fields that the
// runtime library and every build need.
func Parse(data []byte) (Config, error) {
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", File, err)
	}
	c.fillDefaults()
	if err := c.check(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", File, err)
	}
	return c, nil
}

// IsResizable reports whether the end user can resize the window.
func (w Window) IsResizable() bool {
	return w.Resizable == nil || *w.Resizable
}

func (c *Config) fillDefaults() {
	if c.Mode == "" {
		c.Mode = Embed
	}
	if c.Assets.Command == nil {
		c.Assets.Command = []string{"npm", "run", "build"}
	}
	c.Assets.Dir = cleanPath(c.Assets.Dir, "public")
	c.Output = cleanPath(c.Output, "dist")
	if c.Icon != "" {
		c.Icon = cleanPath(c.Icon, "")
	}
	if c.Window.Title == "" {
		c.Window.Title = c.Name
	}
	if c.Window.Width == 0 {
		c.Window.Width = 1280
	}
	if c.Window.Height == 0 {
		c.Window.Height = 800
	}
}

func (c Config) check() error {
	var problems []error
	add := func(field, rule string) {
		problems = append(problems, fmt.Errorf("%s: %s", field, rule))
	}

	if c.Name == "" {
		add("name", "is required")
	}
	if !slugPattern.MatchString(c.Slug) {
		add("slug", "is required: lowercase letters, digits, and -, starting with a letter")
	}
	if !versionPattern.MatchString(c.Version) {
		add("version", "is required, in the form 1.2.0")
	}
	if !identifierPattern.MatchString(c.Identifier) {
		add("identifier", "is required: a reverse domain name, such as com.example.notes")
	}
	if c.Icon == "" {
		add("icon", "is required: the path of a square PNG")
	}
	if c.Mode != Embed && c.Mode != Desktop {
		add("mode", `is "embed" or "desktop"`)
	}
	if c.Window.Width < 0 || c.Window.Height < 0 || c.Window.MinWidth < 0 || c.Window.MinHeight < 0 {
		add("window", "sizes are 0 or more")
	}
	return errors.Join(problems...)
}

// cleanPath makes a path from the config relative to the root of the app, in
// the slash form that io/fs and go:embed use.
func cleanPath(p, fallback string) string {
	if p == "" {
		return fallback
	}
	return strings.TrimPrefix(path.Clean(strings.ReplaceAll(p, `\`, "/")), "/")
}
