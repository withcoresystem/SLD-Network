package thumbnail

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/HugoSmits86/nativewebp"
	xdraw "golang.org/x/image/draw"
)

const (
	MaxWidth  = 360
	MaxHeight = 240
	maxPixels = 16 << 20
)

type Result struct {
	Data   []byte
	MIME   string
	Width  int
	Height int
}

// Generate decodes a PNG/JPEG/WebP image, downscales it to fit inside
// MaxWidth x MaxHeight, and encodes a compact WebP thumbnail. PNG is used only
// as a fallback when WebP encoding fails.
func Generate(data []byte) (Result, error) {
	img, cfg, err := decode(data)
	if err != nil {
		return Result{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return Result{}, fmt.Errorf("image is too large")
	}
	w, h := cfg.Width, cfg.Height
	scale := math.Min(float64(MaxWidth)/float64(w), float64(MaxHeight)/float64(h))
	if scale < 1 {
		w = max(1, int(math.Round(float64(w)*scale)))
		h = max(1, int(math.Round(float64(h)*scale)))
	}

	// Labels are printed on white stock. Composite alpha on white so thumbnails
	// look the same in the template grid.
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	if w == cfg.Width && h == cfg.Height {
		draw.Draw(canvas, canvas.Bounds(), img, img.Bounds().Min, draw.Over)
	} else {
		xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), img, img.Bounds(), draw.Over, nil)
	}

	var buf bytes.Buffer
	if err := nativewebp.Encode(&buf, canvas, &nativewebp.Options{
		CompressionLevel: nativewebp.DefaultCompression,
	}); err == nil && buf.Len() > 0 {
		return Result{Data: buf.Bytes(), MIME: "image/webp", Width: w, Height: h}, nil
	}

	buf.Reset()
	if err := png.Encode(&buf, canvas); err != nil {
		return Result{}, err
	}
	return Result{Data: buf.Bytes(), MIME: "image/png", Width: w, Height: h}, nil
}

func decode(data []byte) (image.Image, image.Config, error) {
	switch {
	case len(data) >= 8 && bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, image.Config{}, err
		}
		img, err := png.Decode(bytes.NewReader(data))
		return img, cfg, err
	case len(data) >= 2 && data[0] == 0xff && data[1] == 0xd8:
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, image.Config{}, err
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		return img, cfg, err
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		cfg, err := nativewebp.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, image.Config{}, err
		}
		img, err := nativewebp.Decode(bytes.NewReader(data))
		return img, cfg, err
	default:
		return nil, image.Config{}, fmt.Errorf("only PNG, JPEG and WebP images are supported")
	}
}
