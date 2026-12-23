package render

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/aztec"
	"github.com/boombuler/barcode/codabar"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/code93"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/pdf417"
	"github.com/boombuler/barcode/qr"
	"github.com/boombuler/barcode/twooffive"
	"github.com/fogleman/gg"
	"github.com/withcoresystem/sld-network/internal/label"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/text/unicode/norm"
)

//go:embed assets/fonts/NotoSans-Regular.ttf assets/fonts/NotoSans-Bold.ttf assets/fonts/NotoSans-Italic.ttf assets/fonts/NotoSans-BoldItalic.ttf assets/fonts/NotoSansKR-Regular.otf assets/fonts/NotoSansKR-Bold.otf assets/fonts/LiberationSans-Regular.ttf assets/fonts/LiberationSans-Bold.ttf assets/fonts/LiberationSans-Italic.ttf assets/fonts/LiberationSans-BoldItalic.ttf assets/fonts/OpenMonoNerd-Regular.ttf assets/fonts/OpenMonoNerd-Bold.ttf assets/fonts/OpenMonoNerd-Italic.ttf assets/fonts/OpenMonoNerd-BoldItalic.ttf
var fontFS embed.FS

// Options controls rendering.
type Options struct {
	DPI         int
	Background  string
	Transparent bool
}

// Result is a rendered label bitmap.
type Result struct {
	PNG      []byte `json:"png"`
	WidthPx  int    `json:"widthPx"`
	HeightPx int    `json:"heightPx"`
	DPI      int    `json:"dpi"`
}

var (
	fontOnce                sync.Once
	regularTTF              *opentype.Font
	boldTTF                 *opentype.Font
	italicTTF               *opentype.Font
	boldItalicTTF           *opentype.Font
	cjkRegularTTF           *opentype.Font
	cjkBoldTTF              *opentype.Font
	liberationRegularTTF    *opentype.Font
	liberationBoldTTF       *opentype.Font
	liberationItalicTTF     *opentype.Font
	liberationBoldItalicTTF *opentype.Font
	openMonoRegularTTF      *opentype.Font
	openMonoBoldTTF         *opentype.Font
	openMonoItalicTTF       *opentype.Font
	openMonoBoldItalicTTF   *opentype.Font
	fontErr                 error

	faceMu    sync.Mutex
	faceCache = map[string]font.Face{}
	faceOrder []string
)

const faceCacheMax = 32

func loadFonts() error {
	fontOnce.Do(func() {
		regularTTF, fontErr = parseFont("assets/fonts/NotoSans-Regular.ttf")
		if fontErr != nil {
			return
		}
		boldTTF, fontErr = parseFont("assets/fonts/NotoSans-Bold.ttf")
		if fontErr != nil {
			return
		}
		italicTTF, fontErr = parseFont("assets/fonts/NotoSans-Italic.ttf")
		if fontErr != nil {
			return
		}
		boldItalicTTF, fontErr = parseFont("assets/fonts/NotoSans-BoldItalic.ttf")
		if fontErr != nil {
			return
		}
		cjkRegularTTF, fontErr = parseFont("assets/fonts/NotoSansKR-Regular.otf")
		if fontErr != nil {
			return
		}
		cjkBoldTTF, fontErr = parseFont("assets/fonts/NotoSansKR-Bold.otf")
		if fontErr != nil {
			return
		}
		liberationRegularTTF, fontErr = parseFont("assets/fonts/LiberationSans-Regular.ttf")
		if fontErr != nil {
			return
		}
		liberationBoldTTF, fontErr = parseFont("assets/fonts/LiberationSans-Bold.ttf")
		if fontErr != nil {
			return
		}
		liberationItalicTTF, fontErr = parseFont("assets/fonts/LiberationSans-Italic.ttf")
		if fontErr != nil {
			return
		}
		liberationBoldItalicTTF, fontErr = parseFont("assets/fonts/LiberationSans-BoldItalic.ttf")
		if fontErr != nil {
			return
		}
		openMonoRegularTTF, fontErr = parseFont("assets/fonts/OpenMonoNerd-Regular.ttf")
		if fontErr != nil {
			return
		}
		openMonoBoldTTF, fontErr = parseFont("assets/fonts/OpenMonoNerd-Bold.ttf")
		if fontErr != nil {
			return
		}
		openMonoItalicTTF, fontErr = parseFont("assets/fonts/OpenMonoNerd-Italic.ttf")
		if fontErr != nil {
			return
		}
		openMonoBoldItalicTTF, fontErr = parseFont("assets/fonts/OpenMonoNerd-BoldItalic.ttf")
	})
	return fontErr
}

