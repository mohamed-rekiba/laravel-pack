package targets

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
	"github.com/mohamed-rekiba/laravel-pack/internal/icons"
)

func testConfig(t *testing.T, desktop bool) config.Config {
	t.Helper()
	cfg, err := config.Parse([]byte(`{"name": "Notes & Co", "slug": "notes", "version": "1.2.0",
		"identifier": "com.example.notes", "icon": "icon.png",` + windowBlock(desktop) + `
		"publisher": "Example <dev@example.com>",
		"linux": {"targets": ["deb", "rpm"], "depends": {"deb": ["libsqlite3-0"], "rpm": ["sqlite-libs"]}},
		"macos": {}}`))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// windowBlock is the window block of a desktop app, or nothing for a server.
func windowBlock(desktop bool) string {
	if desktop {
		return ` "window": {},`
	}
	return ""
}

func TestAppBundleHoldsTheAppTheIconAndInfoPlist(t *testing.T) {
	cfg := testConfig(t, true)
	bundle := AppBundle(cfg, "Notes-1.2.0-macos-arm64.app", []byte("binary"), []byte("icns"), nil)

	byName := map[string]File{}
	for _, f := range bundle {
		byName[f.Name] = f
	}
	if f := byName["Notes-1.2.0-macos-arm64.app/Contents/MacOS/notes"]; f.Mode != 0o755 {
		t.Errorf("the app = %+v, want mode 0755", f)
	}
	plist := string(byName["Notes-1.2.0-macos-arm64.app/Contents/Info.plist"].Data)
	for _, want := range []string{
		"<string>com.example.notes</string>",
		"<string>Notes &amp; Co</string>",
		"<key>CFBundleExecutable</key>\n\t<string>notes</string>",
		"<key>LSMinimumSystemVersion</key>\n\t<string>11.0</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("Info.plist lacks %q:\n%s", want, plist)
		}
	}
}

func TestTheZipOfAnAppBundleKeepsTheAppExecutable(t *testing.T) {
	cfg := testConfig(t, true)
	root := t.TempDir()
	if err := WriteTree(root, AppBundle(cfg, "Notes.app", []byte("binary"), []byte("icns"), nil)); err != nil {
		t.Fatal(err)
	}
	// A file system with no modes, as on Windows, reads the app as a plain
	// file.
	app := filepath.Join(root, "Notes.app", "Contents", "MacOS", "notes")
	if err := os.Chmod(app, 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := ReadAppBundle(filepath.Join(root, "Notes.app"), "Notes.app")
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]os.FileMode{}
	for _, f := range files {
		modes[f.Name] = f.Mode
	}
	if modes["Notes.app/Contents/MacOS/notes"] != 0o755 {
		t.Errorf("the app = %v, want mode 0755", modes["Notes.app/Contents/MacOS/notes"])
	}
	if modes["Notes.app/Contents/Info.plist"] != 0o644 {
		t.Errorf("Info.plist = %v, want mode 0644", modes["Notes.app/Contents/Info.plist"])
	}
}

func TestAppBundleRegistersTheDeepLinkScheme(t *testing.T) {
	plistOf := func(cfg config.Config) string {
		for _, f := range AppBundle(cfg, "Notes.app", nil, nil, nil) {
			if strings.HasSuffix(f.Name, "/Info.plist") {
				return string(f.Data)
			}
		}
		t.Fatal("no Info.plist")
		return ""
	}
	cfg := testConfig(t, true)
	if plist := plistOf(cfg); strings.Contains(plist, "CFBundleURLTypes") {
		t.Errorf("with no deepLink, Info.plist has CFBundleURLTypes:\n%s", plist)
	}

	cfg.DeepLink = &config.DeepLink{Scheme: "notes"}
	want := "\t<key>CFBundleURLTypes</key>\n\t<array>\n\t\t<dict>\n" +
		"\t\t\t<key>CFBundleURLName</key>\n\t\t\t<string>com.example.notes</string>\n" +
		"\t\t\t<key>CFBundleURLSchemes</key>\n\t\t\t<array>\n\t\t\t\t<string>notes</string>\n\t\t\t</array>\n" +
		"\t\t</dict>\n\t</array>\n"
	if plist := plistOf(cfg); !strings.Contains(plist, want) {
		t.Errorf("Info.plist lacks the scheme notes:\n%s", plist)
	}
}

