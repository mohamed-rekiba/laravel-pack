package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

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
