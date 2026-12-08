//go:build !windows

package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyTheUserCanReadTheCookieFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cookies")
	j := openJar(file, plain, plain)
	j.store([]string{"a=1; Path=/; Max-Age=600"}, "/")
	j.close()
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 600", info.Mode().Perm())
	}
}
