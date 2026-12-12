package render

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/aztec"
	"github.com/makiuchi-d/gozxing/datamatrix"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/oned/rss"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/withcoresystem/sld-network/internal/label"
)

func linearImage(t *testing.T, b *label.Barcode, module int) image.Image {
	t.Helper()
	bc, err := EncodeBarcode(b)
	if err != nil {
		t.Fatalf("EncodeBarcode: %v", err)
	}
	bounds := bc.Bounds()
	quiet := 20 * module
	img := image.NewRGBA(image.Rect(0, 0, bounds.Dx()*module+2*quiet, 100))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for x := 0; x < bounds.Dx(); x++ {
		r, _, _, _ := bc.At(x, 0).RGBA()
		if r >= 0x8000 {
			continue
		}
		px := quiet + x*module
		draw.Draw(img, image.Rect(px, 0, px+module, 100), image.NewUniform(color.Black), image.Point{}, draw.Src)
	}
	return img
}

func decodeImage(t *testing.T, img image.Image, reader gozxing.Reader) string {
	t.Helper()
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatalf("bitmap: %v", err)
	}
	result, err := reader.Decode(bitmap, nil)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return result.GetText()
}

func TestDecodeUPCE(t *testing.T) {
	cases := map[string]string{
		"012345":   "00123457",
		"04252614": "04252614",
	}
	for data, want := range cases {
		img := linearImage(t, &label.Barcode{Symbology: "upce", Data: data}, 4)
		if got := decodeImage(t, img, oned.NewUPCEReader()); got != want {
			t.Fatalf("UPC-E %s = %q, want %q", data, got, want)
		}
	}
}

func TestDecodeGS1128(t *testing.T) {
	const want = "011234567890123110LOT-117261231"
	for _, data := range []string{
		"(01)12345678901231(10)LOT-1(17)261231",
		"0112345678901231|10LOT-1|17261231",
	} {
		img := linearImage(t, &label.Barcode{Symbology: "gs1-128", Data: data}, 3)
		if got := decodeImage(t, img, oned.NewCode128Reader()); got != want {
			t.Fatalf("GS1-128 %q = %q, want %q", data, got, want)
		}
	}
}

func TestDecodeDataBarOmni(t *testing.T) {
	for _, data := range []string{"(01)00012345678905", "0001234567890"} {
		img := linearImage(t, &label.Barcode{Symbology: "gs1databar", Data: data}, 4)
		if got := decodeImage(t, img, rss.NewRSS14Reader()); got != "00012345678905" {
			t.Fatalf("GS1 DataBar %q = %q", data, got)
		}
	}
}

func TestDataBarLimitedWidth(t *testing.T) {
	bc, err := EncodeBarcode(&label.Barcode{Symbology: "gs1databarlimited", Data: "(01)00012345678905"})
	if err != nil {
		t.Fatalf("DataBar Limited: %v", err)
	}
	if got := bc.Bounds().Dx(); got != 74 {
		t.Fatalf("DataBar Limited width = %d, want 74 modules", got)
	}
	if _, err := EncodeBarcode(&label.Barcode{Symbology: "gs1databarlimited", Data: "2001234567890"}); err == nil {
		t.Fatal("expected DataBar Limited range error")
	}
}

func TestGS1Validation(t *testing.T) {
	cases := []struct {
		sym  string
		data string
		ok   bool
	}{
		{"gs1-128", "(01)12345678901231", true},
		{"gs1-128", "(01)1234567890123", false}, // (01) needs 14 digits
		{"gs1-128", "(10)LOT-1(17)261231", true},
		{"gs1databar", "(01)00012345678905", true},
		{"gs1databar", "(02)00012345678905", false},
		{"gs1databar", "00012345678906", false}, // wrong check digit
		{"upce", "04252614", true},
		{"upce", "04252615", false}, // wrong check digit
		{"upce", "2123456", false},  // number system must be 0/1
	}
	for _, tc := range cases {
		_, err := EncodeBarcode(&label.Barcode{Symbology: tc.sym, Data: tc.data})
		if tc.ok && err != nil {
			t.Fatalf("%s %q: unexpected error %v", tc.sym, tc.data, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("%s %q: expected an error", tc.sym, tc.data)
		}
		if err != nil && strings.Contains(err.Error(), "unsupported symbology") {
			t.Fatalf("%s: symbology not wired: %v", tc.sym, err)
		}
	}
}

func TestCodabarNormalize(t *testing.T) {
	for _, data := range []string{"A123456A", "A-001", "123456", "a123456a", "A123456"} {
		if _, err := EncodeBarcode(&label.Barcode{Symbology: "codabar", Data: data}); err != nil {
			t.Fatalf("Codabar %q: %v", data, err)
		}
	}
	for _, data := range []string{"SLD-000123", "A1B2A", "A"} {
		if _, err := EncodeBarcode(&label.Barcode{Symbology: "codabar", Data: data}); err == nil {
			t.Fatalf("Codabar %q: expected an error", data)
		}
	}
}

func TestCode39ExactData(t *testing.T) {
	img := linearImage(t, &label.Barcode{Symbology: "code39", Data: "SLD000123"}, 3)
	if got := decodeImage(t, img, oned.NewCode39Reader()); got != "SLD000123" {
		t.Fatalf("Code 39 decoded %q, want exact input", got)
	}
}

func matrixImage(t *testing.T, b *label.Barcode, module int) image.Image {
	t.Helper()
	bc, err := EncodeBarcode(b)
	if err != nil {
		t.Fatalf("EncodeBarcode: %v", err)
	}
	bounds := bc.Bounds()
	quiet := 12 * module
	img := image.NewRGBA(image.Rect(0, 0, bounds.Dx()*module+2*quiet, bounds.Dy()*module+2*quiet))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			r, _, _, _ := bc.At(x, y).RGBA()
			if r >= 0x8000 {
				continue
			}
			px := quiet + x*module
			py := quiet + y*module
			draw.Draw(img, image.Rect(px, py, px+module, py+module), image.NewUniform(color.Black), image.Point{}, draw.Src)
		}
	}
	return img
}

