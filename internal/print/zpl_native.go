package print

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

var errNativeUnsupported = errors.New("native encoding not supported")

// renderZPLNative encodes the template with native ZPL text/barcode/shape
// commands where possible and rasterizes only the remaining elements. It
// returns ok=false when the whole label must use the raster fallback (for
// example white-on-black text that cannot be expressed safely).
func renderZPLNative(t *label.Template, profile Profile, copies int) (out []byte, ok bool, err error) {
	dpi := profile.DPI
	pxPerMM := float64(dpi) / 25.4
	width := int(math.Round(t.Size.WidthMM * pxPerMM))
	height := int(math.Round(t.Size.HeightMM * pxPerMM))

	ox, oy := profile.offsetDots()
	var b strings.Builder
	b.WriteString("^XA\n")
	fmt.Fprintf(&b, "^LH%d,%d\n", ox, oy)
	b.WriteString(mediaZPL(profile))
	fmt.Fprintf(&b, "^PW%d\n^LL%d\n", width, height)
	fmt.Fprintf(&b, "~SD%d\n^PR%d\n", clamp(profile.Darkness, 0, 30), clamp(profile.Speed, 1, 14))

	els := append([]label.Element(nil), t.Elements...)
	sort.SliceStable(els, func(i, j int) bool { return els[i].Z < els[j].Z })
	hiddenGroups := t.HiddenGroups()
	for _, el := range els {
		if el.Hidden || hiddenGroups[el.GroupID] {
			continue
		}
		if el.Type == label.ElementTable {
			return nil, false, nil
		}
		if err := zplElement(&b, el, pxPerMM); err != nil {
			if !errors.Is(err, errNativeUnsupported) {
				return nil, false, err
			}
			if elementHasWhite(el) || el.Type == label.ElementImage {
				return nil, false, nil
			}
			if err := zplRasterElement(&b, el, dpi); err != nil {
				return nil, false, nil
			}
		}
	}

	if copies > 1 {
		fmt.Fprintf(&b, "^PQ%d\n", copies)
	}
	b.WriteString("^XZ\n")
	return []byte(b.String()), true, nil
}

func zplElement(b *strings.Builder, el label.Element, pxPerMM float64) error {
	if el.Rotation != 0 || el.FlipX || el.FlipY {
		return errNativeUnsupported
	}
	x := el.X * pxPerMM
	y := el.Y * pxPerMM
	w := el.W * pxPerMM
	h := el.H * pxPerMM
	if w <= 0 || h <= 0 {
		return errNativeUnsupported
	}

	switch el.Type {
	case label.ElementText:
		return zplText(b, el, x, y, pxPerMM)
	case label.ElementBarcode:
		return zplBarcode(b, el, x, y, w, h, pxPerMM)
	case label.ElementRect:
		if el.Shape != "" && el.Shape != "rect" {
			return errNativeUnsupported
		}
		if el.Style.LineStyle != "" && el.Style.LineStyle != "solid" {
			return errNativeUnsupported
		}
		return zplRect(b, el, x, y, w, h, pxPerMM)
	default:
		return errNativeUnsupported
	}
}

func zplText(b *strings.Builder, el label.Element, x, y, pxPerMM float64) error {
	if el.Text == "" || strings.ContainsAny(el.Text, "\n\r^~\\") || !isASCII(el.Text) {
		return errNativeUnsupported
	}
	if !isNativePrinterFont(el.Style.FontFamily) {
		return errNativeUnsupported
	}
	if el.Style.Align != "" && el.Style.Align != "left" {
		return errNativeUnsupported
	}
	if el.Style.VerticalAlign != "" && el.Style.VerticalAlign != "top" {
		return errNativeUnsupported
	}
	color := normalizeColor(el.Style.Color)
	if color == "" {
		color = "black"
	}
	sizePt := el.Style.FontSizePt
	if sizePt <= 0 {
		sizePt = 10
	}
	fontH := int(math.Max(6, math.Round(sizePt/72*pxPerMM*25.4)))
	fontW := int(math.Max(4, math.Round(float64(fontH)*0.55)))
	if el.Style.Bold {
		fontW = int(math.Round(float64(fontW) * 1.15))
	}
	fmt.Fprintf(b, "^FO%d,%d", int(math.Round(x)), int(math.Round(y)))
	if color == "white" {
		b.WriteString("^FR")
	}
	fmt.Fprintf(b, "^A0N,%d,%d^FD%s^FS\n", fontH, fontW, el.Text)
	return nil
}

