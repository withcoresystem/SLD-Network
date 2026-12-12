// Package labelcode parses common printer control languages (ZPL, EPL and
// TSPL) into the label template model used by the editor and renderer.
//
// The parsers intentionally support a practical subset of each language. Any
// command or feature that cannot be represented is skipped and reported as a
// human-readable warning instead of failing the whole import.
package labelcode

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
)

const (
	// DefaultDPI is the resolution used for all dot-to-millimetre conversions.
	DefaultDPI = 203

	defaultWidthMM         = 100.0
	defaultHeightMM        = 150.0
	defaultTextWidthMM     = 40.0
	defaultBarcodeWidthMM  = 40.0
	defaultBarcodeHeightMM = 15.0
	defaultQRSizeMM        = 20.0
)

// Parse converts printer code in format ("auto", "zpl", "epl" or "tspl") into
// a label template. An empty format means "auto".
//
// It returns warnings for unsupported or skipped commands. An error is only
// returned for input that cannot be used at all (for example empty code or an
// unknown format).
func Parse(format, code string) (*label.Template, []string, error) {
	if strings.TrimSpace(code) == "" {
		return nil, nil, errors.New("labelcode: empty printer code")
	}

	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" || f == "auto" {
		f = Detect(code)
	}

	var (
		tpl      *label.Template
		warnings []string
	)
	switch f {
	case "zpl":
		tpl, warnings = parseZPL(code)
	case "epl":
		tpl, warnings = parseEPL(code)
	case "tspl":
		tpl, warnings = parseTSPL(code)
	default:
		return nil, nil, fmt.Errorf("labelcode: unsupported format %q", format)
	}
	if tpl == nil {
		return nil, nil, fmt.Errorf("labelcode: could not parse %s input", strings.ToUpper(f))
	}

	finalize(tpl)
	return tpl, warnings, nil
}

// ParseBest tries ZPL, EPL and TSPL and returns the result with the most
// useful objects. It is used for auto-detection and as a fallback when a
// selected parser produces no objects (common with mixed/unknown samples).
func ParseBest(code string) (*label.Template, []string, string, error) {
	if strings.TrimSpace(code) == "" {
		return nil, nil, "", errors.New("labelcode: empty printer code")
	}
	detected := Detect(code)
	type candidate struct {
		format   string
		tpl      *label.Template
		warnings []string
		score    int
	}
	var best *candidate
	for _, format := range []string{"zpl", "epl", "tspl"} {
		var (
			tpl      *label.Template
			warnings []string
		)
		switch format {
		case "zpl":
			tpl, warnings = parseZPL(code)
		case "epl":
			tpl, warnings = parseEPL(code)
		case "tspl":
			tpl, warnings = parseTSPL(code)
		}
		if tpl == nil {
			continue
		}
		score := len(tpl.Elements) * 100
		for _, el := range tpl.Elements {
			if el.Text != "" || el.Barcode != nil {
				score += 10
			}
		}
		if format == detected {
			score++
		}
		if best == nil || score > best.score {
			best = &candidate{format: format, tpl: tpl, warnings: warnings, score: score}
		}
	}
	if best == nil {
		return nil, nil, "", fmt.Errorf("labelcode: could not parse printer code")
	}
	finalize(best.tpl)
	if len(best.tpl.Elements) == 0 {
		best.warnings = append(best.warnings, "no supported label objects found; imported a blank canvas")
	}
	return best.tpl, best.warnings, best.format, nil
}

// Detect guesses the printer language used by code. It always returns one of
// "zpl", "epl" or "tspl"; unrecognised input defaults to ZPL.
func Detect(code string) string {
	upper := strings.ToUpper(code)

	// ZPL is by far the easiest to spot because of its caret commands.
	if strings.Contains(upper, "^") {
		for _, marker := range []string{
			"^XA", "^XZ", "^FO", "^FD", "^FS", "^GB", "^BC", "^BY",
			"^PW", "^LL", "^LH", "^A",
		} {
			if strings.Contains(upper, marker) {
				return "zpl"
			}
		}
	}

	// These TSPL commands are distinctive enough to win immediately.
	for _, marker := range []string{
		"SIZE ", "TEXT ", "BARCODE ", "QRCODE ", "BOX ", "DIRECTION ",
		"REFERENCE ", "CLS",
	} {
		if strings.Contains(upper, marker) {
			return "tspl"
		}
	}

	// EPL is line oriented. Score the commands that are characteristic of it.
	score := 0
	for _, raw := range splitLines(code) {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		u := strings.ToUpper(line)
		switch {
		case u == "N":
			score += 2
		case len(line) > 1 && line[0] == 'q' && isDigit(line[1]):
			score += 3
		case len(u) > 1 && u[0] == 'Q' && isDigit(u[1]):
			score += 3
		case len(u) > 1 && (u[0] == 'A' || u[0] == 'B') && (isDigit(u[1]) || u[1] == '-'):
			score += 2
		case strings.HasPrefix(u, "LO") || strings.HasPrefix(u, "LW"):
			score++
		case u == "P" || strings.HasPrefix(u, "P1"):
			score++
		}
	}
	if score > 0 {
		return "epl"
	}
	return "zpl"
}

// builder accumulates elements and warnings while a parser runs. IDs use a
// single running sequence so they are unique across element types.
type builder struct {
	tpl      *label.Template
	warnings []string
	warned   map[string]bool
	seq      int
}

