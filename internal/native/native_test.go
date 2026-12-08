package native

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEntryInstallWritesTheIconAndTheEntry(t *testing.T) {
	dataHome := t.TempDir()
	entry := Entry{
		ID:         "com.example.notes",
		Name:       "Notes",
		Exec:       `/opt/my "app"/$bin 100%`,
		Categories: []string{"Office", "Utility"},
		Icon:       []byte("png bytes"),
	}

	if err := entry.Install(dataHome); err != nil {
		t.Fatal(err)
	}

	iconPath := filepath.Join(dataHome, "icons", "hicolor", "512x512", "apps", "com.example.notes.png")
	if icon, err := os.ReadFile(iconPath); err != nil || string(icon) != "png bytes" {
		t.Errorf("icon = %q (err = %v), want the app icon", icon, err)
	}
	raw, err := os.ReadFile(filepath.Join(dataHome, "applications", "com.example.notes.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[Desktop Entry]\n",
		"\nName=Notes\n",
		"\nExec=\"/opt/my \\\"app\\\"/\\$bin 100%%\"\n",
		"\nIcon=" + iconPath + "\n",
		"\nStartupWMClass=com.example.notes\n",
		"\nCategories=Office;Utility;\n",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("desktop entry has no %q:\n%s", want, raw)
		}
	}
}

func TestInstalledFindsAnEntryInTheSystemFolders(t *testing.T) {
	system := t.TempDir()
	if err := os.MkdirAll(filepath.Join(system, "applications"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(system, "applications", "com.example.notes.desktop"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_DIRS", t.TempDir()+string(os.PathListSeparator)+system)

	if !Installed("com.example.notes") {
		t.Error("Installed = false, want true for an entry in the second folder")
	}
	if Installed("com.example.other") {
		t.Error("Installed = true for an app with no entry")
	}
}

func TestDefaultEnvKeepsTheDotEnvValue(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOG_CHANNEL", "")
	if err := os.Unsetenv("LOG_CHANNEL"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("LOG_CHANNEL=stderr\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := DefaultEnv(dir, "LOG_CHANNEL", "daily"); err != nil {
		t.Fatal(err)
	}

	if value, ok := os.LookupEnv("LOG_CHANNEL"); ok {
		t.Errorf("LOG_CHANNEL = %q, want it unset so the .env value applies", value)
	}
}

func TestDefaultEnvSetsAMissingValue(t *testing.T) {
	t.Setenv("LOG_CHANNEL", "")
	if err := os.Unsetenv("LOG_CHANNEL"); err != nil {
		t.Fatal(err)
	}

	if err := DefaultEnv(t.TempDir(), "LOG_CHANNEL", "daily"); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv("LOG_CHANNEL"); got != "daily" {
		t.Errorf("LOG_CHANNEL = %q, want daily", got)
	}
}

func TestWaitUntilUpReturnsOnceTheServerAnswers(t *testing.T) {
	launch, err := NewLaunchSecret()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get(LaunchHeader) != launch.Value() {
			t.Error("the check did not send the launch secret")
		}
		switch calls {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			// Another program on the port: not the app's server.
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	if err := WaitUntilUp(context.Background(), server.URL, launch); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Errorf("the server got %d requests, want 3", calls)
	}
}

func TestAnEntryWithASchemeOpensItsURLs(t *testing.T) {
	entry := Entry{ID: "com.example.notes", Name: "Notes", Exec: "/opt/notes", Schemes: []string{"notes"}}

	got := string(entry.Render("notes"))

	if !strings.Contains(got, "Exec=\"/opt/notes\" %u\n") || !strings.Contains(got, "MimeType=x-scheme-handler/notes;\n") {
		t.Errorf("entry = %s, want %%u in Exec and the scheme in MimeType", got)
	}
}
