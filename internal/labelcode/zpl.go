package labelcode

import (
	"fmt"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
)

// zplCommand is one caret or tilde command from a ZPL stream. The body starts
// immediately after the prefix and runs until the next ^ or ~.
type zplCommand struct {
	prefix byte
	body   string
}

type zplState struct {
	b *builder

	homeX float64
	homeY float64

	originX float64
	originY float64

	fontPt   float64
	textRot  float64
	blockW   float64 // dots
	blockN   int
	blockRes string

	barcodeSym   string
	barcodeH     float64 // dots
	barcodeText  bool
	barcodeRot   float64
	moduleWidth  int
	moduleHeight float64
	hexField     bool
	hexChar      byte
}

func parseZPL(code string) (*label.Template, []string) {
	b := newBuilder()
	p := &zplState{b: b, hexChar: '\\', blockRes: "left"}
	for _, cmd := range splitZPLCommands(code) {
		p.handle(cmd)
	}
	p.resetField()
	return b.tpl, b.warnings
}

func splitZPLCommands(code string) []zplCommand {
	out := make([]zplCommand, 0, 32)
	for i := 0; i < len(code); {
		if code[i] != '^' && code[i] != '~' {
			i++
			continue
		}
		prefix := code[i]
		i++
		start := i
		for i < len(code) && code[i] != '^' && code[i] != '~' {
			i++
		}
		out = append(out, zplCommand{prefix: prefix, body: code[start:i]})
	}
	return out
}

func (p *zplState) handle(cmd zplCommand) {
	if cmd.prefix == '~' {
		name := strings.ToUpper(commandPrefix(cmd.body, 2))
		p.b.warn(fmt.Sprintf("unsupported ZPL command ~%s", name))
		return
	}

	body := cmd.body
	if body == "" {
		return
	}

	switch body[0] {
	case 'A':
		p.handleFont(body[1:])
	case 'B':
		p.handleBarcode(body)
	case 'C':
		p.handleControl(body)
	case 'F':
		p.handleField(body)
	case 'G':
		p.handleGraphics(body)
	case 'L':
		p.handleLabel(body)
	case 'P':
		p.handlePrint(body)
	case 'X':
		p.handleEnvelope(body)
	default:
		name := zplName(body)
		if benignZPL[name] {
			return
		}
		p.b.warn(fmt.Sprintf("unsupported ZPL command %s", name))
	}
}

func (p *zplState) handleFont(params string) {
	fields := strings.Split(params, ",")
	if len(fields) == 0 || strings.TrimSpace(fields[0]) == "" {
		return
	}

	head := strings.TrimSpace(fields[0])
	p.textRot = 0
	if len(head) > 1 {
		p.textRot = zplOrientation(head[1:])
	}

	height := 0.0
	if len(fields) > 1 {
		height = toFloat(fields[1])
	}
	if height > 0 {
		p.fontPt = clampPt(dotsToPt(height))
	} else {
		p.fontPt = 10
	}
}

func (p *zplState) handleField(body string) {
	name := twoLetter(body)
	params := ""
	if len(body) > 2 {
		params = body[2:]
	}

	switch name {
	case "FO", "FT":
		p.setOrigin(params)
	case "FD", "FV":
		p.fieldData(params)
	case "FS":
		p.resetField()
	case "FB":
		p.setBlock(params)
	case "FH":
		p.setHex(params)
	case "FR":
		// Reverse video is not represented in the label model yet.
	case "FX":
		// Comment, intentionally skipped.
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command ^%s", name))
	}
}

func (p *zplState) setOrigin(params string) {
	fields := strings.Split(params, ",")
	x := 0.0
	y := 0.0
	if len(fields) > 0 {
		x = toFloat(fields[0])
	}
	if len(fields) > 1 {
		y = toFloat(fields[1])
	}
	p.originX = p.homeX + x
	p.originY = p.homeY + y
}