func parseFont(path string) (*opentype.Font, error) {
	data, err := fontFS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return opentype.Parse(data)
}

func bundledFont(family string, bold, italic bool) (*opentype.Font, bool) {
	selectStyle := func(reg, b, it, bi *opentype.Font) *opentype.Font {
		switch {
		case bold && italic && bi != nil:
			return bi
		case bold && b != nil:
			return b
		case italic && it != nil:
			return it
		default:
			return reg
		}
	}
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "liberation sans", "arial":
		return selectStyle(liberationRegularTTF, liberationBoldTTF, liberationItalicTTF, liberationBoldItalicTTF), true
	case "openmono nerd":
		return selectStyle(openMonoRegularTTF, openMonoBoldTTF, openMonoItalicTTF, openMonoBoldItalicTTF), true
	case "noto sans", "inter", "":
		return selectStyle(regularTTF, boldTTF, italicTTF, boldItalicTTF), true
	}
	return nil, false
}

func fontFace(family string, bold, italic bool, sizePx float64) (font.Face, error) {
	family = strings.TrimSpace(family)
	if err := loadFonts(); err != nil {
		return nil, err
	}
	var fnt *opentype.Font
	cacheKey := fmt.Sprintf("%t:%t:%.1f", bold, italic, sizePx)
	if f, ok := bundledFont(family, bold, italic); ok {
		fnt = f
		cacheKey = fmt.Sprintf("emb:%s:%t:%t:%.1f", strings.ToLower(family), bold, italic, sizePx)
	}
	if fnt == nil && family != "" && !strings.EqualFold(family, "Noto Sans") {
		if path := systemFontFile(family, bold, italic); path != "" {
			if parsed, err := loadSystemFont(path); err == nil {
				fnt = parsed
				cacheKey = fmt.Sprintf("sys:%s:%t:%t:%.1f", path, bold, italic, sizePx)
			}
		}
	}
	if fnt == nil {
		if strings.EqualFold(family, "Noto Sans KR") {
			if bold && cjkBoldTTF != nil {
				fnt = cjkBoldTTF
			} else {
				fnt = cjkRegularTTF
			}
			cacheKey = fmt.Sprintf("cjk:%t:%.1f", bold, sizePx)
		} else {
			fnt = regularTTF
			if bold && italic {
				fnt = boldItalicTTF
			} else if bold {
				fnt = boldTTF
			} else if italic {
				fnt = italicTTF
			}
		}
	}
	if fnt == nil {
		return nil, fmt.Errorf("font %q is not available", family)
	}
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faceCache[cacheKey]; ok {
		return f, nil
	}
	f, err := opentype.NewFace(fnt, &opentype.FaceOptions{
		Size:    sizePx,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}
	if len(faceOrder) >= faceCacheMax {
		oldest := faceOrder[0]
		faceOrder = faceOrder[1:]
		delete(faceCache, oldest)
	}
	faceCache[cacheKey] = f
	faceOrder = append(faceOrder, cacheKey)
	return f, nil
}

// RenderPNG renders a template to a black/white PNG at its target DPI.
func RenderPNG(t *label.Template, opts Options) (*Result, error) {
	if t == nil {
		return nil, fmt.Errorf("template is nil")
	}
	dpi := t.DPI
	if opts.DPI > 0 {
		dpi = opts.DPI
	}
	if dpi <= 0 {
		dpi = 203
	}
	if t.Size.WidthMM <= 0 || t.Size.HeightMM <= 0 {
		return nil, fmt.Errorf("template size must be positive")
	}

	pxPerMM := float64(dpi) / 25.4
	width := int(math.Round(t.Size.WidthMM * pxPerMM))
	height := int(math.Round(t.Size.HeightMM * pxPerMM))
	if width < 1 || height < 1 {
		return nil, fmt.Errorf("template size is too small")
	}

	dc := gg.NewContext(width, height)
	if !opts.Transparent {
		bg := opts.Background
		if bg == "" {
			bg = "#ffffff"
		}
		if c := parseColor(bg); c != nil {
			dc.SetColor(c)
			dc.Clear()
		} else {
			dc.SetRGB(1, 1, 1)
			dc.Clear()
		}
	}

	ordered := append([]label.Element(nil), t.Elements...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Z < ordered[j].Z })
	hiddenGroups := t.HiddenGroups()

	for i := range ordered {
		el := ordered[i]
		if el.Hidden || hiddenGroups[el.GroupID] {
			continue
		}
		if err := drawElement(dc, el, pxPerMM); err != nil {
			return nil, fmt.Errorf("element %q: %w", el.ID, err)
		}
	}

	var buf bytes.Buffer
	if err := dc.EncodePNG(&buf); err != nil {
		return nil, err
	}
	return &Result{PNG: buf.Bytes(), WidthPx: width, HeightPx: height, DPI: dpi}, nil
}

