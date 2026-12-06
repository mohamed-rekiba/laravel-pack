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
