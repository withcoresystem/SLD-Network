package render

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	boombuler "github.com/boombuler/barcode"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/utils"
	dmbarcode "github.com/dchupp/DataMagik-ZPL-To-Image/barcode"
	"github.com/shogo82148/qrcode/microqr"
	"github.com/shogo82148/qrcode/rmqr"
	"github.com/withcoresystem/sld-network/internal/label"
)

// imageBarcode adapts a rendered bare barcode image (one pixel per module)
// to boombuler's barcode.Barcode interface so the existing drawBarcode path
// can scale it like every other symbol.
type imageBarcode struct {
	img     image.Image
	kind    string
	content string
	dims    byte
}

func (b *imageBarcode) ColorModel() color.Model { return b.img.ColorModel() }
func (b *imageBarcode) Bounds() image.Rectangle { return b.img.Bounds() }
func (b *imageBarcode) At(x, y int) color.Color { return b.img.At(x, y) }
func (b *imageBarcode) Metadata() boombuler.Metadata {
	return boombuler.Metadata{CodeKind: b.kind, Dimensions: b.dims}
}
func (b *imageBarcode) Content() string { return b.content }

func encodeDataMagik(name, data string, dims byte, opts dmbarcode.Options) (boombuler.Barcode, error) {
	img, err := dmbarcode.Encode(name, data, opts)
	if err != nil {
		return nil, err
	}
	return &imageBarcode{img: img, kind: name, content: data, dims: dims}, nil
}

// matrix2of5Patterns are the bar/space widths for digits 0-9 in the Matrix
// 2 of 5 symbology (SATO code table / BWIPP code2of5 version=matrix).
var matrix2of5Patterns = [10]string{
	"113311", "311131", "131131", "331111", "113131",
	"313111", "133111", "111331", "311311", "131311",
}

// encodeMatrix2of5 encodes the SATO "Matrix 2 of 5" symbol. Each digit is a
// six-element bar/space pattern; start/stop are the standard Matrix 2 of 5
// framing characters.
func encodeMatrix2of5(data string) (boombuler.Barcode, error) {
	data = strings.TrimSpace(data)
	if data == "" {
		return nil, fmt.Errorf("Matrix 2 of 5 data is empty")
	}
	for i := 0; i < len(data); i++ {
		if data[i] < '0' || data[i] > '9' {
			return nil, fmt.Errorf("Matrix 2 of 5 needs digits only")
		}
	}
	runs := make([]int, 0, 6+len(data)*6+5)
	appendPattern := func(pattern string) {
		for i := 0; i < len(pattern); i++ {
			runs = append(runs, int(pattern[i]-'0'))
		}
	}
	appendPattern("311111")
	for i := 0; i < len(data); i++ {
		appendPattern(matrix2of5Patterns[data[i]-'0'])
	}
	appendPattern("31111")
	return runsToLinear("Matrix 2 of 5", data, runs, true)
}

// runsToLinear converts alternating bar/space widths into a 1D barcode.
// When startBlack is true the first run is a bar; otherwise it is a space
// (GS1 DataBar starts with a white guard run).
func runsToLinear(kind, content string, runs []int, startBlack bool) (boombuler.Barcode, error) {
	total := 0
	for _, run := range runs {
		if run <= 0 {
			return nil, fmt.Errorf("%s: invalid module width", kind)
		}
		total += run
	}
	if total == 0 {
		return nil, fmt.Errorf("%s: empty symbol", kind)
	}
	list := utils.NewBitList(0)
	black := startBlack
	for _, run := range runs {
		for i := 0; i < run; i++ {
			list.AddBit(black)
		}
		black = !black
	}
	return utils.New1DCode(kind, content, list), nil
}

// UPC/EAN add-on codes (SATO ESC+BF "UPC Add-on (Bookland)"). The add-on is
// printed next to an EAN/UPC symbol but encodes an independent 2- or 5-digit
// value.
var addonLCodes = [10][4]int{
	{3, 2, 1, 1}, {2, 2, 2, 1}, {2, 1, 2, 2}, {1, 4, 1, 1}, {1, 1, 3, 2},
	{1, 2, 3, 1}, {1, 1, 1, 4}, {1, 3, 1, 2}, {1, 2, 1, 3}, {3, 1, 1, 2},
}

