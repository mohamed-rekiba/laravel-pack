package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

func TestInitMovesAnOldConfigToTheNewShape(t *testing.T) {
	for _, tc := range []struct {
		name, old string
		desktop   bool
		dir       string
	}{
		{"desktop", `{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes",
			"icon": "resources/images/app-icon.png", "mode": "desktop", "assets": {"dir": "web"},
			"window": {"title": "Notes"}, "android": {"port": false}, "ios": {}}`, true, "web"},
		{"desktop with no window block", `{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes",
			"icon": "resources/images/app-icon.png", "mode": "desktop"}`, true, "public"},
		{"server", `{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes",
			"icon": "resources/images/app-icon.png", "mode": "embed"}`, false, "public"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newApp(t, "notes", 512, 512)
			path := filepath.Join(dir, config.File)
			if err := os.WriteFile(path, []byte(tc.old), 0o644); err != nil {
				t.Fatal(err)
			}

			code, stdout, stderr := runCLI(t, dir, "init")
			if code != 0 || !strings.Contains(stdout, "change  "+config.File) {
				t.Fatalf("init: exit %d, stdout %s, stderr %s: want 0, and a change of %s", code, stdout, stderr, config.File)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Parse(raw)
			if err != nil {
				t.Fatalf("the moved config does not parse: %v\n%s", err, raw)
			}
			// The old build embedded the assets, so the moved config keeps one
			// file.
			if cfg.IsDesktop() != tc.desktop || !cfg.Assets.Embed || cfg.Assets.Dir != tc.dir {
				t.Errorf("moved config: desktop %v, embed %v, dir %s; want desktop %v, embed true, dir %s\n%s",
					cfg.IsDesktop(), cfg.Assets.Embed, cfg.Assets.Dir, tc.desktop, tc.dir, raw)
			}
			if code, _, stderr := runCLI(t, dir, "check"); code != 0 {
				t.Errorf("check after init: exit %d, stderr %s", code, stderr)
			}
		})
	}
}

func TestInitDryRunDoesNotMoveAnOldConfig(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	old := `{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes", "icon": "resources/images/app-icon.png", "mode": "embed"}`
	path := filepath.Join(dir, config.File)
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	runCLI(t, dir, "init", "--dry-run")
	if raw, _ := os.ReadFile(path); string(raw) != old {
		t.Errorf("a dry run changed the config:\n%s", raw)
	}
}

func TestInitWritesADesktopConfigWithAWindowBlock(t *testing.T) {
	for flag, desktop := range map[string]bool{"--desktop": true, "": false} {
		dir := newApp(t, "notes", 512, 512)
		args := []string{"init"}
		if flag != "" {
			args = append(args, flag)
		}
		if code, _, stderr := runCLI(t, dir, args...); code != 0 {
			t.Fatalf("init %s: exit %d, stderr %s", flag, code, stderr)
		}
		raw, err := os.ReadFile(filepath.Join(dir, config.File))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.IsDesktop() != desktop {
			t.Errorf("init %s wrote %s: want desktop %v", flag, raw, desktop)
		}
	}
}

func TestInitKeepsTheEmbedOfAnOldConfigThatSetsIt(t *testing.T) {
	dir := newApp(t, "notes", 512, 512)
	old := `{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes", "mode": "embed", "assets": {"embed": false}}`
	path := filepath.Join(dir, config.File)
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI(t, dir, "init")
	if code != 0 {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(raw)
	if err != nil || cfg.Assets.Embed {
		t.Errorf("moved config: %v, embed %v, want embed false\n%s", err, cfg.Assets.Embed, raw)
	}
	if strings.Contains(stdout, "assets.embed") {
		t.Errorf("init says it set assets.embed, which the config sets:\n%s", stdout)
	}
}