func TestDecode2DBarcodes(t *testing.T) {
	cases := []struct {
		sym    string
		data   string
		reader gozxing.Reader
	}{
		{"datamatrix", "SLD-000123", datamatrix.NewDataMatrixReader()},
		{"aztec", "SLD-000123", aztec.NewAztecReader()},
		{"qr", "https://sld.local/o/000123", qrcode.NewQRCodeReader()},
	}
	for _, tc := range cases {
		t.Run(tc.sym, func(t *testing.T) {
			img := matrixImage(t, &label.Barcode{Symbology: tc.sym, Data: tc.data}, 6)
			if got := decodeImage(t, img, tc.reader); got != tc.data {
				t.Fatalf("%s decoded %q, want %q", tc.sym, got, tc.data)
			}
		})
	}
}

func TestBarcodeValidationRejectsWrongData(t *testing.T) {
	cases := []struct {
		sym  string
		data string
	}{
		{"ean13", "1234567890123"}, // invalid check digit
		{"upca", "036000291453"},   // invalid check digit
		{"itf", "12345"},           // odd length
		{"code39", "sld000123"},    // lowercase is ambiguous
		{"code93", "sld000123"},
		{"gs1-128", "(01)1234567890123"},
		{"gs1databar", "00012345678906"},
		{"gs1databarlimited", "2001234567890"},
	}
	for _, tc := range cases {
		if _, err := EncodeBarcode(&label.Barcode{Symbology: tc.sym, Data: tc.data}); err == nil {
			t.Fatalf("%s %q: expected validation error", tc.sym, tc.data)
		}
	}
}

func TestDecodeLinearSymbologies(t *testing.T) {
	cases := []struct {
		sym    string
		data   string
		reader gozxing.Reader
		want   string
	}{
		{"ean13", "5901234123457", oned.NewEAN13Reader(), "5901234123457"},
		{"ean8", "96385074", oned.NewEAN8Reader(), "96385074"},
		{"upca", "036000291452", oned.NewUPCAReader(), "036000291452"},
		{"code39", "SLD-000123", oned.NewCode39Reader(), "SLD-000123"},
		{"code93", "SLD-000123", oned.NewCode93Reader(), "SLD-000123"},
		{"itf", "123456", oned.NewITFReader(), "123456"},
		{"itf14", "12345678901231", oned.NewITFReader(), "12345678901231"},
	}
	for _, tc := range cases {
		t.Run(tc.sym, func(t *testing.T) {
			img := linearImage(t, &label.Barcode{Symbology: tc.sym, Data: tc.data}, 4)
			if got := decodeImage(t, img, tc.reader); got != tc.want {
				t.Fatalf("%s decoded %q, want %q", tc.sym, got, tc.want)
			}
		})
	}
}

func TestBarcodeBodiesWithComputedCheckDigit(t *testing.T) {
	cases := []label.Barcode{
		{Symbology: "ean13", Data: "590123412345"},
		{Symbology: "ean8", Data: "9638507"},
		{Symbology: "upca", Data: "03600029145"},
		{Symbology: "itf14", Data: "1234567890123"},
		{Symbology: "gs1databar", Data: "0001234567890"},
	}
	for _, b := range cases {
		if _, err := EncodeBarcode(&b); err != nil {
			t.Fatalf("%s %q: %v", b.Symbology, b.Data, err)
		}
	}
}
