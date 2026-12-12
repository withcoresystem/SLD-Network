package thumbnail

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/HugoSmits86/nativewebp"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), 180, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGenerateWebP(t *testing.T) {
	res, err := Generate(testPNG(t, 900, 1200))
	if err != nil {
		t.Fatal(err)
	}
	if res.MIME != "image/webp" {
		t.Fatalf("mime = %s", res.MIME)
	}
	if res.Width > MaxWidth || res.Height > MaxHeight {
		t.Fatalf("size = %dx%d", res.Width, res.Height)
	}
	img, err := nativewebp.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode webp: %v", err)
	}
	if img.Bounds().Dx() != res.Width || img.Bounds().Dy() != res.Height {
		t.Fatalf("decoded dimensions = %v", img.Bounds())
	}
	if len(res.Data) >= len(testPNG(t, 900, 1200)) {
		t.Fatalf("thumbnail should be smaller than source")
	}
}

func TestGenerateDoesNotUpscale(t *testing.T) {
	res, err := Generate(testPNG(t, 120, 80))
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 120 || res.Height != 80 {
		t.Fatalf("size = %dx%d", res.Width, res.Height)
	}
}
