package print

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

// Render draws the template at the profile DPI and encodes it for the target
// printer. v1 uses a raster payload so Vietnamese text and every barcode
// symbology are reproduced exactly; native text/barcode encoders can be added
// later behind the same API.
func Render(t *label.Template, profile Profile, copies int) ([]byte, error) {
	if t == nil {
		return nil, fmt.Errorf("template is nil")
	}
	if err := validate(profile, copies); err != nil {
		return nil, err
	}

	layout := t.Layout.Normalized(t.Size)
	if layout.Multi(t.Size) {
		out, _, err := renderPageJob(t, profile, copies, []map[string]any{{}}, 0)
		return out, err
	}

	if profile.Mode != "raster" {
		if profile.Protocol == "zpl" {
			if out, ok, err := renderZPLNative(t, profile, copies); err == nil && ok {
				return out, nil
			}
		}
		if profile.Protocol == "tspl" {
			if out, ok, err := renderTSPLNative(t, profile, copies); err == nil && ok {
				return out, nil
			}
		}
	}

	res, err := render.RenderPNG(t, render.Options{DPI: profile.DPI, Transparent: false})
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		return nil, fmt.Errorf("decode render: %w", err)
	}
	w, h, bpr, bits := monoBitmap(img)

	switch profile.Protocol {
	case "zpl":
		payload := hex.EncodeToString(bits)
		return encodeZPL(w, h, bpr, payload, profile, copies), nil
	case "tspl":
		// TSPL BITMAP uses the opposite bit convention: 0 = black, 1 = white.
		payload := hex.EncodeToString(invertBits(bits))
		return encodeTSPL(t, bpr, h, payload, profile, copies), nil
	case "sbpl":
		return encodeSBPLPage(t.Size.WidthMM, t.Size.HeightMM, w, h, bpr, bits, profile, copies), nil
	case "dpl":
		return encodeDPLPage(t.Size.WidthMM, t.Size.HeightMM, w, h, bpr, bits, profile, copies), nil
	case "ipl":
		return encodeIPLPage(t.Size.WidthMM, t.Size.HeightMM, w, h, bpr, bits, profile, copies)
	default:
		return nil, fmt.Errorf("unsupported protocol %q", profile.Protocol)
	}
}

func monoBitmap(img image.Image) (w, h, bytesPerRow int, bits []byte) {
	b := img.Bounds()
	w = b.Dx()
	h = b.Dy()
	bytesPerRow = (w + 7) / 8
	bits = make([]byte, bytesPerRow*h)
	for y := 0; y < h; y++ {
		row := y * bytesPerRow
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a < 0x2000 {
				continue
			}
			// Integer luminance; threshold roughly mid-grey.
			lum := (299*r + 587*g + 114*bl) / 1000
			if lum < 0x8000 {
				bits[row+x/8] |= 1 << uint(7-(x%8))
			}
		}
	}
	return w, h, bytesPerRow, bits
}

func invertBits(bits []byte) []byte {
	out := make([]byte, len(bits))
	for i, b := range bits {
		out[i] = ^b
	}
	return out
}

func encodeZPL(w, h, bpr int, payload string, profile Profile, copies int) []byte {
	ox, oy := profile.offsetDots()
	var b strings.Builder
	b.WriteString("^XA\n")
	fmt.Fprintf(&b, "^LH%d,%d\n", ox, oy)
	b.WriteString(mediaZPL(profile))
	fmt.Fprintf(&b, "^PW%d\n^LL%d\n", w, h)
	fmt.Fprintf(&b, "~SD%d\n^PR%d\n", clamp(profile.Darkness, 0, 30), clamp(profile.Speed, 1, 14))
	fmt.Fprintf(&b, "^FO0,0^GFA,%d,%d,%d,%s^FS\n", bpr*h, bpr*h, bpr, payload)
	if copies > 1 {
		fmt.Fprintf(&b, "^PQ%d\n", copies)
	}
	b.WriteString("^XZ\n")
	return []byte(b.String())
}

func encodeTSPL(t *label.Template, bpr, h int, payload string, profile Profile, copies int) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "SIZE %.1f mm,%.1f mm\r\n", t.Size.WidthMM, t.Size.HeightMM)
	b.WriteString(mediaTSPL(profile))
	b.WriteString("DIRECTION 1\r\n")
	b.WriteString(offsetTSPL(profile))
	fmt.Fprintf(&b, "DENSITY %d\r\nSPEED %d\r\n", clamp(profile.Darkness, 0, 15), clamp(profile.Speed, 1, 14))
	b.WriteString("CLS\r\n")
	fmt.Fprintf(&b, "BITMAP 0,0,%d,%d,0,%s\r\n", bpr, h, payload)
	fmt.Fprintf(&b, "PRINT 1,%d\r\n", copies)
	return []byte(b.String())
}

func clamp(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// isNativePrinterFont reports whether a text element can safely use the
// printer's built-in font. Bundled label fonts (Noto Sans, Liberation Sans and
// their aliases) are acceptable for existing native output; custom fonts and
// OpenMono Nerd must be rasterized to keep preview/print identical.
func isNativePrinterFont(family string) bool {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "", "noto sans", "liberation sans", "arial", "inter":
		return true
	default:
		return false
	}
}
