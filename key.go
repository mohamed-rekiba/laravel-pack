package pack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

// ensureKey writes a new APP_KEY to dir/.env when neither the environment nor
// that file sets one. Without a key, every request fails on its cookies.
func ensureKey(dir string) error {
	env := config.ReadEnv(dir)
	if err := env.Err(); err != nil {
		return err
	}
	if key, _ := env.Lookup("APP_KEY"); key != "" {
		return nil
	}

	cipher := crypt.AES256CBC
	if name, ok := env.Lookup("APP_CIPHER"); ok {
		parsed, err := crypt.ParseCipher(name)
		if err != nil {
			return fmt.Errorf("APP_CIPHER: %w", err)
		}
		cipher = parsed
	}

	path := filepath.Join(dir, ".env")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	line := "APP_KEY=" + crypt.GenerateKey(cipher) + "\n"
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
