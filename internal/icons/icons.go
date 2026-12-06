// Package icons makes the app icon in the sizes and formats that each
// platform reads, from one square PNG.
package icons

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/jackmordaunt/icns/v3"
	"github.com/tc-hib/winres"
	"golang.org/x/image/draw"
)

// LinuxSizes are the sizes that the OS packages install into the hicolor icon
// theme.
var LinuxSizes = []int{16, 24, 32, 48, 64, 128, 256, 512}

// windowsSizes are the sizes inside the .ico. Explorer and the taskbar pick
// the one that fits the scale of the screen.
var windowsSizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

// Load reads the app icon at path.
func Load(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	img, err := png.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

// PNG returns the icon scaled to size by size pixels.
func PNG(img image.Image, size int) ([]byte, error) {
	scaled := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, scaled); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Windows returns the icon for the resources of a Windows .exe.
func Windows(img image.Image) (*winres.Icon, error) {
	return winres.NewIconFromResizedImage(img, windowsSizes)
}

// ICNS returns the icon as a macOS .icns file.
func ICNS(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := icns.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