func (p *zplState) setBlock(params string) {
	fields := strings.Split(params, ",")
	if len(fields) > 0 {
		p.blockW = toFloat(fields[0])
	}
	if len(fields) > 1 {
		p.blockN = int(toFloat(fields[1]))
	}
	if len(fields) > 3 {
		p.blockRes = zplAlign(fields[3])
	}
}

func (p *zplState) setHex(params string) {
	p.hexField = true
	rest := strings.TrimLeft(params, " \t")
	if rest != "" && rest[0] != '\r' && rest[0] != '\n' {
		p.hexChar = rest[0]
	}
}

func (p *zplState) fieldData(raw string) {
	data := strings.TrimRight(raw, "\r\n")
	if p.hexField {
		data = decodeZPLHex(data, p.hexChar)
	}

	if p.barcodeSym != "" {
		sym := p.barcodeSym
		height := p.barcodeH
		showText := p.barcodeText
		rotation := p.barcodeRot
		p.resetField()
		if data == "" {
			return
		}
		el := label.Element{
			Type:     label.ElementBarcode,
			X:        dotsToMM(p.originX),
			Y:        dotsToMM(p.originY),
			Rotation: rotation,
			Barcode: &label.Barcode{
				Symbology: sym,
				Data:      zplBarcodeData(sym, data),
				ShowText:  showText,
			},
		}
		if height > 0 {
			el.H = dotsToMM(height)
		}
		if p.moduleWidth > 0 && !is2DSymbology(sym) {
			el.Barcode.QuietZoneMM = dotsToMM(float64(p.moduleWidth * 10))
		}
		p.b.add(el)
		return
	}

	if data == "" {
		p.resetField()
		return
	}

	pt := p.fontPt
	if pt <= 0 {
		pt = 10
	}
	el := label.Element{
		Type:     label.ElementText,
		X:        dotsToMM(p.originX),
		Y:        dotsToMM(p.originY),
		Rotation: p.textRot,
		Text:     data,
		Style: label.Style{
			FontFamily: "Noto Sans",
			FontSizePt: pt,
			Color:      "#000000",
			Align:      "left",
		},
	}
	if p.blockW > 0 {
		el.W = dotsToMM(p.blockW)
		if p.blockRes != "" {
			el.Style.Align = p.blockRes
		}
	}
	if p.blockN > 1 {
		el.H = defaultTextHeightMM(pt) * float64(p.blockN)
	}
	p.b.add(el)
	p.resetField()
}

func (p *zplState) resetField() {
	p.barcodeSym = ""
	p.barcodeH = 0
	p.barcodeText = false
	p.barcodeRot = 0
	p.blockW = 0
	p.blockN = 0
	p.blockRes = "left"
}

func (p *zplState) handleBarcode(body string) {
	if strings.HasPrefix(body, "BY") {
		fields := strings.Split(strings.TrimPrefix(body, "BY"), ",")
		if len(fields) > 0 {
			p.moduleWidth = toInt(fields[0])
		}
		if len(fields) > 2 {
			p.moduleHeight = toFloat(fields[2])
		}
		return
	}

	name := ""
	params := ""
	switch {
	case strings.HasPrefix(body, "BXN"):
		name = "BXN"
		params = body[3:]
	case len(body) >= 2:
		name = body[:2]
		params = body[2:]
	default:
		return
	}

	fields := strings.Split(params, ",")
	switch name {
	case "BC":
		p.setBarcode("code128", fields, 1, 2)
	case "B3":
		p.setBarcode("code39", fields, 2, 3)
	case "BQ":
		p.setBarcode("qr", fields, -1, -1)
	case "BX", "BXN":
		p.setBarcode("datamatrix", fields, 1, -1)
	case "BO":
		p.setBarcode("aztec", fields, -1, -1)
	case "BE":
		p.setBarcode("ean13", fields, 1, 2)
	case "B8":
		p.setBarcode("ean8", fields, 1, 2)
	case "B2":
		p.setBarcode("itf", fields, 1, 2)
	case "BU":
		p.setBarcode("upca", fields, 1, 2)
	case "B7", "BF":
		p.setBarcode("pdf417", fields, 1, -1)
	case "BK", "BA":
		p.setBarcode("code93", fields, 2, 3)
	case "BB":
		p.setBarcode("codabar", fields, 2, 3)
	case "BD":
		p.b.warn("unsupported ZPL barcode ^BD (MaxiCode), using QR")
		p.setBarcode("qr", fields, -1, -1)
	case "B1":
		p.b.warn("unsupported ZPL barcode ^B1 (Code 11), using Code 128")
		p.setBarcode("code128", fields, 1, 2)
	case "B4", "B5", "BR", "BS", "BT", "BZ":
		p.b.warn(fmt.Sprintf("unsupported ZPL barcode ^%s, using Code 128", name))
		p.setBarcode("code128", fields, 1, 2)
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL barcode ^%s, using code128", name))
		p.setBarcode("code128", fields, 1, 2)
	}
}

