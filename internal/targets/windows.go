package targets

import (
	"bytes"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

// iconID is the resource ID of the app icon. Wails loads the icon of its
// dialogs from this ID, and Explorer shows the first icon of the .exe.
var iconID = winres.ID(3)

// Resources returns the Windows resources of the .exe as a COFF object, for a
// .syso file that go build links into the binary: the app icon, the version,
// and a manifest that turns on per-monitor DPI and the common controls v6.
// The manifest matches the one Wails makes for its own builds.
func Resources(cfg config.Config, icon *winres.Icon, arch, fileName string) ([]byte, error) {
	var rs winres.ResourceSet
	// A server may have no app icon.
	if icon != nil {
		if err := rs.SetIcon(iconID, icon); err != nil {
			return nil, err
		}
	}
	rs.SetManifest(winres.AppManifest{
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
	})

	var vi version.Info
	vi.SetFileVersion(cfg.Version)
	vi.SetProductVersion(cfg.Version)
	description := cfg.Description
	if description == "" {
		description = cfg.Name
	}
	for key, value := range map[string]string{
		version.ProductName:      cfg.Name,
		version.FileDescription:  description,
		version.CompanyName:      cfg.Publisher,
		version.OriginalFilename: fileName,
		version.InternalName:     cfg.Slug,
	} {
		if value == "" {
			continue
		}
		if err := vi.Set(version.LangDefault, key, value); err != nil {
			return nil, err
		}
	}
	rs.SetVersionInfo(vi)

	var out bytes.Buffer
	if err := rs.WriteObject(&out, winres.Arch(arch)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
