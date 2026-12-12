package render

import (
	"strings"

	"github.com/fogleman/gg"
	"github.com/withcoresystem/sld-network/internal/label"
	"golang.org/x/image/font"
	"golang.org/x/text/unicode/norm"
)

// TextOverflows reports whether a text/rich-text element needs more height
// than its box, or contains a word wider than the box. It uses the same font
// shaping and wrapping as the renderer with a fixed measuring scale.
func TextOverflows(el label.Element) (bool, error) {
	text := norm.NFC.String(el.Text)
	if strings.TrimSpace(text) == "" {
		return false, nil
	}
	const measurePxPerMM = 4.0
	w := el.W * measurePxPerMM
	h := el.H * measurePxPerMM
	if w <= 0 || h <= 0 {
		return true, nil
	}
	sizePt := el.Style.FontSizePt
	if sizePt <= 0 {
		sizePt = 10
	}
	if el.Style.Subscript || el.Style.Superscript {
		sizePt *= 0.68
	}
	sizePx := sizePt / 72 * 25.4
	face, err := fontFaceForText(el.Style.FontFamily, el.Style.Bold, el.Style.Italic, sizePx, text)
	if err != nil {
		// Missing platform fonts are not a layout error.
		return false, nil
	}
	dc := gg.NewContext(1, 1)
	dc.SetFontFace(face)
	lines := dc.WordWrap(text, w)
	if len(lines) == 0 {
		return false, nil
	}
	lineSpacing := 1.2
	if el.Style.LineSpacing > 0 {
		lineSpacing *= el.Style.LineSpacing
	}
	totalH := float64(len(lines))*dc.FontHeight()*lineSpacing - (lineSpacing-1)*dc.FontHeight()
	if totalH > h+0.5 {
		return true, nil
	}
	for _, line := range lines {
		width, _ := dc.MeasureString(line)
		if width > w+0.5 {
			return true, nil
		}
	}
	return false, nil
}

// MeasureTextMM returns the advance width of text in millimetres at the given
// font size. It is used by the vector exporters to position rich-text runs.
func MeasureTextMM(text, family string, bold, italic bool, sizeMM float64) float64 {
	text = norm.NFC.String(text)
	if text == "" || sizeMM <= 0 {
		return 0
	}
	face, err := fontFaceForText(family, bold, italic, sizeMM, text)
	if err != nil {
		return float64(len([]rune(text))) * sizeMM * 0.55
	}
	return float64(font.MeasureString(face, text)) / 64
}
