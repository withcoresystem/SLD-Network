package labelcode

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
)

type tsplState struct {
	b    *builder
	refX float64
	refY float64
}

func parseTSPL(code string) (*label.Template, []string) {
	b := newBuilder()
	p := &tsplState{b: b}

	for _, raw := range splitLines(code) {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		name, rest := splitCommandLine(line)
		switch strings.ToUpper(name) {
		case "SIZE":
			fields := splitCSV(rest)
			if len(fields) >= 1 {
				if w := parseTSPLSize(fields[0]); w > 0 {
					b.tpl.Size.WidthMM = w
				}
			}
			if len(fields) >= 2 {
				if h := parseTSPLSize(fields[1]); h > 0 {
					b.tpl.Size.HeightMM = h
				}
			}

		case "GAP":
			fields := splitCSV(rest)
			if len(fields) > 0 {
				if gap := parseTSPLSize(fields[0]); gap > 0 && b.tpl.Layout != nil {
					b.tpl.Layout.GapYMm = gap
				}
			}

		case "CLS":
			// Clear image buffer.

		case "DIRECTION":
			// Print direction does not change the authored layout.

		case "REFERENCE":
			fields := splitCSV(rest)
			if len(fields) > 0 {
				p.refX = toFloat(fields[0])
			}
			if len(fields) > 1 {
				p.refY = toFloat(fields[1])
			}

		case "TEXT":
			p.text(splitCSV(rest))

		case "BARCODE":
			p.barcode(splitCSV(rest))

		case "QRCODE":
			p.qrcode(splitCSV(rest))

		case "BAR":
			p.bar(splitCSV(rest))

		case "BOX":
			p.box(splitCSV(rest))

		default:
			b.warn(fmt.Sprintf("unsupported TSPL command %s", strings.ToUpper(name)))
		}
	}

	return b.tpl, b.warnings
}

func (p *tsplState) text(fields []string) {
	if len(fields) < 7 {
		return
	}
	data := joinFrom(fields, 6)
	if data == "" {
		return
	}
	pt := tsplFontPt(fields[2], toFloat(fields[4]), toFloat(fields[5]))
	p.b.add(label.Element{
		Type:     label.ElementText,
		X:        dotsToMM(p.refX + toFloat(fields[0])),
		Y:        dotsToMM(p.refY + toFloat(fields[1])),
		Rotation: toFloat(fields[3]),
		Text:     data,
		Style: label.Style{
			FontFamily: "Noto Sans",
			FontSizePt: pt,
			Color:      "#000000",
			Align:      "left",
		},
	})
}

func (p *tsplState) barcode(fields []string) {
	if len(fields) < 9 {
		return
	}
	data := joinFrom(fields, 8)
	if data == "" {
		return
	}
	sym, known := tsplBarcodeType(fields[2])
	if !known {
		p.b.warn(fmt.Sprintf("unsupported TSPL barcode type %s, using code128", strings.TrimSpace(fields[2])))
	}

	el := label.Element{
		Type:     label.ElementBarcode,
		X:        dotsToMM(p.refX + toFloat(fields[0])),
		Y:        dotsToMM(p.refY + toFloat(fields[1])),
		Rotation: toFloat(fields[5]),
		Barcode: &label.Barcode{
			Symbology: sym,
			Data:      data,
			ShowText:  toFloat(fields[4]) != 0,
		},
	}
	if !is2DSymbology(sym) {
		if h := toFloat(fields[3]); h > 0 {
			el.H = dotsToMM(h)
		}
	}
	p.b.add(el)
}

func (p *tsplState) qrcode(fields []string) {
	if len(fields) < 7 {
		return
	}
	data := joinFrom(fields, 6)
	if data == "" {
		return
	}
	p.b.add(label.Element{
		Type:     label.ElementBarcode,
		X:        dotsToMM(p.refX + toFloat(fields[0])),
		Y:        dotsToMM(p.refY + toFloat(fields[1])),
		Rotation: toFloat(fields[5]),
		Barcode: &label.Barcode{
			Symbology: "qr",
			Data:      data,
		},
	})
}