func zplBarcode(b *strings.Builder, el label.Element, x, y, w, h, pxPerMM float64) error {
	if el.Barcode == nil || el.Barcode.Data == "" || strings.ContainsAny(el.Barcode.Data, "^~\\") {
		return errNativeUnsupported
	}
	if el.Barcode.TextSizeMM > 0 || el.Barcode.TextOffsetMM != 0 || el.Barcode.GuardBarHeightMM > 0 {
		return errNativeUnsupported
	}
	if normalizeColor(el.Style.Color) == "white" {
		return errNativeUnsupported
	}
	sym := strings.ToLower(el.Barcode.Symbology)
	bc, err := render.EncodeBarcode(el.Barcode)
	if err != nil {
		return errNativeUnsupported
	}
	bounds := bc.Bounds()

	switch sym {
	case "code128", "code39", "ean13":
		modules := bounds.Dx()
		if modules <= 0 {
			return errNativeUnsupported
		}
		module := int(math.Floor(w / float64(modules)))
		if module < 1 {
			return errNativeUnsupported
		}
		if module > 10 {
			module = 10
		}
		actualW := modules * module
		bx := x + (w-float64(actualW))/2
		barH := h
		if el.Barcode.ShowText {
			barH -= 3.2 * pxPerMM
		}
		if barH < 8 {
			return errNativeUnsupported
		}
		human := "N"
		if el.Barcode.ShowText {
			human = "Y"
		}
		fmt.Fprintf(b, "^BY%d,2,%d\n", module, int(math.Round(barH)))
		fmt.Fprintf(b, "^FO%d,%d", int(math.Round(bx)), int(math.Round(y)))
		switch sym {
		case "code128":
			fmt.Fprintf(b, "^BCN,%d,%s,N,N^FD%s^FS\n", int(math.Round(barH)), human, el.Barcode.Data)
		case "code39":
			fmt.Fprintf(b, "^B3N,N,%d,%s,N^FD%s^FS\n", int(math.Round(barH)), human, el.Barcode.Data)
		case "ean13":
			fmt.Fprintf(b, "^BEN,%d,%s,N^FD%s^FS\n", int(math.Round(barH)), human, el.Barcode.Data)
		}
		return nil
	case "qr":
		modules := bounds.Dx()
		if modules <= 0 {
			return errNativeUnsupported
		}
		cell := int(math.Floor(math.Min(w, h) / float64(modules)))
		if cell < 1 || cell > 10 {
			return errNativeUnsupported
		}
		actual := modules * cell
		bx := x + (w-float64(actual))/2
		by := y + (h-float64(actual))/2
		level := qrECLevel(el.Barcode.ErrorCorrection)
		fmt.Fprintf(b, "^FO%d,%d^BQN,2,%d^FD%sA,%s^FS\n", int(math.Round(bx)), int(math.Round(by)), cell, level, el.Barcode.Data)
		return nil
	case "datamatrix":
		modules := bounds.Dx()
		if modules <= 0 {
			return errNativeUnsupported
		}
		module := int(math.Floor(math.Min(w, h) / float64(modules)))
		if module < 1 || module > 10 {
			return errNativeUnsupported
		}
		actual := modules * module
		bx := x + (w-float64(actual))/2
		by := y + (h-float64(actual))/2
		fmt.Fprintf(b, "^FO%d,%d^BXN,%d,200^FD%s^FS\n", int(math.Round(bx)), int(math.Round(by)), module, el.Barcode.Data)
		return nil
	default:
		return errNativeUnsupported
	}
}

func zplRect(b *strings.Builder, el label.Element, x, y, w, h, pxPerMM float64) error {
	fill := normalizeColor(el.Style.Fill)
	stroke := normalizeColor(el.Style.Stroke)
	if fill == "white" || stroke == "white" {
		return errNativeUnsupported
	}
	if fill != "" && fill != "black" {
		return errNativeUnsupported
	}
	if stroke != "" && stroke != "black" {
		return errNativeUnsupported
	}
	thickness := 0
	if fill == "black" {
		thickness = int(math.Round(math.Min(w, h)))
	} else if stroke == "black" {
		thickness = int(math.Max(1, math.Round(el.Style.StrokeWidthMM*pxPerMM)))
	}
	if thickness <= 0 {
		return nil
	}
	fmt.Fprintf(b, "^FO%d,%d^GB%d,%d,%d^FS\n", int(math.Round(x)), int(math.Round(y)), int(math.Round(w)), int(math.Round(h)), thickness)
	return nil
}

func zplRasterElement(b *strings.Builder, el label.Element, dpi int) error {
	res, err := render.RenderElementPNG(el, dpi)
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		return err
	}
	_, _, bpr, bits := monoBitmap(img)
	if len(bits) == 0 {
		return nil
	}
	pxPerMM := float64(dpi) / 25.4
	x := int(math.Round(el.X * pxPerMM))
	y := int(math.Round(el.Y * pxPerMM))
	fmt.Fprintf(b, "^FO%d,%d^GFA,%d,%d,%d,%s^FS\n", x, y, len(bits), len(bits), bpr, hexString(bits))
	return nil
}

func hexString(bits []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(bits)*2)
	for i, b := range bits {
		out[i*2] = digits[b>>4]
		out[i*2+1] = digits[b&0x0f]
	}
	return string(out)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

func normalizeColor(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "none", "transparent":
		return ""
	case "black":
		return "black"
	case "white":
		return "white"
	}
	if strings.HasPrefix(s, "#") {
		h := strings.TrimPrefix(s, "#")
		switch len(h) {
		case 3:
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		case 6:
		case 8:
			h = h[:6]
		default:
			return "black"
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return "black"
		}
		r := float64((v >> 16) & 0xff)
		g := float64((v >> 8) & 0xff)
		b := float64(v & 0xff)
		lum := (0.299*r + 0.587*g + 0.114*b) / 255
		if lum >= 0.6 {
			return "white"
		}
		return "black"
	}
	// For a monochrome printer, unknown colours are treated as black.
	return "black"
}

func elementHasWhite(el label.Element) bool {
	switch el.Type {
	case label.ElementText:
		return normalizeColor(el.Style.Color) == "white"
	case label.ElementRect, label.ElementEllipse:
		return normalizeColor(el.Style.Fill) == "white" || normalizeColor(el.Style.Stroke) == "white"
	case label.ElementLine:
		return normalizeColor(el.Style.Stroke) == "white"
	case label.ElementBarcode:
		return normalizeColor(el.Style.Color) == "white"
	}
	return false
}
