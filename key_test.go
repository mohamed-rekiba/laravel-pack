package pack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureKeyWritesAKeyOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_KEY", "")
	if err := os.Unsetenv("APP_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL=postgres://db/app"), 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := ensureKey(dir); err != nil {
			t.Fatal(err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env := string(raw)
	if !strings.HasPrefix(env, "DATABASE_URL=postgres://db/app\nAPP_KEY=base64:") {
		t.Errorf(".env = %q, want the existing line, then a new APP_KEY line", env)
	}
	if n := strings.Count(env, "APP_KEY="); n != 1 {
		t.Errorf(".env has %d APP_KEY lines, want 1", n)
	}
}

func TestEnsureKeyKeepsAKeyFromTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_KEY", "base64:from-the-environment")

	if err := ensureKey(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Errorf(".env was written although APP_KEY is set (err = %v)", err)
	}
}