// RenderElementPNG renders one element on a transparent canvas sized to the
// element bounds. Used by the native printer encoders to raster only the
// elements that cannot be expressed natively.
func RenderElementPNG(el label.Element, dpi int) (*Result, error) {
	if el.W <= 0 || el.H <= 0 {
		return nil, fmt.Errorf("element %q has invalid bounds", el.ID)
	}
	one := el
	one.X = 0
	one.Y = 0
	one.Z = 0
	t := &label.Template{
		Size:     label.Size{WidthMM: el.W, HeightMM: el.H},
		DPI:      dpi,
		Elements: []label.Element{one},
	}
	return RenderPNG(t, Options{DPI: dpi, Transparent: true})
}

func drawElement(dc *gg.Context, el label.Element, pxPerMM float64) error {
	x := el.X * pxPerMM
	y := el.Y * pxPerMM
	w := el.W * pxPerMM
	h := el.H * pxPerMM
	if el.Type == label.ElementLine {
		if w == 0 && h == 0 {
			return nil
		}
	} else if w <= 0 || h <= 0 {
		return nil
	}

	dc.Push()
	defer dc.Pop()
	if el.Rotation != 0 || el.FlipX || el.FlipY {
		cx, cy := x+w/2, y+h/2
		dc.Translate(cx, cy)
		if el.Rotation != 0 {
			dc.Rotate(el.Rotation * math.Pi / 180)
		}
		sx, sy := 1.0, 1.0
		if el.FlipX {
			sx = -1
		}
		if el.FlipY {
			sy = -1
		}
		dc.Scale(sx, sy)
		dc.Translate(-cx, -cy)
	}

	switch el.Type {
	case label.ElementRect:
		if strings.TrimSpace(el.Shape) != "" && strings.ToLower(el.Shape) != "rect" {
			drawShape(dc, el, x, y, w, h, pxPerMM)
		} else {
			drawRect(dc, x, y, w, h, el.Style, pxPerMM)
		}
	case label.ElementEllipse:
		ellipse := el
		if strings.TrimSpace(ellipse.Shape) == "" {
			ellipse.Shape = "ellipse"
		}
		drawShape(dc, ellipse, x, y, w, h, pxPerMM)
	case label.ElementLine:
		drawLineElement(dc, el, x, y, w, h, pxPerMM)
	case label.ElementText, label.ElementRichText:
		if len(el.Runs) > 0 {
			return drawRichText(dc, el, x, y, w, h, pxPerMM)
		}
		return drawText(dc, el, x, y, w, h, pxPerMM)
	case label.ElementBarcode:
		return drawBarcode(dc, el, x, y, w, h, pxPerMM)
	case label.ElementImage:
		return drawImage(dc, el, x, y, w, h)
	case label.ElementTable:
		return drawTable(dc, el, x, y, w, h, pxPerMM)
	default:
		return fmt.Errorf("unsupported element type %q", el.Type)
	}
	return nil
}

func drawRect(dc *gg.Context, x, y, w, h float64, st label.Style, pxPerMM float64) {
	if c := parseColor(st.Fill); c != nil {
		dc.SetColor(c)
		dc.DrawRectangle(x, y, w, h)
		dc.Fill()
	}
	if c := parseColor(st.Stroke); c != nil {
		dc.SetColor(c)
		dc.SetLineWidth(math.Max(1, st.StrokeWidthMM*pxPerMM))
		applyDash(dc, st.LineStyle, pxPerMM)
		dc.DrawRectangle(x, y, w, h)
		dc.Stroke()
	}
}

