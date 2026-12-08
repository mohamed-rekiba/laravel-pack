package config

import (
	"strings"
	"testing"
)

const base = `"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes", "icon": "icon.png", "mode": "desktop"`

func parse(t *testing.T, fields string) Config {
	t.Helper()
	c, err := Parse([]byte("{" + base + fields + "}"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestThePortIsOnByDefault(t *testing.T) {
	c := parse(t, "")
	for _, platform := range Platforms {
		if !c.Port(platform) {
			t.Errorf("Port(%s) = false, want true when the config sets no port", platform)
		}
	}
}

func TestAPlatformBlockWinsOverTheWindow(t *testing.T) {
	c := parse(t, `, "window": {"port": false}, "windows": {"port": true}, "android": {"port": true}`)
	want := map[Platform]bool{PlatformLinux: false, PlatformMacOS: false, PlatformWindows: true, PlatformAndroid: true, PlatformIOS: false}
	for platform, port := range want {
		if c.Port(platform) != port {
			t.Errorf("Port(%s) = %v, want %v", platform, c.Port(platform), port)
		}
	}
}

func TestExternalLinksGoToTheBrowserByDefault(t *testing.T) {
	if c := parse(t, ""); c.Window.ExternalLinks != "browser" {
		t.Errorf("ExternalLinks = %q, want browser", c.Window.ExternalLinks)
	}
	if c := parse(t, `, "window": {"externalLinks": "window"}`); c.Window.ExternalLinks != "window" {
		t.Errorf("ExternalLinks = %q, want window", c.Window.ExternalLinks)
	}
}

func TestParseChecksTheWindowFields(t *testing.T) {
	for _, tc := range []struct{ fields, want string }{
		{`, "window": {"externalLinks": "tab"}`, "window.externalLinks"},
		{`, "deepLink": {"scheme": "https"}`, "deepLink.scheme"},
		{`, "deepLink": {"scheme": "Notes"}`, "deepLink.scheme"},
		{`, "deepLink": {"scheme": ""}`, "deepLink.scheme"},
	} {
		_, err := Parse([]byte("{" + base + tc.fields + "}"))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Parse(%s) = %v, want an error on %s", tc.fields, err, tc.want)
		}
	}
}

func TestADeepLinkNeedsDesktopMode(t *testing.T) {
	_, err := Parse([]byte(`{"name": "Notes", "slug": "notes", "version": "1.0.0", "identifier": "com.example.notes", "icon": "icon.png", "deepLink": {"scheme": "notes"}}`))
	if err == nil || !strings.Contains(err.Error(), "deepLink") {
		t.Errorf("err = %v, want an error on deepLink in embed mode", err)
	}
	if c := parse(t, `, "deepLink": {"scheme": "notes"}`); c.DeepLink.Scheme != "notes" {
		t.Errorf("DeepLink = %+v, want the scheme notes", c.DeepLink)
	}
}

func TestTheSupportOfTheNoPortMode(t *testing.T) {
	for _, tc := range []struct {
		runtime  Runtime
		platform Platform
		want     Support
	}{
		{Go, PlatformLinux, Verified},
		{Go, PlatformMacOS, NotVerified},
		{Go, PlatformWindows, NotVerified},
		// The Rust bridge is built, and the conformance suite has not run on it.
		{Rust, PlatformLinux, NotVerified},
		{Rust, PlatformMacOS, NotVerified},
		{Rust, PlatformWindows, NotVerified},
		{Go, PlatformAndroid, NotSupported},
		{Rust, PlatformIOS, NotSupported},
	} {
		if got := NoPortSupport(tc.runtime, tc.platform); got != tc.want {
			t.Errorf("NoPortSupport(%s, %s) = %v, want %v", tc.runtime, tc.platform, got, tc.want)
		}
	}
}

func TestNoPortProblems(t *testing.T) {
	c := parse(t, `, "window": {"port": false}, "linux": {}, "windows": {}, "ios": {}`)
	warnings, stop := c.NoPortProblems(Go)
	text := strings.Join(warnings, "\n")
	if !strings.Contains(text, "windows") || strings.Contains(text, "linux:") {
		t.Errorf("warnings = %q, want one for Windows, which is not verified, and none for Linux", warnings)
	}
	if !strings.Contains(text, "ios") {
		t.Errorf("warnings = %q, want one for the iOS placeholder", warnings)
	}
	if stop == nil || !strings.Contains(stop.Error(), "ios") {
		t.Errorf("stop = %v, want the iOS block to stop a build", stop)
	}

	c = parse(t, `, "linux": {}, "macos": {}`)
	if warnings, stop := c.NoPortProblems(Go); len(warnings) != 0 || stop != nil {
		t.Errorf("NoPortProblems = %q, %v, want nothing for the port mode", warnings, stop)
	}
}

func TestWindowPortFalseAloneIsChecked(t *testing.T) {
	c := parse(t, `, "window": {"port": false}`)
	warnings, stop := c.NoPortProblems(Rust)
	if stop != nil || !strings.Contains(strings.Join(warnings, "\n"), "linux") {
		t.Errorf("Rust: warnings %q, stop %v; want a warning for Linux, which is not verified, and no stop", warnings, stop)
	}
	warnings, stop = c.NoPortProblems(Go)
	if stop != nil || !strings.Contains(strings.Join(warnings, "\n"), "windows") {
		t.Errorf("Go: warnings %q, stop %v; want a warning for Windows, which is not verified, and no stop", warnings, stop)
	}
}

func TestTheRustWindowHasNoLocalSocketYet(t *testing.T) {
	c := parse(t, `, "window": {"port": false, "localSocket": true}`)
	if _, stop := c.NoPortProblems(Rust); stop == nil || !strings.Contains(stop.Error(), "localSocket") {
		t.Errorf("Rust with localSocket: stop = %v, want the build to stop", stop)
	}
	if _, stop := c.NoPortProblems(Go); stop != nil {
		t.Errorf("Go with localSocket: stop = %v, want none", stop)
	}
	c = parse(t, `, "window": {"localSocket": true}`)
	if _, stop := c.NoPortProblems(Rust); stop != nil {
		t.Errorf("Rust with localSocket and a port: stop = %v, want none: the port mode ignores it", stop)
	}
}