var addonEAN5Parity = [10]string{
	"GGLLL", "GLGLL", "GLLGL", "GLLLG", "LGGLL",
	"LLGGL", "LLLGG", "LGLGL", "LGLLG", "LLGLG",
}

func encodeAddon(data string) (boombuler.Barcode, error) {
	data = strings.TrimSpace(data)
	if len(data) != 2 && len(data) != 5 {
		return nil, fmt.Errorf("UPC/EAN add-on needs 2 or 5 digits")
	}
	for i := 0; i < len(data); i++ {
		if data[i] < '0' || data[i] > '9' {
			return nil, fmt.Errorf("UPC/EAN add-on needs digits only")
		}
	}
	var parity string
	if len(data) == 2 {
		v := int(data[0]-'0')*10 + int(data[1]-'0')
		parity = [4]string{"LL", "LG", "GL", "GG"}[v%4]
	} else {
		sum := 0
		for i := 0; i < 5; i++ {
			weight := 3
			if i%2 == 1 {
				weight = 9
			}
			sum += weight * int(data[i]-'0')
		}
		parity = addonEAN5Parity[sum%10]
	}
	runs := []int{1, 1, 2}
	for i := 0; i < len(data); i++ {
		if i > 0 {
			runs = append(runs, 1, 1)
		}
		w := addonLCodes[data[i]-'0']
		if parity[i] == 'G' {
			w = [4]int{w[3], w[2], w[1], w[0]}
		}
		runs = append(runs, w[:]...)
	}
	return runsToLinear("EAN add-on", data, runs, true)
}

// normalizeBookland converts an ISBN-10 or ISBN-13 / Bookland EAN-13 (with
// optional hyphens/spaces) to the 13-digit EAN-13 payload.
func normalizeBookland(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.NewReplacer("-", "", " ", "").Replace(s)
	if s == "" {
		return "", fmt.Errorf("Bookland/ISBN data is empty")
	}
	allDigits := true
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			allDigits = false
			break
		}
	}
	if len(s) == 10 {
		for i := 0; i < 9; i++ {
			if s[i] < '0' || s[i] > '9' {
				return "", fmt.Errorf("ISBN-10 needs 9 digits followed by a check digit or X")
			}
		}
		last := s[9]
		lastVal := 0
		if last == 'X' {
			lastVal = 10
		} else if last >= '0' && last <= '9' {
			lastVal = int(last - '0')
		} else {
			return "", fmt.Errorf("ISBN-10 needs 9 digits followed by a check digit or X")
		}
		sum := 0
		for i := 0; i < 9; i++ {
			sum += (10 - i) * int(s[i]-'0')
		}
		if (sum+lastVal)%11 != 0 {
			return "", fmt.Errorf("ISBN-10 check digit is invalid")
		}
		body := "978" + s[:9]
		check, err := gs1CheckDigit(body)
		if err != nil {
			return "", err
		}
		return body + string(check), nil
	}
	if !allDigits {
		return "", fmt.Errorf("Bookland/ISBN needs ISBN-10 or digits only")
	}
	if len(s) != 12 && len(s) != 13 {
		return "", fmt.Errorf("Bookland/ISBN needs ISBN-10 or 12/13 digits")
	}
	body := s[:12]
	if !strings.HasPrefix(body, "978") && !strings.HasPrefix(body, "979") {
		return "", fmt.Errorf("Bookland/ISBN must start with 978 or 979")
	}
	check, err := gs1CheckDigit(body)
	if err != nil {
		return "", err
	}
	if len(s) == 13 && s[12] != check {
		return "", fmt.Errorf("Bookland/ISBN check digit is invalid; expected %c", check)
	}
	return body + string(check), nil
}

func encodeMicroQR(data, level string) (boombuler.Barcode, error) {
	data = strings.TrimSpace(data)
	if data == "" {
		return nil, fmt.Errorf("Micro QR data is empty")
	}
	lv := microqr.LevelM
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "L":
		lv = microqr.LevelL
	case "Q", "H":
		lv = microqr.LevelQ
	}
	img, err := microqr.Encode([]byte(data), microqr.WithLevel(lv), microqr.WithKanji(false))
	if err != nil {
		return nil, err
	}
	return &imageBarcode{img: img, kind: "microqr", content: data, dims: 2}, nil
}