// inkBounds returns the glyph ink top and bottom relative to the baseline.
// Negative top means above the baseline; positive bottom means below it.
func inkBounds(face font.Face, text string) (top, bottom float64) {
	found := false
	for _, r := range text {
		b, _, ok := face.GlyphBounds(r)
		if !ok {
			continue
		}
		t := float64(b.Min.Y) / 64
		v := float64(b.Max.Y) / 64
		if !found || t < top {
			top = t
		}
		if !found || v > bottom {
			bottom = v
		}
		found = true
	}
	return top, bottom
}

func drawText(dc *gg.Context, el label.Element, x, y, w, h, pxPerMM float64) error {
	sizePt := el.Style.FontSizePt
	if sizePt <= 0 {
		sizePt = 10
	}
	script := el.Style.Subscript || el.Style.Superscript
	if script {
		sizePt *= 0.68
	}
	sizePx := sizePt / 72 * (pxPerMM * 25.4)
	text := norm.NFC.String(el.Text)
	if text == "" {
		return nil
	}
	face, err := fontFaceForText(el.Style.FontFamily, el.Style.Bold, el.Style.Italic, sizePx, text)
	if err != nil {
		return err
	}
	dc.SetFontFace(face)
	c := parseColor(el.Style.Color)
	if c == nil {
		c = color.Black
	}
	dc.SetColor(c)
	lines := dc.WordWrap(text, w)
	lineHeight := dc.FontHeight()
	lineSpacing := 1.2
	if el.Style.LineSpacing > 0 {
		lineSpacing *= el.Style.LineSpacing
	}
	totalH := float64(len(lines))*lineHeight*lineSpacing - (lineSpacing-1)*lineHeight

	// Align the actual glyph ink, not the font line box. This matters for
	// table rows where the cap height and line height differ noticeably.
	inkTop, inkBottom := inkBounds(face, strings.Join(lines, ""))
	lineCount := len(lines)
	inkHeight := float64(lineCount-1)*lineHeight*lineSpacing + (inkBottom - inkTop)
	if inkHeight <= 0 {
		inkHeight = totalH
	}
	var firstBaseline float64
	switch el.Style.VerticalAlign {
	case "middle":
		firstBaseline = y + (h-inkHeight)/2 - inkTop
	case "bottom":
		firstBaseline = y + h - (float64(lineCount-1)*lineHeight*lineSpacing + inkBottom)
	default:
		firstBaseline = y - inkTop
	}
	ty := firstBaseline - lineHeight
	if el.Style.Superscript {
		ty -= sizePx * 0.38
	} else if el.Style.Subscript {
		ty += sizePx * 0.22
	}

	align := gg.AlignLeft
	switch el.Style.Align {
	case "center":
		align = gg.AlignCenter
	case "right":
		align = gg.AlignRight
	}

	highlight := parseColor(el.Style.Highlight)
	for _, line := range lines {
		lineWidth, _ := dc.MeasureString(line)
		startX := x
		if el.Style.Align == "center" {
			startX = x + (w-lineWidth)/2
		} else if el.Style.Align == "right" {
			startX = x + w - lineWidth
		}
		if highlight != nil {
			dc.SetColor(highlight)
			dc.DrawRectangle(startX, ty, lineWidth, lineHeight*lineSpacing)
			dc.Fill()
			dc.SetColor(c)
		}
		dc.DrawStringWrapped(line, x, ty, 0, 0, w, lineSpacing, align)
		if el.Style.Underline {
			dc.SetColor(c)
			dc.SetLineWidth(math.Max(1, sizePx*0.055))
			dc.MoveTo(startX, ty+lineHeight*0.9)
			dc.LineTo(startX+lineWidth, ty+lineHeight*0.9)
			dc.Stroke()
		}
		if el.Style.Strikethrough {
			dc.SetColor(c)
			dc.SetLineWidth(math.Max(1, sizePx*0.055))
			dc.MoveTo(startX, ty+lineHeight*0.55)
			dc.LineTo(startX+lineWidth, ty+lineHeight*0.55)
			dc.Stroke()
		}
		ty += lineHeight * lineSpacing
	}
	return nil
}

