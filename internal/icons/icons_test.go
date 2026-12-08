package icons

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/jackmordaunt/icns/v3"
)

func square(size int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 200, A: 255})
		}
	}
	return img
}

func TestPNGScalesTheIcon(t *testing.T) {
	data, err := PNG(square(512), 48)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 48, 48) {
		t.Errorf("bounds = %v, want 48x48", img.Bounds())
	}
}

func TestICNSHoldsTheLargeSizes(t *testing.T) {
	data, err := ICNS(square(1024))
	if err != nil {
		t.Fatal(err)
	}
	img, err := icns.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1024 {
		t.Errorf("largest size = %d, want 1024", img.Bounds().Dx())
	}
}

func TestWindowsIconIsTheSameForTheSameImage(t *testing.T) {
	var files [2]bytes.Buffer
	for i := range files {
		icon, err := Windows(square(512))
		if err != nil {
			t.Fatal(err)
		}
		if err := icon.SaveICO(&files[i]); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(files[0].Bytes(), files[1].Bytes()) {
		t.Error("two .ico files of the same image differ")
	}
}