func (p *zplState) setBarcode(sym string, fields []string, heightIdx, showIdx int) {
	p.barcodeSym = sym
	p.barcodeH = 0
	if heightIdx >= 0 {
		if h := toFloat(zplField(fields, heightIdx)); h > 0 {
			p.barcodeH = h
		}
	}
	if p.barcodeH <= 0 && p.moduleHeight > 0 && !is2DSymbology(sym) {
		p.barcodeH = p.moduleHeight
	}
	// ZPL prints human-readable text by default for 1D symbols.
	p.barcodeText = !is2DSymbology(sym)
	if showIdx >= 0 {
		switch strings.ToUpper(zplField(fields, showIdx)) {
		case "Y", "1", "B":
			p.barcodeText = true
		case "N", "0":
			p.barcodeText = false
		}
	}
	p.barcodeRot = zplOrientation(zplField(fields, 0))
}

func (p *zplState) handleGraphics(body string) {
	switch {
	case strings.HasPrefix(body, "GB"):
		p.graphicBox(body[2:])
	case strings.HasPrefix(body, "GF"):
		name := "^GF"
		if len(body) > 2 {
			name += string(body[2])
		}
		p.b.warn(fmt.Sprintf("unsupported ZPL command %s", name))
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command %s", zplName(body)))
	}
}

func (p *zplState) graphicBox(params string) {
	fields := strings.Split(params, ",")
	w := 0.0
	h := 0.0
	thickness := 0.0
	if len(fields) > 0 {
		w = toFloat(fields[0])
	}
	if len(fields) > 1 {
		h = toFloat(fields[1])
	}
	if len(fields) > 2 {
		thickness = toFloat(fields[2])
	}
	stroke := 0.3
	if thickness > 0 {
		stroke = dotsToMM(thickness)
	}
	p.b.add(label.Element{
		Type:  label.ElementRect,
		X:     dotsToMM(p.originX),
		Y:     dotsToMM(p.originY),
		W:     dotsToMM(w),
		H:     dotsToMM(h),
		Shape: "rect",
		Style: label.Style{
			Stroke:        "#000000",
			StrokeWidthMM: stroke,
		},
	})
}

func (p *zplState) handleControl(body string) {
	name := twoLetter(body)
	switch name {
	case "CI":
		// ^CI28 selects UTF-8. Go strings are already UTF-8 and ^FH hex
		// escapes are decoded into bytes, so no extra conversion is needed.
		return
	case "CF":
		// ^CF font,height,width sets the default font for subsequent fields.
		fields := strings.Split(body[2:], ",")
		if len(fields) > 1 {
			if h := toFloat(fields[1]); h > 0 {
				p.fontPt = clampPt(dotsToPt(h))
			}
		}
		return
	case "CW", "CV", "CO":
		// Font alias / configuration commands do not affect the design here.
		return
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command ^%s", name))
	}
}

