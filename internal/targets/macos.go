package targets

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// AppBundle returns the files of the macOS app bundle, under the folder
// name, such as Notes-1.2.0-macos-arm64.app. The assets, named from the
// assets folder's parent, go to Contents/Resources, where the app looks for
// them; they are nil when the binary embeds them.
func AppBundle(cfg config.Config, name string, binary, icns []byte, assets []File) []File {
	contents := name + "/Contents/"
	bundle := []File{
		{Name: contents + "Info.plist", Mode: 0o644, Data: infoPlist(cfg)},
		{Name: contents + "MacOS/" + cfg.Slug, Mode: 0o755, Data: binary},
		{Name: contents + "Resources/AppIcon.icns", Mode: 0o644, Data: icns},
	}
	for _, f := range assets {
		bundle = append(bundle, File{Name: contents + "Resources/" + f.Name, Mode: 0o644, Data: f.Data})
	}
	return bundle
}

// ReadAppBundle reads the bundle at root as the files of a zip, under the
// folder name. Each file in Contents/MacOS is a program, with mode 0755, and
// each other file has mode 0644. So the zip is the same on each build
// computer, also when its file system has no file modes, as on Windows.
func ReadAppBundle(root, name string) ([]File, error) {
	files, err := ReadTree(root, name)
	for i := range files {
		files[i].Mode = 0o644
		if strings.HasPrefix(files[i].Name, name+"/Contents/MacOS/") {
			files[i].Mode = 0o755
		}
	}
	return files, err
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
	if cfg.DeepLink != nil {
		// macOS opens the app for a URL of the scheme, and sends the URL to
		// it as an event.
		b.WriteString("\t<key>CFBundleURLTypes</key>\n\t<array>\n\t\t<dict>\n")
		fmt.Fprintf(&b, "\t\t\t<key>CFBundleURLName</key>\n\t\t\t<string>%s</string>\n", escape(cfg.Identifier))
		fmt.Fprintf(&b, "\t\t\t<key>CFBundleURLSchemes</key>\n\t\t\t<array>\n\t\t\t\t<string>%s</string>\n\t\t\t</array>\n", escape(cfg.DeepLink.Scheme))
		b.WriteString("\t\t</dict>\n\t</array>\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
