package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestEscposRaster(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 8, 2))
	img.SetGray(0, 0, color.Gray{Y: 0})
	img.SetGray(1, 0, color.Gray{Y: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	out, err := escposRaster(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 10 || out[0] != 0x1b || out[1] != 0x40 {
		t.Fatalf("missing ESC @ header: %x", out[:min(8, len(out))])
	}
	if !bytes.Contains(out, []byte{0x1d, 0x76, 0x30, 0x00}) {
		t.Fatalf("missing GS v 0 raster command")
	}
	if !bytes.HasSuffix(out, []byte{0x1d, 0x56, 0x00}) {
		t.Fatalf("missing cut command")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestRasterizeSVG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="60mm" height="40mm" viewBox="0 0 60 40"><rect width="60" height="40" fill="#fff"/><path d="M0 0 L60 40 L0 40 Z" fill="#000"/></svg>`)
	img, err := rasterizeSVG(svg, 203)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 480 || img.Bounds().Dy() != 320 {
		t.Fatalf("size = %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	out := escposRasterImage(img)
	if out[0] != 0x1b || out[1] != 0x40 {
		t.Fatalf("missing ESC @")
	}
}
