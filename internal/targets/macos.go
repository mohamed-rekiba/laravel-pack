package targets

import (
	"bytes"
	"encoding/xml"
	"fmt"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// AppBundle returns the files of the macOS app bundle, under the folder
// name, such as Notes-1.2.0-macos-arm64.app.
func AppBundle(cfg config.Config, name string, binary, icns []byte) []File {
	contents := name + "/Contents/"
	return []File{
		{Name: contents + "Info.plist", Mode: 0o644, Data: infoPlist(cfg)},
		{Name: contents + "MacOS/" + cfg.Slug, Mode: 0o755, Data: binary},
		{Name: contents + "Resources/AppIcon.icns", Mode: 0o644, Data: icns},
	}
}

func infoPlist(cfg config.Config) []byte {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	entry := func(key, value string) {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", key, escape(value))
	}
	entry("CFBundleDevelopmentRegion", "en")
	entry("CFBundleDisplayName", cfg.Name)
	entry("CFBundleExecutable", cfg.Slug)
	entry("CFBundleIconFile", "AppIcon")
	entry("CFBundleIdentifier", cfg.Identifier)
	entry("CFBundleInfoDictionaryVersion", "6.0")
	entry("CFBundleName", cfg.Name)
	entry("CFBundlePackageType", "APPL")
	entry("CFBundleShortVersionString", cfg.Version)
	entry("CFBundleVersion", cfg.Version)
	entry("LSMinimumSystemVersion", cfg.MacOS.MinimumSystemVersion)
	b.WriteString("\t<key>NSHighResolutionCapable</key>\n\t<true/>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
