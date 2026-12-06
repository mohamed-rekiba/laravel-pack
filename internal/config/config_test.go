package config

import (
	"strings"
	"testing"
)

func TestParseFillsTheDefaults(t *testing.T) {
	c, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "./resources/app-icon.png"}`))
	if err != nil {
		t.Fatal(err)
	}

	if c.Mode != Embed {
		t.Errorf("Mode = %q, want %q", c.Mode, Embed)
	}
	if c.Assets.Dir != "public" || c.Output != "dist" {
		t.Errorf("Assets.Dir = %q, Output = %q, want public and dist", c.Assets.Dir, c.Output)
	}
	if strings.Join(c.Assets.Command, " ") != "npm run build" {
		t.Errorf("Assets.Command = %q, want npm run build", c.Assets.Command)
	}
	if c.Icon != "resources/app-icon.png" {
		t.Errorf("Icon = %q, want resources/app-icon.png", c.Icon)
	}
	if c.Window.Title != "Notes" || c.Window.Width != 1280 || c.Window.Height != 800 || !c.Window.IsResizable() {
		t.Errorf("Window = %+v, want the title Notes, 1280 by 800, resizable", c.Window)
	}
}

func TestParseKeepsAnEmptyAssetsCommand(t *testing.T) {
	c, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "icon.png", "assets": {"command": []}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Assets.Command == nil || len(c.Assets.Command) != 0 {
		t.Errorf("Assets.Command = %#v, want an empty list", c.Assets.Command)
	}
}

func TestParseNamesEveryBadField(t *testing.T) {
	_, err := Parse([]byte(`{"slug": "Notes", "version": "1", "identifier": "notes", "mode": "web"}`))
	if err == nil {
		t.Fatal("Parse returned no error")
	}
	for _, field := range []string{"name:", "slug:", "version:", "identifier:", "icon:", "mode:"} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("error %q does not name %s", err, field)
		}
	}
}

func TestParseRejectsAnUnknownField(t *testing.T) {
	_, err := Parse([]byte(`{"name": "Notes", "colour": "red"}`))
	if err == nil || !strings.Contains(err.Error(), "colour") {
		t.Errorf("err = %v, want one that names colour", err)
	}
}

func TestParseRefusesSecretsInEnvDefaults(t *testing.T) {
	for _, env := range []string{
		`{"APP_KEY": "base64:abc"}`,
		`{"MAIL_PASSWORD": "x"}`,
		`{"STRIPE_SECRET": "x"}`,
		`{"GITHUB_TOKEN": "x"}`,
		`{"DATABASE_URL": "postgres://app:secret@db/app"}`,
		`{"lower_case": "x"}`,
	} {
		_, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
			"identifier": "com.example.notes", "icon": "icon.png", "env": ` + env + `}`))
		if err == nil || !strings.Contains(err.Error(), "env.") {
			t.Errorf("env %s: err = %v, want an env error", env, err)
		}
	}
}

func TestParseAcceptsEnvDefaultsThatAreNotSecret(t *testing.T) {
	c, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "icon.png",
		"env": {"APP_ENV": "production", "DATABASE_URL": "sqlite://storage/app.db", "REDIS_URL": "redis://app@cache:6379"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Env["APP_ENV"] != "production" {
		t.Errorf("Env = %v, want APP_ENV=production", c.Env)
	}
}

func TestParseChecksSignCommands(t *testing.T) {
	for _, platform := range []string{
		`"windows": {"sign": []}`,
		`"windows": {"sign": ["", "{file}"]}`,
		`"macos": {"sign": ["scripts/sign.sh"]}`,
	} {
		_, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
			"identifier": "com.example.notes", "icon": "icon.png", ` + platform + `}`))
		if err == nil || !strings.Contains(err.Error(), ".sign") {
			t.Errorf("%s: err = %v, want a sign error", platform, err)
		}
	}
}

func TestParseChecksTheRulesBetweenFields(t *testing.T) {
	for _, tt := range []struct{ extra, field string }{
		{`"linux": {"targets": ["deb"]}`, "publisher"},
		{`"macos": {"targets": ["app"]}`, "macos.targets"},
		{`"linux": {"targets": ["snap"]}`, "linux.targets"},
		{`"windows": {"arch": ["386"]}`, "windows.arch"},
		{`"macos": {"arch": ["arm64", "arm64"]}`, "macos.arch"},
	} {
		_, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
			"identifier": "com.example.notes", "icon": "icon.png", ` + tt.extra + `}`))
		if err == nil || !strings.Contains(err.Error(), tt.field+":") {
			t.Errorf("%s: err = %v, want an error on %s", tt.extra, err, tt.field)
		}
	}
}

func TestParseFillsThePlatformDefaults(t *testing.T) {
	c, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "icon.png", "mode": "desktop",
		"linux": {}, "windows": {"arch": ["arm64"]}, "macos": {}}`))
	if err != nil {
		t.Fatal(err)
	}

	for field, got := range map[string][]string{
		"linux.targets":    c.Linux.Targets,
		"linux.arch":       c.Linux.Arch,
		"linux.categories": c.Linux.Categories,
		"windows.targets":  c.Windows.Targets,
		"windows.arch":     c.Windows.Arch,
		"macos.targets":    c.MacOS.Targets,
		"macos.arch":       c.MacOS.Arch,
	} {
		want := map[string]string{
			"linux.targets": "binary", "linux.arch": "amd64", "linux.categories": "Utility",
			"windows.targets": "exe", "windows.arch": "arm64",
			"macos.targets": "app", "macos.arch": "arm64",
		}[field]
		if strings.Join(got, ",") != want {
			t.Errorf("%s = %q, want %s", field, got, want)
		}
	}
	if c.MacOS.MinimumSystemVersion != "11.0" {
		t.Errorf("macos.minimumSystemVersion = %q, want 11.0", c.MacOS.MinimumSystemVersion)
	}
}

func TestParseLeavesOutAPlatformTheConfigDoesNotName(t *testing.T) {
	c, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0",
		"identifier": "com.example.notes", "icon": "icon.png"}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Linux != nil || c.Windows != nil || c.MacOS != nil {
		t.Errorf("platforms = %v %v %v, want none", c.Linux, c.Windows, c.MacOS)
	}
}