func (p *zplState) handleLabel(body string) {
	name := twoLetter(body)
	params := ""
	if len(body) > 2 {
		params = body[2:]
	}
	switch name {
	case "LL":
		if h := toFloat(strings.Split(params, ",")[0]); h > 0 {
			p.b.tpl.Size.HeightMM = dotsToMM(h)
		}
	case "LH":
		fields := strings.Split(params, ",")
		if len(fields) > 0 {
			p.homeX = toFloat(fields[0])
		}
		if len(fields) > 1 {
			p.homeY = toFloat(fields[1])
		}
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command ^%s", name))
	}
}

func (p *zplState) handlePrint(body string) {
	name := twoLetter(body)
	params := ""
	if len(body) > 2 {
		params = body[2:]
	}
	switch name {
	case "PW":
		if w := toFloat(strings.Split(params, ",")[0]); w > 0 {
			p.b.tpl.Size.WidthMM = dotsToMM(w)
		}
	case "PR", "PQ":
		// Print speed / quantity do not affect the design.
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command ^%s", name))
	}
}

func (p *zplState) handleEnvelope(body string) {
	switch twoLetter(body) {
	case "XA", "XZ":
		// Label start / end markers.
	default:
		p.b.warn(fmt.Sprintf("unsupported ZPL command ^%s", twoLetter(body)))
	}
}

var benignZPL = map[string]bool{
	"^MM": true, "^MT": true, "^MD": true, "^MN": true, "^MU": true,
	"^JM": true, "^JUS": true, "^JS": true, "^JZ": true, "^JB": true,
	"^JC": true, "^JD": true, "^JF": true, "^JI": true, "^JJ": true,
	"^JK": true, "^JL": true, "^JN": true, "^JP": true, "^JQ": true,
	"^JR": true, "^JT": true, "^JV": true, "^JW": true, "^JX": true,
	"^JY": true, "^LS": true, "^LT": true, "^LR": true, "^SZ": true,
	"^FW": true, "^PM": true, "^PO": true, "^PF": true, "^PH": true,
	"^PP": true, "^SO": true, "^ST": true, "^SN": true, "^SP": true,
	"^SL": true, "^SQ": true, "^TR": true, "^WD": true, "^HV": true,
	"^CV": true, "^CW": true, "^CO": true, "^DF": true, "^XF": true,
	"^IM": true, "^IS": true, "^ID": true, "^IL": true,
}

func zplField(fields []string, i int) string {
	if i < 0 || i >= len(fields) {
		return ""
	}
	return strings.TrimSpace(fields[i])
}

func zplAlign(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return "left"
	}
	switch s[0] {
	case 'C':
		return "center"
	case 'R':
		return "right"
	default:
		return "left"
	}
}

func zplOrientation(s string) float64 {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	switch s[0] {
	case 'R':
		return 90
	case 'I':
		return 180
	case 'B':
		return 270
	default:
		return 0
	}
}

func zplBarcodeData(sym, data string) string {
	if sym != "qr" || len(data) < 3 || data[2] != ',' {
		return data
	}
	switch strings.ToUpper(data[:2]) {
	case "QA", "LA", "MA", "HA":
		return data[3:]
	}
	return data
}

func decodeZPLHex(s string, esc byte) string {
	if esc == 0 {
		esc = '\\'
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == esc && i+2 < len(s) {
			hi, okHi := hexDigit(s[i+1])
			lo, okLo := hexDigit(s[i+2])
			if okHi && okLo {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func twoLetter(body string) string {
	if len(body) < 2 {
		return body
	}
	return body[:2]
}

func commandPrefix(body string, n int) string {
	if len(body) < n {
		return body
	}
	return body[:n]
}

func zplName(body string) string {
	switch {
	case strings.HasPrefix(body, "GF") && len(body) > 2:
		return "^GF" + string(body[2])
	case strings.HasPrefix(body, "BXN"):
		return "^BXN"
	default:
		return "^" + twoLetter(body)
	}
}
