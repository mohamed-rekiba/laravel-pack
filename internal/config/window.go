package config

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// Platform is an operating system that the config names.
type Platform string

const (
	PlatformLinux   Platform = "linux"
	PlatformMacOS   Platform = "macos"
	PlatformWindows Platform = "windows"
	PlatformAndroid Platform = "android"
	PlatformIOS     Platform = "ios"
)

// Mobile reports whether the platform is a phone OS. laravel-pack builds
// nothing for one yet: its block only holds a place.
func (p Platform) Mobile() bool { return p == PlatformAndroid || p == PlatformIOS }

// Platforms lists each platform that the config names, desktop first.
var Platforms = []Platform{PlatformLinux, PlatformMacOS, PlatformWindows, PlatformAndroid, PlatformIOS}

// Runtime is the language of the app, and so the runtime library it links.
type Runtime string

const (
	Go   Runtime = "go"
	Rust Runtime = "rust"
)

// Support says how far the no-port mode works on a platform.
type Support int

const (
	// NotSupported: the runtime has no window on the platform yet.
	NotSupported Support = iota
	// NotVerified: the code is built, but the conformance suite has not
	// passed on a real computer.
	NotVerified
	// Verified: the conformance suite passes on a real computer.
	Verified
)

func (s Support) String() string {
	return [...]string{"not supported", "not verified", "verified"}[s]
}

// NoPortSupport returns the support of the no-port mode for a runtime on a
// platform. Change it only when the conformance suite passes on a real
// computer of that platform.
func NoPortSupport(runtime Runtime, platform Platform) Support {
	switch {
	case platform.Mobile():
		return NotSupported
	case runtime == Go && platform == PlatformLinux:
		return Verified
	}
	return NotVerified
}

// hasLocalSocket reports whether the window with no port of runtime can
// serve the app on a local socket. The Rust runtime library has none yet.
func hasLocalSocket(runtime Runtime) bool { return runtime == Go }

// LinkPolicy says where a link to another site opens: in the end user's
// browser, or in the app's window.
type LinkPolicy string

const (
	LinksInBrowser LinkPolicy = "browser"
	LinksInWindow  LinkPolicy = "window"
)

// Browser reports whether a link to another site opens in the browser.
func (p LinkPolicy) Browser() bool { return p == LinksInBrowser }

// Mobile is the block of a mobile platform. It holds a place: laravel-pack
// builds nothing for it yet.
type Mobile struct {
	Port *bool `json:"port"`
}

// DeepLink registers a URL scheme for the app, so a URL such as
// notes://auth/callback opens the app on that path.
type DeepLink struct {
	Scheme string `json:"scheme"`
}

var schemePattern = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)

// reservedSchemes are the schemes that a browser or the OS owns.
var reservedSchemes = []string{"http", "https", "file", "ftp", "mailto", "data", "javascript", "about", "blob", "ws", "wss", "wails", "laravel-pack"}

// Port reports whether the window uses the port mode on platform: the
// platform block's port, else window.port, else true.
func (c Config) Port(platform Platform) bool {
	if port, _ := c.block(platform); port != nil {
		return *port
	}
	if c.Window.Port != nil {
		return *c.Window.Port
	}
	return true
}

// block returns the port of the config's block for platform, and whether the
// config has that block.
func (c Config) block(platform Platform) (port *bool, named bool) {
	switch platform {
	case PlatformLinux:
		if c.Linux != nil {
			return c.Linux.Port, true
		}
	case PlatformMacOS:
		if c.MacOS != nil {
			return c.MacOS.Port, true
		}
	case PlatformWindows:
		if c.Windows != nil {
			return c.Windows.Port, true
		}
	case PlatformAndroid:
		if c.Android != nil {
			return c.Android.Port, true
		}
	case PlatformIOS:
		if c.IOS != nil {
			return c.IOS.Port, true
		}
	}
	return nil, false
}

// NoPortProblems returns the warnings about the no-port mode for each
// desktop platform, and each mobile platform that the config names, and an error that stops a build: the
// no-port mode on a platform that runtime does not support.
func (c Config) NoPortProblems(runtime Runtime) ([]string, error) {
	if c.Mode != Desktop {
		return nil, nil
	}
	var warnings []string
	var stops []error
	noPort := false
	for _, platform := range Platforms {
		// A desktop platform takes window.port with no block of its own. A
		// mobile platform counts only when the config names it.
		if _, named := c.block(platform); !named && platform.Mobile() {
			continue
		}
		support := NoPortSupport(runtime, platform)
		if platform.Mobile() {
			warnings = append(warnings, fmt.Sprintf("%s: laravel-pack builds nothing for %s yet, so the block only holds a place", platform, platform))
		}
		if c.Port(platform) {
			continue
		}
		noPort = noPort || !platform.Mobile()
		switch support {
		case NotSupported:
			stops = append(stops, fmt.Errorf("%s: the %s runtime library has no window with no port on %s yet: set %s.port to true", platform, runtime, platform, platform))
			warnings = append(warnings, fmt.Sprintf("%s: port is false, but the %s runtime library does not support it there, so a build stops", platform, runtime))
		case NotVerified:
			warnings = append(warnings, fmt.Sprintf("%s: the window with no port is %s for the %s runtime library: test the app there, or set %s.port to true", platform, support, runtime, platform))
		}
	}
	if noPort && c.Window.LocalSocket && !hasLocalSocket(runtime) {
		stops = append(stops, fmt.Errorf("window.localSocket: the %s runtime library has no local socket yet: set it to false", runtime))
	}
	return warnings, errors.Join(stops...)
}

func (c Config) checkWindow(add func(field, rule string)) {
	if !slices.Contains([]LinkPolicy{LinksInBrowser, LinksInWindow}, c.Window.ExternalLinks) {
		add("window.externalLinks", `is "browser" or "window"`)
	}
	if c.DeepLink == nil {
		return
	}
	if c.Mode != Desktop {
		add("deepLink", "needs desktop mode")
	}
	switch scheme := c.DeepLink.Scheme; {
	case !schemePattern.MatchString(scheme):
		add("deepLink.scheme", "is required: lowercase letters, digits, +, -, and ., starting with a letter")
	case slices.Contains(reservedSchemes, scheme):
		add("deepLink.scheme", fmt.Sprintf("%q belongs to the browser or the OS: pick a name of the app's own, such as its slug", scheme))
	}
}