func encodeRMQR(data, level string) (boombuler.Barcode, error) {
	data = strings.TrimSpace(data)
	if data == "" {
		return nil, fmt.Errorf("rMQR data is empty")
	}
	lv := rmqr.LevelM
	if strings.EqualFold(strings.TrimSpace(level), "H") {
		lv = rmqr.LevelH
	}
	img, err := rmqr.Encode([]byte(data), rmqr.WithLevel(lv), rmqr.WithKanji(false))
	if err != nil {
		return nil, err
	}
	return &imageBarcode{img: img, kind: "rmqr", content: data, dims: 2}, nil
}

// encodeSATOExtra handles the 1D/2D symbologies listed by the SATO CL4NX /
// CL6NX manual that are not provided by boombuler/barcode.
func encodeSATOExtra(b *label.Barcode) (boombuler.Barcode, error) {
	sym := strings.ToLower(strings.TrimSpace(b.Symbology))
	data := strings.TrimSpace(b.Data)
	switch sym {
	case "industrial2of5", "industrial25":
		return encodeDataMagik("industrial2of5", data, 1, dmbarcode.Options{})
	case "matrix2of5", "matrix25":
		return encodeMatrix2of5(data)
	case "msi":
		return encodeDataMagik("msi", data, 1, dmbarcode.Options{})
	case "postnet":
		if len(data) != 5 && len(data) != 6 && len(data) != 9 && len(data) != 11 {
			return nil, fmt.Errorf("POSTNET needs 5, 6, 9 or 11 digits")
		}
		return encodeDataMagik("postnet", data, 1, dmbarcode.Options{})
	case "upcaddon", "eanaddon", "addon":
		return encodeAddon(data)
	case "bookland", "isbn":
		code, err := normalizeBookland(data)
		if err != nil {
			return nil, err
		}
		return ean.Encode(code)
	case "uspsimb", "imb", "usps":
		return encodeDataMagik("imb", data, 1, dmbarcode.Options{})
	case "gs1databartruncated", "databartruncated":
		return encodeDataMagik("databar-truncated", data, 1, dmbarcode.Options{})
	case "gs1databarstacked", "databarstacked":
		return encodeDataMagik("databar-stacked", data, 1, dmbarcode.Options{})
	case "gs1databarstackedomni", "databarstackedomni":
		return encodeDataMagik("databar-stacked-omni", data, 1, dmbarcode.Options{})
	case "gs1databarexpanded", "databarexpanded":
		if err := requireGS1ElementString(data); err != nil {
			return nil, err
		}
		return encodeDataMagik("databar-expanded", data, 1, dmbarcode.Options{})
	case "gs1databarexpandedstacked", "databarexpandedstacked":
		if err := requireGS1ElementString(data); err != nil {
			return nil, err
		}
		return encodeDataMagik("databar-expanded-stacked", data, 1, dmbarcode.Options{Columns: 4})
	case "microqr":
		return encodeMicroQR(data, b.ErrorCorrection)
	case "rmqr":
		return encodeRMQR(data, b.ErrorCorrection)
	case "micropdf417":
		return encodeDataMagik("micropdf417", data, 2, dmbarcode.Options{})
	case "maxicode":
		return encodeDataMagik("maxicode", data, 2, dmbarcode.Options{})
	case "gs1datamatrix":
		if err := requireGS1ElementString(data); err != nil {
			return nil, err
		}
		return encodeDataMagik("gs1-datamatrix", data, 2, dmbarcode.Options{})
	case "gs1qr":
		if err := requireGS1ElementString(data); err != nil {
			return nil, err
		}
		return encodeDataMagik("gs1-qr", data, 2, dmbarcode.Options{ECLevel: b.ErrorCorrection})
	default:
		return nil, nil
	}
}

// requireGS1ElementString requires the user-facing (AI)value form so raw text
// is not accidentally encoded as GS1 data without FNC1 framing.
func requireGS1ElementString(data string) error {
	data = strings.TrimSpace(data)
	if !strings.HasPrefix(data, "(") {
		return fmt.Errorf("GS1 element string must use (AI)value groups, for example (01)09521234543213")
	}
	_, err := parseGS1ElementString(data)
	return err
}

func isMatrixSymbology(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "qr", "qrcode", "gs1qr", "gs1-qr", "microqr", "rmqr",
		"datamatrix", "datamatrixecc200", "gs1datamatrix", "gs1-datamatrix",
		"aztec", "azteccode", "pdf417", "micropdf417", "maxicode":
		return true
	}
	return false
}