func (p *tsplState) bar(fields []string) {
	if len(fields) < 4 {
		return
	}
	p.b.add(label.Element{
		Type:  label.ElementRect,
		X:     dotsToMM(p.refX + toFloat(fields[0])),
		Y:     dotsToMM(p.refY + toFloat(fields[1])),
		W:     dotsToMM(toFloat(fields[2])),
		H:     dotsToMM(toFloat(fields[3])),
		Shape: "rect",
		Style: label.Style{
			Fill:   "#000000",
			Stroke: "#000000",
		},
	})
}

func (p *tsplState) box(fields []string) {
	if len(fields) < 4 {
		return
	}
	x1 := toFloat(fields[0]) + p.refX
	y1 := toFloat(fields[1]) + p.refY
	x2 := toFloat(fields[2]) + p.refX
	y2 := toFloat(fields[3]) + p.refY
	x := math.Min(x1, x2)
	y := math.Min(y1, y2)
	w := math.Abs(x2 - x1)
	h := math.Abs(y2 - y1)

	thickness := 0.0
	if len(fields) > 4 {
		thickness = toFloat(fields[4])
	}
	stroke := 0.3
	if thickness > 0 {
		stroke = dotsToMM(thickness)
	}

	p.b.add(label.Element{
		Type:  label.ElementRect,
		X:     dotsToMM(x),
		Y:     dotsToMM(y),
		W:     dotsToMM(w),
		H:     dotsToMM(h),
		Shape: "rect",
		Style: label.Style{
			Stroke:        "#000000",
			StrokeWidthMM: stroke,
		},
	})
}

func splitCommandLine(line string) (string, string) {
	i := strings.IndexAny(line, " \t")
	if i < 0 {
		return line, ""
	}
	return line[:i], strings.TrimSpace(line[i+1:])
}

// splitCSV tokenises TSPL arguments. It understands double-quoted strings and
// doubled quotes inside them, so data such as "Hello, world" stays intact.
func splitCSV(s string) []string {
	out := make([]string, 0, 8)
	var cur strings.Builder
	inQuote := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					cur.WriteByte('"')
					i++
				} else {
					inQuote = false
				}
				continue
			}
			cur.WriteByte(c)
			continue
		}

		switch c {
		case '"':
			inQuote = true
		case ',':
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	out = append(out, strings.TrimSpace(cur.String()))
	return out
}

func parseTSPLSize(s string) float64 {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "mm"):
		s = strings.TrimSpace(strings.TrimSuffix(s, "mm"))
	case strings.HasSuffix(s, "inch"):
		s = strings.TrimSpace(strings.TrimSuffix(s, "inch"))
		mult = 25.4
	case strings.HasSuffix(s, "in"):
		s = strings.TrimSpace(strings.TrimSuffix(s, "in"))
		mult = 25.4
	case strings.HasSuffix(s, "\""):
		s = strings.TrimSpace(strings.TrimSuffix(s, "\""))
		mult = 25.4
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v * mult
}

func tsplFontPt(font string, xMult, yMult float64) float64 {
	mult := math.Max(1, math.Max(xMult, yMult))
	base := 10.0
	if n, err := strconv.Atoi(strings.TrimSpace(font)); err == nil {
		switch n {
		case 0:
			base = 8
		case 1:
			base = 10
		case 2:
			base = 12
		case 3:
			base = 14
		case 4:
			base = 18
		case 5:
			base = 24
		default:
			base = 12
		}
	}
	return clampPt(base * mult)
}

func tsplBarcodeType(t string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "128", "128M", "CODE128":
		return "code128", true
	case "39", "CODE39":
		return "code39", true
	case "13", "EAN13", "EAN-13":
		return "ean13", true
	case "8", "EAN8", "EAN-8":
		return "ean8", true
	case "UPC", "UPCA", "UPC-A":
		return "upca", true
	case "QR", "QRCODE":
		return "qr", true
	case "DM", "DATAMATRIX", "DATA MATRIX":
		return "datamatrix", true
	case "93", "CODE93":
		return "code93", true
	case "ITF", "I2OF5", "INTERLEAVED2OF5":
		return "itf", true
	case "CODABAR":
		return "codabar", true
	default:
		return "code128", false
	}
}
