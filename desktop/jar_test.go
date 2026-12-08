package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func plain(s string) (string, error) { return s, nil }

func newJar(t testing.TB) *jar {
	t.Helper()
	return openJar(filepath.Join(t.TempDir(), "cookies"), plain, plain)
}

func TestTheJarSendsACookieOnlyToItsPath(t *testing.T) {
	j := newJar(t)
	j.store([]string{"a=1; Path=/admin", "b=2"}, "/admin/users")

	if got := j.header("/admin/users"); got != "a=1; b=2" {
		t.Errorf("header(/admin/users) = %q, want a=1; b=2: the longest path first", got)
	}
	if got := j.header("/administrator"); got != "" {
		t.Errorf("header(/administrator) = %q, want no cookie: /admin does not match it", got)
	}
	// b has no Path, so its path is the folder of the request: /admin.
	if got := j.header("/"); got != "" {
		t.Errorf("header(/) = %q, want no cookie", got)
	}
}

func TestTheJarRefusesWhatABrowserRefuses(t *testing.T) {
	j := newJar(t)
	j.store([]string{
		"foreign=1; Domain=example.com; Path=/",
		"__Host-a=1; Path=/admin; Secure",
		"__Secure-b=1; Path=/",
		"__Host-c=1; Domain=localhost; Path=/; Secure",
		"local=1; Domain=localhost; Path=/",
	}, "/")
	if got := j.header("/admin"); got != "local=1" {
		t.Errorf("header = %q, want only local=1", got)
	}
}

func TestScriptsCannotTouchAnHttpOnlyCookie(t *testing.T) {
	j := newJar(t)
	j.store([]string{"session=s; Path=/; HttpOnly"}, "/")
	j.storeFromJS("session=stolen; path=/", "/")
	j.storeFromJS("mine=1; path=/; httponly", "/")

	if got := j.header("/"); got != "session=s" {
		t.Errorf("header = %q, want session=s alone", got)
	}
	if visible := j.visible(); len(visible) != 0 {
		t.Errorf("visible = %v, want none: JS can't read an HttpOnly cookie", visible)
	}
}

func TestAnExpiredCookieIsDeleted(t *testing.T) {
	j := newJar(t)
	j.store([]string{"a=1; Path=/; Max-Age=60"}, "/")
	j.store([]string{"a=; Path=/; Max-Age=0"}, "/")
	if got := j.header("/"); got != "" {
		t.Errorf("header = %q, want none after Max-Age=0", got)
	}
}

func TestTheJarSavesOnCloseAndOpensAgain(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cookies")
	j := openJar(file, plain, plain)
	j.store([]string{"kept=1; Path=/; Max-Age=600", "gone=1; Path=/"}, "/")
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the jar saved at once, want it to wait")
	}
	j.close()

	again := openJar(file, plain, plain)
	if got := again.header("/"); got != "kept=1" {
		t.Errorf("header after a restart = %q, want kept=1: a cookie with no expiry ends with the app", got)
	}
}

func TestTheJarSavesTheCookiesSealed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cookies")
	seal := func(s string) (string, error) { return "sealed:" + s, nil }
	j := openJar(file, seal, plain)
	j.store([]string{"a=1; Path=/; Max-Age=600"}, "/")
	j.close()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "sealed:") {
		t.Errorf("file = %q, want it sealed", data)
	}
}

func TestTheJarSaysWhenTheVisibleCookiesChange(t *testing.T) {
	j := newJar(t)
	calls := 0
	j.changed = func() { calls++ }
	j.store([]string{"XSRF-TOKEN=t; Path=/"}, "/")
	j.store([]string{"XSRF-TOKEN=t; Path=/"}, "/")
	j.store([]string{"session=s; Path=/; HttpOnly"}, "/")
	if calls != 1 {
		t.Errorf("changed was called %d times, want 1: only the first line changes what JS sees", calls)
	}
}
