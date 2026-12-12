package render

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	"github.com/fogleman/gg"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"github.com/withcoresystem/sld-network/internal/label"
)

// drawImage draws an image element, scaling it to the element bounds according
// to Style.ImageFit (contain by default).
func drawImage(dc *gg.Context, el label.Element, x, y, w, h float64) error {
	src := strings.TrimSpace(el.Src)
	if src == "" {
		return fmt.Errorf("image source is empty")
	}
	img, err := decodeImageSource(src)
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	srcW := float64(bounds.Dx())
	srcH := float64(bounds.Dy())
	if srcW <= 0 || srcH <= 0 {
		return fmt.Errorf("image has no pixels")
	}

	fit := strings.ToLower(strings.TrimSpace(el.Style.ImageFit))
	if fit == "" {
		fit = "contain"
	}

	scaleX, scaleY := w/srcW, h/srcH
	switch fit {
	case "stretch", "fill":
		// Keep independent X/Y scales.
	case "cover":
		scale := math.Max(scaleX, scaleY)
		scaleX, scaleY = scale, scale
	default: // contain
		scale := math.Min(scaleX, scaleY)
		scaleX, scaleY = scale, scale
	}

	drawW := srcW * scaleX
	drawH := srcH * scaleY
	drawX := x + (w-drawW)/2
	drawY := y + (h-drawH)/2

	dc.Push()
	dc.DrawRectangle(x, y, w, h)
	dc.Clip()
	dc.Translate(drawX, drawY)
	dc.Scale(scaleX, scaleY)
	dc.DrawImage(img, 0, 0)
	dc.Pop()
	// gg.Pop keeps the clip mask, so clear it explicitly before drawing the
	// next element.
	dc.ResetClip()
	return nil
}

func decodeImageSource(src string) (image.Image, error) {
	if strings.HasPrefix(strings.ToLower(src), "data:") {
		comma := strings.IndexByte(src, ',')
		if comma < 0 {
			return nil, fmt.Errorf("invalid data URL")
		}
		meta := src[:comma]
		payload := src[comma+1:]
		var raw []byte
		var err error
		if strings.Contains(strings.ToLower(meta), ";base64") {
			raw, err = base64.StdEncoding.DecodeString(payload)
		} else {
			raw, err = []byte(payload), nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode data URL: %w", err)
		}
		img, err := decodeImageBytes(raw)
		if err != nil {
			return nil, fmt.Errorf("decode image: %w", err)
		}
		return img, nil
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	img, err := decodeImageBytes(raw)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}

func decodeImageBytes(raw []byte) (image.Image, error) {
	lower := bytes.ToLower(raw[:min(len(raw), 1024)])
	if bytes.Contains(lower, []byte("<svg")) {
		return decodeSVG(raw)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return img, nil
}

// decodeSVG rasterizes SVG into a transparent RGBA image. The source is drawn
// at up to 1024px on its longest side so vector logos stay crisp when printed
// at 203/300/600 dpi, while still preserving transparency.
func decodeSVG(raw []byte) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(raw), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("parse SVG: %w", err)
	}
	if icon.ViewBox.W <= 0 || icon.ViewBox.H <= 0 {
		return nil, fmt.Errorf("SVG has no positive viewBox")
	}
	scale := 1024.0 / math.Max(icon.ViewBox.W, icon.ViewBox.H)
	width := int(math.Max(1, math.Round(icon.ViewBox.W*scale)))
	height := int(math.Max(1, math.Round(icon.ViewBox.H*scale)))
	icon.SetTarget(0, 0, float64(width), float64(height))
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	scanner := rasterx.NewScannerGV(width, height, img, img.Bounds())
	drawer := rasterx.NewDasher(width, height, scanner)
	icon.Draw(drawer, 1.0)
	return img, nil
}