func drawBarcode(dc *gg.Context, el label.Element, x, y, w, h, pxPerMM float64) error {
	if el.Barcode == nil {
		return fmt.Errorf("barcode data is missing")
	}
	bc, err := EncodeBarcode(el.Barcode)
	if err != nil {
		return err
	}
	captionH := 0.0
	if el.Barcode.ShowText {
		captionSize := math.Min(3.6*pxPerMM, h*0.22)
		if el.Barcode.TextSizeMM > 0 {
			captionSize = el.Barcode.TextSizeMM * pxPerMM
		}
		captionH = captionSize * 1.35
	}
	availH := h - captionH
	if availH <= 0 {
		return fmt.Errorf("barcode area is too small")
	}

	bounds := bc.Bounds()
	imgW := float64(bounds.Dx())
	imgH := float64(bounds.Dy())

	// A quiet zone is part of the symbol specification: keep it free of bars
	// and human-readable text instead of stretching the bars edge to edge.
	quiet := math.Max(0, el.Barcode.QuietZoneMM) * pxPerMM
	if quiet == 0 && strings.EqualFold(el.Barcode.Symbology, "code93") && imgW > 0 {
		// Code 93 specifies a 10-module quiet zone. Phone scanners such as
		// Cognex are stricter than desktop readers about this.
		const quietModules = 10.0
		quiet = w * quietModules / (imgW + quietModules*2)
	}
	availW := w - quiet*2
	if availW <= 0 {
		return fmt.Errorf("barcode quiet zone is wider than the element")
	}

	var tw, th int
	if isMatrixSymbology(el.Barcode.Symbology) {
		scale := math.Min(availW/imgW, availH/imgH)
		tw = int(math.Max(1, math.Round(imgW*scale)))
		th = int(math.Max(1, math.Round(imgH*scale)))
	} else {
		// 1D, stacked and postal symbols keep their relative vertical
		// module heights when stretched to the element box.
		tw = int(math.Max(1, math.Round(availW)))
		th = int(math.Max(1, math.Round(availH)))
	}
	// Scale with x/image/draw instead of barcode.Scale: the latter rejects
	// downscaling, which breaks small 1D labels at preview DPI.
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	xdraw.NearestNeighbor.Scale(dst, dst.Bounds(), bc, bounds, xdraw.Over, nil)
	barcodeX := x + quiet + (availW-float64(tw))/2
	dc.DrawImage(dst, int(math.Round(barcodeX)), int(math.Round(y+(availH-float64(th))/2)))

	drawGuardBars(dc, el, barcodeX, y, availW, availH, pxPerMM)

	if el.Barcode.ShowText && captionH > 0 {
		sizePx := captionH / 1.35
		face, err := fontFace("", false, false, sizePx)
		if err != nil {
			return err
		}
		dc.SetFontFace(face)
		c := parseColor(el.Style.Color)
		if c == nil {
			c = color.Black
		}
		dc.SetColor(c)
		textY := y + availH + el.Barcode.TextOffsetMM*pxPerMM
		dc.DrawStringWrapped(el.Barcode.Data, x, textY, 0, 0, w, 1.0, gg.AlignCenter)
	}
	return nil
}

// drawGuardBars extends EAN/UPC guard bars into the human-readable text area.
// The barcode itself is drawn by the encoder; this only overlays the three
// guard groups so the digits can sit between them.
func drawGuardBars(dc *gg.Context, el label.Element, x, y, w, availH, pxPerMM float64) {
	if el.Barcode == nil || el.Barcode.GuardBarHeightMM <= 0 || !el.Barcode.ShowText {
		return
	}
	sym := strings.ToLower(el.Barcode.Symbology)
	var total, start, middle, end int
	switch sym {
	case "ean13", "upca", "bookland":
		total, start, middle, end = 95, 3, 5, 3
	case "ean8":
		total, start, middle, end = 67, 3, 5, 3
	default:
		return
	}
	module := w / float64(total)
	if module <= 0 {
		return
	}
	extension := el.Barcode.GuardBarHeightMM * pxPerMM
	if extension <= 0 {
		return
	}
	dc.SetColor(color.Black)
	bar := func(left, modules int) {
		dc.DrawRectangle(x+float64(left)*module, y+availH, float64(modules)*module, extension)
		dc.Fill()
	}
	bar(0, start)
	bar((total-middle)/2, middle)
	bar(total-end, end)
}

