//go:build windows

package desktop

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// registerScheme makes Windows open this program for a URL of scheme, for the
// user. The app has no installer, so it writes the keys on each start, and a
// moved .exe stays registered.
func registerScheme(scheme, name string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := `Software\Classes\` + scheme
	key, _, err := registry.CreateKey(registry.CURRENT_USER, root, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	if err := key.SetStringValue("", "URL:"+name); err != nil {
		return err
	}
	if err := key.SetStringValue("URL Protocol", ""); err != nil {
		return err
	}
	command, _, err := registry.CreateKey(registry.CURRENT_USER, root+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = command.Close() }()
	return command.SetStringValue("", `"`+exe+`" "%1"`)
}