func newBuilder() *builder {
	return &builder{
		tpl: &label.Template{
			SchemaVersion: 1,
			Version:       1,
			Size:          label.Size{WidthMM: defaultWidthMM, HeightMM: defaultHeightMM},
			DPI:           DefaultDPI,
			Layout: &label.Layout{
				Media:       "label",
				Orientation: "portrait",
				Columns:     1,
				Rows:        1,
			},
			Elements: []label.Element{},
		},
		warnings: []string{},
		warned:   map[string]bool{},
	}
}

func (b *builder) warn(msg string) {
	if b.warned[msg] {
		return
	}
	b.warned[msg] = true
	b.warnings = append(b.warnings, msg)
}

func (b *builder) add(el label.Element) {
	b.normalize(&el)
	b.seq++
	el.ID = fmt.Sprintf("%s_%d", el.Type, b.seq)
	el.Z = len(b.tpl.Elements)
	b.tpl.Elements = append(b.tpl.Elements, el)
}

func (b *builder) normalize(el *label.Element) {
	if el.Type == "" {
		el.Type = label.ElementText
	}
	if el.X < 0 {
		el.X = 0
	}
	if el.Y < 0 {
		el.Y = 0
	}

	switch el.Type {
	case label.ElementText:
		if el.Style.FontSizePt <= 0 {
			el.Style.FontSizePt = 10
		}
		el.Style.FontSizePt = clampPt(el.Style.FontSizePt)
		if el.Style.FontFamily == "" {
			el.Style.FontFamily = "Noto Sans"
		}
		if el.Style.Color == "" {
			el.Style.Color = "#000000"
		}
		if el.Style.Align == "" {
			el.Style.Align = "left"
		}
		if el.W <= 0 {
			el.W = defaultTextWidthMM
		}
		if el.H <= 0 {
			el.H = defaultTextHeightMM(el.Style.FontSizePt)
		}

	case label.ElementBarcode:
		if el.Barcode == nil {
			el.Barcode = &label.Barcode{}
		}
		if strings.TrimSpace(el.Barcode.Symbology) == "" {
			el.Barcode.Symbology = "code128"
		}
		el.Barcode.Symbology = strings.ToLower(strings.TrimSpace(el.Barcode.Symbology))
		if el.Style.Color == "" {
			el.Style.Color = "#000000"
		}
		if is2DSymbology(el.Barcode.Symbology) {
			if el.W <= 0 {
				el.W = defaultQRSizeMM
			}
			if el.H <= 0 {
				el.H = defaultQRSizeMM
			}
		} else {
			if el.W <= 0 {
				el.W = defaultBarcodeWidthMM
			}
			if el.H <= 0 {
				el.H = defaultBarcodeHeightMM
			}
		}

	case label.ElementRect:
		if el.Shape == "" {
			el.Shape = "rect"
		}
		if el.Style.Stroke == "" && el.Style.Fill == "" {
			el.Style.Stroke = "#000000"
		}
		if el.W <= 0 {
			el.W = 0.1
		}
		if el.H <= 0 {
			el.H = 0.1
		}

	default:
		if el.W <= 0 {
			el.W = 0.1
		}
		if el.H <= 0 {
			el.H = 0.1
		}
	}

	if el.W < 0.1 {
		el.W = 0.1
	}
	if el.H < 0.1 {
		el.H = 0.1
	}
}

func finalize(t *label.Template) {
	if t.SchemaVersion == 0 {
		t.SchemaVersion = 1
	}
	if t.DPI == 0 {
		t.DPI = DefaultDPI
	}
	if t.Size.WidthMM <= 0 {
		t.Size.WidthMM = defaultWidthMM
	}
	if t.Size.HeightMM <= 0 {
		t.Size.HeightMM = defaultHeightMM
	}
	label.EnsureLayout(t)
	if t.Elements == nil {
		t.Elements = []label.Element{}
	}
}

func dotsToMM(dots float64) float64 {
	return dots * 25.4 / DefaultDPI
}

func dotsToPt(dots float64) float64 {
	return dots * 72.0 / DefaultDPI
}

func clampPt(pt float64) float64 {
	if pt < 4 {
		return 4
	}
	return pt
}

func defaultTextHeightMM(pt float64) float64 {
	// Line height plus a little padding so glyphs are not clipped.
	return math.Max(2, pt*25.4/72*1.2+0.5)
}

func is2DSymbology(sym string) bool {
	switch strings.ToLower(strings.TrimSpace(sym)) {
	case "qr", "datamatrix", "aztec", "pdf417":
		return true
	}
	return false
}

func toFloat(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func toInt(s string) int {
	return int(math.Round(toFloat(strings.TrimSpace(strings.Split(s, ",")[0]))))
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func splitLines(code string) []string {
	return strings.FieldsFunc(code, func(r rune) bool {
		return r == '\n' || r == '\r'
	})
}

// splitN splits s on commas into at most n fields. The final field keeps any
// remaining commas, which is what data fields need.
func splitN(s string, n int) []string {
	out := make([]string, 0, n)
	for len(out) < n-1 {
		i := strings.IndexByte(s, ',')
		if i < 0 {
			break
		}
		out = append(out, strings.TrimSpace(s[:i]))
		s = s[i+1:]
	}
	out = append(out, strings.TrimSpace(s))
	return out
}

func joinFrom(fields []string, idx int) string {
	if idx < 0 || idx >= len(fields) {
		return ""
	}
	if idx == len(fields)-1 {
		return fields[idx]
	}
	return strings.Join(fields[idx:], ",")
}