func EncodeBarcode(b *label.Barcode) (barcode.Barcode, error) {
	if err := validateBarcode(b); err != nil {
		return nil, err
	}
	data := strings.TrimSpace(b.Data)
	switch strings.ToLower(b.Symbology) {
	case "code128":
		return code128.Encode(data)
	case "code39":
		// Code 39 check digits are optional and many scanners transmit them as
		// data. Keep the symbol exactly as the user entered it.
		return code39.Encode(data, false, false)
	case "code93":
		return code93.Encode(data, true, false)
	case "ean13", "ean":
		return ean.Encode(data)
	case "ean8":
		return ean.Encode(data)
	case "upca":
		if len(data) == 11 {
			data = data + strconv.Itoa(eanCheckDigit(data))
		}
		if len(data) == 12 {
			data = "0" + data
		}
		return ean.Encode(data)
	case "upce", "upc-e":
		return encodeUPCE(data)
	case "gs1-128", "gs1128", "gs1_128":
		return encodeGS1_128(data)
	case "gs1databar", "databar", "rss14":
		return encodeGS1DataBarOmni(data)
	case "gs1databarlimited", "databarlimited":
		return encodeGS1DataBarLimited(data)
	case "itf", "interleaved2of5":
		return twooffive.Encode(data, true)
	case "itf14", "ean14":
		code := data
		if len(code) == 13 {
			var err error
			code, err = twooffive.AddCheckSum(code)
			if err != nil {
				return nil, err
			}
		}
		if len(code) != 14 {
			return nil, fmt.Errorf("ITF-14 needs 13 or 14 digits")
		}
		return twooffive.Encode(code, true)
	case "codabar":
		return encodeCodabar(data)
	case "qr":
		return qr.Encode(data, qrErrorCorrection(b.ErrorCorrection), qr.Auto)
	case "datamatrix":
		return datamatrix.Encode(data)
	case "pdf417":
		return pdf417.Encode(data, 2)
	case "aztec":
		return aztec.Encode([]byte(data), 33, 0)
	default:
		bc, err := encodeSATOExtra(b)
		if err != nil {
			return nil, err
		}
		if bc != nil {
			return bc, nil
		}
		return nil, fmt.Errorf("unsupported symbology %q", b.Symbology)
	}
}

// encodeCodabar normalizes optional start/stop characters. Codabar requires
// 2-3 framing characters; users often enter only the body or omit the stop.
func encodeCodabar(data string) (barcode.Barcode, error) {
	data = strings.ToUpper(strings.TrimSpace(data))
	if data == "" {
		return nil, fmt.Errorf("Codabar data is empty")
	}
	isFrame := func(c byte) bool { return c >= 'A' && c <= 'D' }
	if !isFrame(data[0]) {
		data = "A" + data
	}
	if !isFrame(data[len(data)-1]) {
		data += "A"
	}
	if len(data) < 3 {
		return nil, fmt.Errorf("Codabar needs data between start and stop characters")
	}
	for i := 1; i < len(data)-1; i++ {
		c := data[i]
		if (c >= '0' && c <= '9') || strings.ContainsRune("-$:/.+", rune(c)) {
			continue
		}
		return nil, fmt.Errorf("Codabar contains invalid character %q", c)
	}
	return codabar.Encode(data)
}

func qrErrorCorrection(value string) qr.ErrorCorrectionLevel {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "L":
		return qr.L
	case "Q":
		return qr.Q
	case "H":
		return qr.H
	default:
		return qr.M
	}
}

func parseColor(s string) color.Color {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "transparent" || s == "none" {
		return nil
	}
	switch s {
	case "black":
		return color.Black
	case "white":
		return color.White
	case "red":
		return color.RGBA{R: 220, A: 255}
	}
	if strings.HasPrefix(s, "#") {
		h := strings.TrimPrefix(s, "#")
		switch len(h) {
		case 3:
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		case 6:
		case 8:
			// #rrggbbaa
			h = h[:6]
		default:
			return nil
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return nil
		}
		return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		open := strings.IndexByte(s, '(')
		close := strings.LastIndexByte(s, ')')
		if open < 0 || close <= open {
			return nil
		}
		parts := strings.Split(s[open+1:close], ",")
		if len(parts) < 3 {
			return nil
		}
		r, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
		g, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		b, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		a := 255
		if len(parts) >= 4 {
			af, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
			a = int(math.Round(af * 255))
		}
		return color.RGBA{R: uint8(clamp(r)), G: uint8(clamp(g)), B: uint8(clamp(b)), A: uint8(clamp(a))}
	}
	return nil
}

func clamp(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
