package pack

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

const testService = "com.example.notes"

// fakeKeychain is a keychain in memory. A fakeKeychain with an error fails
// each call with it, as a computer with no keychain does.
type fakeKeychain struct {
	secrets map[string]string
	err     error
}

func (f *fakeKeychain) Get(service, user string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	secret, ok := f.secrets[service+"/"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return secret, nil
}

func (f *fakeKeychain) Set(service, user, secret string) error {
	if f.err != nil {
		return f.err
	}
	f.secrets[service+"/"+user] = secret
	return nil
}

// useKeychain makes ensureKey use k for one test, with no APP_KEY in the
// process environment.
func useKeychain(t *testing.T, k *fakeKeychain) {
	t.Helper()
	old := keychain
	keychain = k
	t.Cleanup(func() { keychain = old })
	t.Setenv("APP_KEY", "")
	if err := os.Unsetenv("APP_KEY"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureKeyKeepsANewKeyInTheKeychain(t *testing.T) {
	k := &fakeKeychain{secrets: map[string]string{}}
	useKeychain(t, k)
	dir := t.TempDir()

	if err := ensureKey(dir, testService); err != nil {
		t.Fatal(err)
	}

	stored := k.secrets[testService+"/APP_KEY"]
	if !strings.HasPrefix(stored, "base64:") {
		t.Fatalf("keychain holds %q, want a new key", stored)
	}
	if got := os.Getenv("APP_KEY"); got != stored {
		t.Errorf("APP_KEY = %q, want the key in the keychain", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Errorf(".env was written although the keychain works (err = %v)", err)
	}
}

func TestEnsureKeyReadsTheKeyFromTheKeychain(t *testing.T) {
	k := &fakeKeychain{secrets: map[string]string{testService + "/APP_KEY": "base64:from-the-keychain"}}
	useKeychain(t, k)

	if err := ensureKey(t.TempDir(), testService); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv("APP_KEY"); got != "base64:from-the-keychain" {
		t.Errorf("APP_KEY = %q, want the key in the keychain", got)
	}
}

func TestEnsureKeyWritesAKeyOnceWithoutAKeychain(t *testing.T) {
	useKeychain(t, &fakeKeychain{err: errors.New("no Secret Service")})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL=postgres://db/app"), 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := ensureKey(dir, testService); err != nil {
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
	k := &fakeKeychain{secrets: map[string]string{}}
	useKeychain(t, k)
	t.Setenv("APP_KEY", "base64:from-the-environment")
	dir := t.TempDir()

	if err := ensureKey(dir, testService); err != nil {
		t.Fatal(err)
	}

	if len(k.secrets) > 0 {
		t.Errorf("keychain = %v, want nothing written although APP_KEY is set", k.secrets)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Errorf(".env was written although APP_KEY is set (err = %v)", err)
	}
}

func TestEnsureKeyKeepsAKeyFromDotEnv(t *testing.T) {
	k := &fakeKeychain{secrets: map[string]string{}}
	useKeychain(t, k)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_KEY=base64:from-dot-env\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := ensureKey(dir, testService); err != nil {
		t.Fatal(err)
	}

	if len(k.secrets) > 0 {
		t.Errorf("keychain = %v, want nothing written although .env sets APP_KEY", k.secrets)
	}
}
