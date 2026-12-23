package print

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"sort"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

// renderTSPLNative encodes a TSPL job with native barcodes/shapes and native
// ASCII text. Labels containing white-on-black elements fall back to the
// full-label raster path, where white pixels can be represented exactly.
func renderTSPLNative(t *label.Template, profile Profile, copies int) ([]byte, bool, error) {
	hiddenGroups := t.HiddenGroups()
	for _, el := range t.Elements {
		if !el.Hidden && !hiddenGroups[el.GroupID] && elementHasWhite(el) {
			return nil, false, nil
		}
	}

	dpi := profile.DPI
	pxPerMM := float64(dpi) / 25.4
	var b strings.Builder
	fmt.Fprintf(&b, "SIZE %.1f mm,%.1f mm\r\n", t.Size.WidthMM, t.Size.HeightMM)
	b.WriteString(mediaTSPL(profile))
	b.WriteString("DIRECTION 1\r\n")
	b.WriteString(offsetTSPL(profile))
	fmt.Fprintf(&b, "DENSITY %d\r\nSPEED %d\r\n", clamp(profile.Darkness, 0, 15), clamp(profile.Speed, 1, 14))
	b.WriteString("CLS\r\n")

	els := append([]label.Element(nil), t.Elements...)
	sort.SliceStable(els, func(i, j int) bool { return els[i].Z < els[j].Z })
	for _, el := range els {
		if el.Hidden || hiddenGroups[el.GroupID] {
			continue
		}
		if el.Type == label.ElementTable {
			return nil, false, nil
		}
		if err := tsplElement(&b, el, pxPerMM); err != nil {
			if el.Type == label.ElementImage {
				return nil, false, nil
			}
			if err := tsplRasterElement(&b, el, dpi); err != nil {
				return nil, false, nil
			}
		}
	}
	fmt.Fprintf(&b, "PRINT 1,%d\r\n", copies)
	return []byte(b.String()), true, nil
}

func tsplElement(b *strings.Builder, el label.Element, pxPerMM float64) error {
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
		return tsplText(b, el, x, y, pxPerMM)
	case label.ElementBarcode:
		return tsplBarcode(b, el, x, y, w, h, pxPerMM)
	case label.ElementRect:
		if el.Shape != "" && el.Shape != "rect" {
			return errNativeUnsupported
		}
		if el.Style.LineStyle != "" && el.Style.LineStyle != "solid" {
			return errNativeUnsupported
		}
		return tsplRect(b, el, x, y, w, h, pxPerMM)
	default:
		return errNativeUnsupported
	}
}

func tsplText(b *strings.Builder, el label.Element, x, y, pxPerMM float64) error {
	if el.Text == "" || strings.ContainsAny(el.Text, "\n\r") || !isASCII(el.Text) {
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
	if normalizeColor(el.Style.Color) == "white" {
		return errNativeUnsupported
	}
	sizePt := el.Style.FontSizePt
	if sizePt <= 0 {
		sizePt = 10
	}
	heightDots := sizePt / 72 * pxPerMM * 25.4
	ymul := int(math.Max(1, math.Min(10, math.Round(heightDots/24))))
	xmul := int(math.Max(1, math.Min(10, math.Round(heightDots*0.55/16))))
	if el.Style.Bold {
		xmul = int(math.Min(10, float64(xmul)*1.15+0.5))
	}
	fmt.Fprintf(b, "TEXT %d,%d,\"3\",0,%d,%d,\"%s\"\r\n", int(math.Round(x)), int(math.Round(y)), xmul, ymul, el.Text)
	return nil
}

func tsplBarcode(b *strings.Builder, el label.Element, x, y, w, h, pxPerMM float64) error {
	if el.Barcode == nil || el.Barcode.Data == "" {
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
		narrow := int(math.Floor(w / float64(modules)))
		if narrow < 1 {
			return errNativeUnsupported
		}
		narrow = min(narrow, 10)
		actualW := modules * narrow
		bx := x + (w-float64(actualW))/2
		barH := h
		if el.Barcode.ShowText {
			barH -= 3.2 * pxPerMM
		}
		if barH < 8 {
			return errNativeUnsupported
		}
		human := 0
		if el.Barcode.ShowText {
			human = 1
		}
		code := "128"
		if sym == "code39" {
			code = "39"
		}
		if sym == "ean13" {
			code = "EAN13"
		}
		fmt.Fprintf(b, "BARCODE %d,%d,\"%s\",%d,%d,0,%d,%d,\"%s\"\r\n",
			int(math.Round(bx)), int(math.Round(y)), code, int(math.Round(barH)), human, narrow, narrow*2, el.Barcode.Data)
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
		fmt.Fprintf(b, "QRCODE %d,%d,%s,%d,A,0,\"%s\"\r\n", int(math.Round(bx)), int(math.Round(by)), level, cell, el.Barcode.Data)
		return nil
	default:
		return errNativeUnsupported
	}
}

func tsplRect(b *strings.Builder, el label.Element, x, y, w, h, pxPerMM float64) error {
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
	if fill == "black" {
		fmt.Fprintf(b, "BAR %d,%d,%d,%d\r\n", int(math.Round(x)), int(math.Round(y)), int(math.Round(w)), int(math.Round(h)))
	}
	if stroke == "black" {
		thickness := int(math.Max(1, math.Round(el.Style.StrokeWidthMM*pxPerMM)))
		fmt.Fprintf(b, "BOX %d,%d,%d,%d,%d\r\n", int(math.Round(x)), int(math.Round(y)), int(math.Round(x+w)), int(math.Round(y+h)), thickness)
	}
	return nil
}

func tsplRasterElement(b *strings.Builder, el label.Element, dpi int) error {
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
	fmt.Fprintf(b, "BITMAP %d,%d,%d,%d,0,%s\r\n", x, y, bpr, len(bits)/bpr, hexString(invertBits(bits)))
	return nil
}
