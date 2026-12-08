// Package config reads laravel-pack.json.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// File is the name of the config in the root of the app.
const File = "laravel-pack.json"

type Config struct {
	Schema      string    `json:"$schema"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Version     string    `json:"version"`
	Identifier  string    `json:"identifier"`
	Description string    `json:"description"`
	Publisher   string    `json:"publisher"`
	Homepage    string    `json:"homepage"`
	License     string    `json:"license"`
	Icon        string    `json:"icon"`
	Assets      Assets    `json:"assets"`
	Output      string    `json:"output"`
	Env         Env       `json:"env"`
	Window      Window    `json:"window"`
	Linux       *Linux    `json:"linux"`
	Windows     *Windows  `json:"windows"`
	MacOS       *MacOS    `json:"macos"`
	DeepLink    *DeepLink `json:"deepLink"`

	// desktop says that the config has a window block: the app is a desktop
	// app, else a server.
	desktop bool
}

// oldFields are the fields of an older config, and what each became.
// laravel-pack init moves an old config to the new shape.
var oldFields = map[string]string{
	"mode":    `a desktop app has a "window" block, and a server has none`,
	"android": "laravel-pack builds nothing for android yet",
	"ios":     "laravel-pack builds nothing for ios yet",
}

// IsOldField reports whether name is a field of an older config.
func IsOldField(name string) bool {
	_, old := oldFields[name]
	return old
}

type Assets struct {
	// Command is nil when the config leaves it out, and empty when the
	// developer sets [] to skip the frontend build.
	Command []string `json:"command"`
	// Dir is the folder of the assets: in the app at build time, and next to
	// the binary at run time when Embed is false.
	Dir string `json:"dir"`
	// Embed says that the binary holds the assets folder. By default it does
	// not, and the folder ships next to the binary.
	Embed bool `json:"embed"`
}

type Window struct {
	Title     string `json:"title"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	MinWidth  int    `json:"minWidth"`
	MinHeight int    `json:"minHeight"`
	Resizable *bool  `json:"resizable"`
	// Port is nil when the config leaves it out. See Config.Port.
	Port          *bool      `json:"port"`
	LocalSocket   bool       `json:"localSocket"`
	ExternalLinks LinkPolicy `json:"externalLinks"`
}

type Linux struct {
	Port       *bool    `json:"port"`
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
	Port    *bool    `json:"port"`
	Targets []string `json:"targets"`
	Arch    []string `json:"arch"`
	Sign    []string `json:"sign"`
}

type MacOS struct {
	Port                 *bool    `json:"port"`
	Targets              []string `json:"targets"`
	Arch                 []string `json:"arch"`
	MinimumSystemVersion string   `json:"minimumSystemVersion"`
	Sign                 []string `json:"sign"`
}

