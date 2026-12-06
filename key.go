package pack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

// keyUser is the name of the keychain entry that holds APP_KEY, in the
// service named by the app's identifier.
const keyUser = "APP_KEY"

// secretStore is the keychain of the operating system. It is an interface so
// that tests run without one.
type secretStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
}

type osKeychain struct{}

func (osKeychain) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (osKeychain) Set(service, user, secret string) error   { return keyring.Set(service, user, secret) }

var keychain secretStore = osKeychain{}

// ensureKey sets APP_KEY when neither the environment nor dir/.env sets one.
// It takes the key from the keychain entry of service, or makes one and keeps
// it there. On a computer with no keychain, it appends the new key to
// dir/.env, readable only by the user. Without a key, every request fails on
// its cookies.
func ensureKey(dir, service string) error {
	env := config.ReadEnv(dir)
	if err := env.Err(); err != nil {
		return err
	}
	if key, _ := env.Lookup("APP_KEY"); key != "" {
		return nil
	}
	key, err := keychain.Get(service, keyUser)
	if err == nil && key != "" {
		return os.Setenv("APP_KEY", key)
	}
	hasKeychain := err == nil || errors.Is(err, keyring.ErrNotFound)

	cipher := crypt.AES256CBC
	if name, ok := env.Lookup("APP_CIPHER"); ok {
		parsed, err := crypt.ParseCipher(name)
		if err != nil {
			return fmt.Errorf("APP_CIPHER: %w", err)
		}
		cipher = parsed
	}

	key = crypt.GenerateKey(cipher)
	if hasKeychain && keychain.Set(service, keyUser, key) == nil {
		return os.Setenv("APP_KEY", key)
	}

	path := filepath.Join(dir, ".env")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	line := "APP_KEY=" + key + "\n"
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		line = "\n" + line
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(line); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}
