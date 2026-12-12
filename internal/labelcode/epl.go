package labelcode

import (
	"fmt"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
)

func parseEPL(code string) (*label.Template, []string) {
	b := newBuilder()
	offsetX := 0.0
	offsetY := 0.0

	for _, raw := range splitLines(code) {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		switch line[0] {
		case 'q', 'Q':
			value := toFloat(strings.Split(line[1:], ",")[0])
			if value > 0 {
				if line[0] == 'q' {
					b.tpl.Size.WidthMM = dotsToMM(value)
				} else {
					b.tpl.Size.HeightMM = dotsToMM(value)
				}
			}

		case 'A', 'a':
			fields := splitN(line[1:], 7)
			if len(fields) < 7 {
				continue
			}
			data := fields[6]
			if data == "" {
				continue
			}
			pt := eplFontPt(fields[3], toFloat(fields[4]), toFloat(fields[5]))
			b.add(label.Element{
				Type:     label.ElementText,
				X:        dotsToMM(offsetX + toFloat(fields[0])),
				Y:        dotsToMM(offsetY + toFloat(fields[1])),
				Rotation: toFloat(fields[2]),
				Text:     data,
				Style: label.Style{
					FontFamily: "Noto Sans",
					FontSizePt: pt,
					Color:      "#000000",
					Align:      "left",
				},
			})

		case 'B', 'b':
			fields := splitN(line[1:], 9)
			if len(fields) < 8 {
				continue
			}
			data := fields[7]
			showText := false
			if len(fields) >= 9 {
				showText = eplHumanReadable(fields[7])
				data = fields[8]
			}
			if data == "" {
				continue
			}
			sym, known := eplBarcodeType(fields[3])
			if !known {
				b.warn(fmt.Sprintf("unsupported EPL barcode type %s, using code128", strings.TrimSpace(fields[3])))
			}
			el := label.Element{
				Type:     label.ElementBarcode,
				X:        dotsToMM(offsetX + toFloat(fields[0])),
				Y:        dotsToMM(offsetY + toFloat(fields[1])),
				Rotation: toFloat(fields[2]),
				Barcode: &label.Barcode{
					Symbology: sym,
					Data:      data,
					ShowText:  showText,
				},
			}
			if !is2DSymbology(sym) {
				if h := toFloat(fields[6]); h > 0 {
					el.H = dotsToMM(h)
				}
			}
			b.add(el)

		case 'N', 'n':
			// Clear image buffer.
		case 'P', 'p':
			// Print / form feed.
		case 'X', 'x':
			offsetX = toFloat(strings.TrimSpace(line[1:]))
		case 'Y', 'y':
			offsetY = toFloat(strings.TrimSpace(line[1:]))
		case 'L', 'l':
			b.warn(fmt.Sprintf("unsupported EPL command %s", eplCommandName(line)))
		default:
			b.warn(fmt.Sprintf("unsupported EPL command %s", eplCommandName(line)))
		}
	}

	return b.tpl, b.warnings
}

func eplFontPt(font string, hDots, wDots float64) float64 {
	if hDots > 0 {
		return clampPt(dotsToPt(hDots))
	}
	if wDots > 0 {
		return clampPt(dotsToPt(wDots))
	}
	switch strings.TrimSpace(font) {
	case "1":
		return 8
	case "2":
		return 10
	case "3":
		return 12
	case "4":
		return 14
	case "5":
		return 18
	default:
		return 10
	}
}

func eplBarcodeType(t string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "3", "3C", "CODE39":
		return "code39", true
	case "1", "1C", "CODE128":
		return "code128", true
	case "E", "EAN", "EAN13", "EAN-13":
		return "ean13", true
	case "Q", "QR", "QRCODE":
		return "qr", true
	case "2", "2C", "ITF":
		return "itf", true
	default:
		return "code128", false
	}
}

func eplHumanReadable(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "N", "0", "OFF", "FALSE":
		return false
	default:
		return true
	}
}

func eplCommandName(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	if len(line) >= 2 && isLetter(line[0]) && isLetter(line[1]) {
		return strings.ToUpper(line[:2])
	}
	return strings.ToUpper(line[:1])
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