var (
	slugPattern       = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	identifierPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z][A-Za-z0-9-]*)+$`)
	versionPattern    = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	envNamePattern    = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
)

// secretSuffixes end the names of settings that hold a secret. The binary
// embeds the env defaults, so none of them may be a secret.
var secretSuffixes = []string{"_KEY", "_SECRET", "_PASSWORD", "_PASS", "_TOKEN"}

// Parse reads a config, fills in the defaults, and checks the fields that the
// runtime library and every build need.
func Parse(data []byte) (Config, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return Config{}, fmt.Errorf("%s: %w", File, err)
	}
	var old []error
	for _, name := range slices.Sorted(maps.Keys(oldFields)) {
		if _, ok := fields[name]; ok {
			old = append(old, fmt.Errorf("%s: is a field of an older config (%s): run laravel-pack init to move the config to the new shape", name, oldFields[name]))
		}
	}
	if len(old) > 0 {
		return Config{}, fmt.Errorf("%s: %w", File, errors.Join(old...))
	}

	var c Config
	_, c.desktop = fields["window"]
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

// IsDesktop reports whether the app is a desktop app, with a window. Else it
// is a server.
func (c Config) IsDesktop() bool { return c.desktop }

// IsResizable reports whether the end user can resize the window.
func (w Window) IsResizable() bool {
	return w.Resizable == nil || *w.Resizable
}

func (c *Config) fillDefaults() {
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
	if c.Window.ExternalLinks == "" {
		c.Window.ExternalLinks = LinksInBrowser
	}
	if c.Linux != nil {
		c.Linux.Targets = orDefault(c.Linux.Targets, "binary")
		c.Linux.Arch = orDefault(c.Linux.Arch, "amd64")
		c.Linux.Categories = orDefault(c.Linux.Categories, "Utility")
	}
	if c.Windows != nil {
		c.Windows.Targets = orDefault(c.Windows.Targets, "exe")
		c.Windows.Arch = orDefault(c.Windows.Arch, "amd64")
	}
	if c.MacOS != nil {
		target := "binary"
		if c.desktop {
			target = "app"
		}
		c.MacOS.Targets = orDefault(c.MacOS.Targets, target)
		c.MacOS.Arch = orDefault(c.MacOS.Arch, "arm64")
		if c.MacOS.MinimumSystemVersion == "" {
			c.MacOS.MinimumSystemVersion = "11.0"
		}
	}
}

// orDefault returns values, or the defaults when values is empty.
func orDefault(values []string, defaults ...string) []string {
	if len(values) == 0 {
		return defaults
	}
	return values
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
	if c.Icon == "" && c.desktop {
		add("icon", "is required for a desktop app: the path of a square PNG")
	}
	if c.Window.Width < 0 || c.Window.Height < 0 || c.Window.MinWidth < 0 || c.Window.MinHeight < 0 {
		add("window", "sizes are 0 or more")
	}
	c.checkWindow(add)
	c.Env.check(add)
	if c.Linux != nil {
		checkList(add, "linux.targets", c.Linux.Targets, "binary", "tar.gz", "deb", "rpm")
		checkList(add, "linux.arch", c.Linux.Arch, "amd64", "arm64")
		if c.Publisher == "" && (slices.Contains(c.Linux.Targets, "deb") || slices.Contains(c.Linux.Targets, "rpm")) {
			add("publisher", "is required for the deb and rpm targets, in the form Name <email>")
		}
	}
	if c.Windows != nil {
		checkList(add, "windows.targets", c.Windows.Targets, "exe", "zip")
		checkList(add, "windows.arch", c.Windows.Arch, "amd64", "arm64")
	}
	if c.MacOS != nil {
		checkList(add, "macos.targets", c.MacOS.Targets, "binary", "app", "zip")
		checkList(add, "macos.arch", c.MacOS.Arch, "amd64", "arm64")
		if !c.desktop && slices.Contains(c.MacOS.Targets, "app") {
			add("macos.targets", `holds "app", which needs a desktop app: add a "window" block`)
		}
	}
	if c.Windows != nil {
		if rule := signRule(c.Windows.Sign); rule != "" {
			add("windows.sign", rule)
		}
	}
	if c.MacOS != nil {
		if rule := signRule(c.MacOS.Sign); rule != "" {
			add("macos.sign", rule)
		}
	}
	return errors.Join(problems...)
}

// checkList adds a problem for each value of field that is not one of allowed,
// and for each value that is there twice.
func checkList(add func(field, rule string), field string, values []string, allowed ...string) {
	for i, value := range values {
		if !slices.Contains(allowed, value) {
			add(field, fmt.Sprintf("%q is not one of %s", value, strings.Join(allowed, ", ")))
		}
		if slices.Contains(values[:i], value) {
			add(field, fmt.Sprintf("holds %q twice", value))
		}
	}
}

// envRule returns the rule that an env default breaks, or "".
func envRule(name, value string) string {
	if !envNamePattern.MatchString(name) {
		return "the name is uppercase letters, digits, and _, starting with a letter or _"
	}
	if name == "APP_KEY" || slices.ContainsFunc(secretSuffixes, func(suffix string) bool { return strings.HasSuffix(name, suffix) }) {
		return "looks like a secret, and the binary would show it: set it where the app runs"
	}
	if u, err := url.Parse(value); err == nil && u.User != nil {
		if _, ok := u.User.Password(); ok {
			return "is a URL with a password, and the binary would show it: set it where the app runs"
		}
	}
	return ""
}

// signRule returns the rule that a sign command breaks, or "". A nil command
// means no signing.
func signRule(command []string) string {
	if command == nil {
		return ""
	}
	if len(command) == 0 || command[0] == "" {
		return "names a program"
	}
	if !slices.ContainsFunc(command, func(arg string) bool { return strings.Contains(arg, "{file}") }) {
		return "holds {file}, the path of the file to sign"
	}
	return ""
}

// cleanPath makes a path from the config relative to the root of the app, in
// the slash form that io/fs and go:embed use.
func cleanPath(p, fallback string) string {
	if p == "" {
		return fallback
	}
	return strings.TrimPrefix(path.Clean(strings.ReplaceAll(p, `\`, "/")), "/")
}