func TestResourcesAreTheSameForTheSameInput(t *testing.T) {
	cfg := testConfig(t, true)
	icon, err := icons.Windows(image.NewNRGBA(image.Rect(0, 0, 256, 256)))
	if err != nil {
		t.Fatal(err)
	}
	first, err := Resources(cfg, icon, "amd64", "notes-1.2.0-windows-amd64.exe")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Resources(cfg, icon, "amd64", "notes-1.2.0-windows-amd64.exe")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("two resource objects of the same input differ")
	}
	if !bytes.Contains(first, []byte("permonitorv2")) {
		t.Error("the manifest does not turn on per-monitor DPI")
	}
}

func linuxPackage(t *testing.T, format string, desktop bool, key string) (string, []byte) {
	t.Helper()
	name, data, err := LinuxPackage(testConfig(t, desktop), Package{
		Format: format, Arch: "amd64", Binary: []byte("binary"),
		Entry: []byte("[Desktop Entry]\n"), Icons: map[int][]byte{16: []byte("png16"), 512: []byte("png512")},
		MTime: mtime, Key: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	return name, data
}

func TestLinuxPackagesAreTheSameForTheSameInput(t *testing.T) {
	for format, wantName := range map[string]string{"deb": "notes_1.2.0_amd64.deb", "rpm": "notes-1.2.0-1.x86_64.rpm"} {
		name, first := linuxPackage(t, format, true, "")
		_, second := linuxPackage(t, format, true, "")
		if name != wantName {
			t.Errorf("%s name = %q, want %q", format, name, wantName)
		}
		if !bytes.Equal(first, second) {
			t.Errorf("two %s packages of the same input differ", format)
		}
		for _, want := range []string{"/usr/bin/notes", "com.example.notes.desktop", "hicolor/512x512/apps/com.example.notes.png"} {
			if format == "rpm" && !bytes.Contains(first, []byte(filepathBase(want))) {
				t.Errorf("%s lacks %s", format, want)
			}
		}
	}
}

func filepathBase(p string) string { return filepath.Base(p) }

func TestLinuxPackageInEmbedModeHoldsOnlyTheApp(t *testing.T) {
	_, desktop := linuxPackage(t, "rpm", true, "")
	_, embed := linuxPackage(t, "rpm", false, "")
	if !bytes.Contains(desktop, []byte("libwebkitgtk-6.0.so.4")) {
		t.Error("the desktop rpm does not need WebKitGTK")
	}
	if bytes.Contains(embed, []byte("libwebkitgtk")) || bytes.Contains(embed, []byte("com.example.notes.desktop")) {
		t.Error("the embed rpm holds the desktop parts")
	}
	if !bytes.Contains(embed, []byte("sqlite-libs")) {
		t.Error("the rpm lacks linux.depends.rpm")
	}
}

func TestTheRPMOfARustDesktopAppNeedsGTK3(t *testing.T) {
	_, data, err := LinuxPackage(testConfig(t, true), Package{
		Format: "rpm", Arch: "amd64", Binary: []byte("binary"), Entry: []byte("[Desktop Entry]\n"),
		Rust: true, MTime: mtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"libgtk-3.so.0()(64bit)", "libwebkit2gtk-4.1.so.0()(64bit)", "libdbus-1.so.3()(64bit)"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("the rpm does not need %s", want)
		}
	}
	if bytes.Contains(data, []byte("libwebkitgtk-6.0")) {
		t.Error("the rpm needs the WebKitGTK of the Go runtime library")
	}
}

func TestLinuxPackagesAreSignedWithTheKey(t *testing.T) {
	key := throwawayKey(t)
	_, plain := linuxPackage(t, "deb", true, "")
	_, signed := linuxPackage(t, "deb", true, key)
	if !bytes.Contains(signed, []byte("_gpgorigin")) || bytes.Contains(plain, []byte("_gpgorigin")) {
		t.Error("the signed deb has no _gpgorigin member, or the plain one has one")
	}
	_, rpm := linuxPackage(t, "rpm", true, key)
	_, rpmPlain := linuxPackage(t, "rpm", true, "")
	if len(rpm) <= len(rpmPlain) {
		t.Error("the signed rpm is not larger than the plain one")
	}
}

// throwawayKey writes a new armored GPG private key with no passphrase, for
// one test, and returns its path.
func throwawayKey(t *testing.T) string {
	t.Helper()
	entity, err := openpgp.NewEntity("Test", "", "test@example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w, err := armor.Encode(&out, openpgp.PrivateKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := entity.SerializePrivate(w, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "key.asc")
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheDebOfARustDesktopAppNeedsWebKitGTK240(t *testing.T) {
	_, data, err := LinuxPackage(testConfig(t, true), Package{
		Format: "deb", Arch: "amd64", Binary: []byte("binary"), Entry: []byte("[Desktop Entry]\n"),
		Rust: true, MTime: mtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	control := debControl(t, data)
	// The Rust bridge reads request bodies with WebKitGTK 2.40 or later.
	if !strings.Contains(control, "libwebkit2gtk-4.1-0 (>= 2.40)") {
		t.Errorf("control = %s, want libwebkit2gtk-4.1-0 (>= 2.40)", control)
	}
}

// debControl returns the control file of a .deb: an ar archive that holds
// control.tar.gz.
func debControl(t *testing.T, deb []byte) string {
	t.Helper()
	rest, ok := bytes.CutPrefix(deb, []byte("!<arch>\n"))
	if !ok {
		t.Fatal("not an ar archive")
	}
	for len(rest) >= 60 {
		name := strings.TrimRight(string(rest[:16]), " /")
		size, err := strconv.Atoi(strings.TrimSpace(string(rest[48:58])))
		if err != nil {
			t.Fatal(err)
		}
		body := rest[60 : 60+size]
		rest = rest[60+size+size%2:]
		if name != "control.tar.gz" {
			continue
		}
		zipped, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		files := tar.NewReader(zipped)
		for {
			header, err := files.Next()
			if err != nil {
				t.Fatalf("no control file: %v", err)
			}
			if path.Base(header.Name) == "control" {
				text, err := io.ReadAll(files)
				if err != nil {
					t.Fatal(err)
				}
				return string(text)
			}
		}
	}
	t.Fatal("no control.tar.gz")
	return ""
}

// assetFiles are the files of an assets folder named public.
var assetFiles = []File{
	{Name: "public/build/manifest.json", Mode: 0o644, Data: []byte("{}")},
	{Name: "public/favicon.ico", Mode: 0o644, Data: []byte("icon")},
}

func TestALinuxPackageInstallsTheAssetsFolderNextToTheApp(t *testing.T) {
	if _, _, err := LinuxPackage(testConfig(t, true), Package{
		Format: "deb", Arch: "amd64", Binary: []byte("binary"), Assets: assetFiles, MTime: mtime,
	}); err != nil {
		t.Fatalf("deb: %v", err)
	}
	_, data, err := LinuxPackage(testConfig(t, true), Package{
		Format: "rpm", Arch: "amd64", Binary: []byte("binary"), Assets: assetFiles, MTime: mtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	// An rpm keeps the folders and the base names of its files apart, and
	// the target of a symlink as it is.
	for _, want := range []string{"/usr/lib/notes/", "/usr/lib/notes/public/build/", "favicon.ico", "manifest.json", "/usr/lib/notes/notes"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("the rpm lacks %s", want)
		}
	}
}

func TestAnAppBundleHoldsTheAssetsFolderInResources(t *testing.T) {
	byName := map[string]File{}
	for _, f := range AppBundle(testConfig(t, true), "Notes.app", []byte("binary"), []byte("icns"), assetFiles) {
		byName[f.Name] = f
	}
	if f, ok := byName["Notes.app/Contents/Resources/public/favicon.ico"]; !ok || f.Mode != 0o644 {
		t.Errorf("the bundle = %v, want public/favicon.ico in Contents/Resources", byName)
	}
}
