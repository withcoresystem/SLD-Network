package labelcode

import (
	"math"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

const zplSample = `^XA
^PW812
^LL1218
^FO50,50^A0N,40,40^FDHELLO^FS
^FO50,120^GB200,80,3^FS
^FO50,250^BY2^BCN,100,Y,N,N^FD1234567890^FS
^GFA,100,100,10,FFFF
^XZ`

const eplSample = `N
q812
Q1218
A50,50,0,3,0,0,HELLO EPL
B50,120,0,1,2,6,60,N,12345
P1`

const tsplSample = `SIZE 60 mm,40 mm
GAP 2 mm,0
CLS
TEXT 20,20,"0",0,1,1,"Hello, TSPL"
BARCODE 20,60,"128",50,1,0,2,2,"ABC123"
BOX 10,10,460,300,2`

func TestParseZPL(t *testing.T) {
	tpl, warnings, err := Parse("zpl", zplSample)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if tpl.SchemaVersion != 1 {
		t.Errorf("SchemaVersion = %d, want 1", tpl.SchemaVersion)
	}
	if tpl.DPI != 203 {
		t.Errorf("DPI = %d, want 203", tpl.DPI)
	}
	near(t, "width", tpl.Size.WidthMM, dotsToMM(812), 0.01)
	near(t, "height", tpl.Size.HeightMM, dotsToMM(1218), 0.01)

	if len(tpl.Elements) != 3 {
		t.Fatalf("got %d elements, want 3", len(tpl.Elements))
	}

	text := tpl.Elements[0]
	if text.Type != label.ElementText {
		t.Errorf("element 0 type = %q, want text", text.Type)
	}
	if text.Text != "HELLO" {
		t.Errorf("element 0 text = %q, want HELLO", text.Text)
	}
	near(t, "text x", text.X, dotsToMM(50), 0.01)
	near(t, "text y", text.Y, dotsToMM(50), 0.01)
	near(t, "text font size", text.Style.FontSizePt, dotsToPt(40), 0.01)

	rect := tpl.Elements[1]
	if rect.Type != label.ElementRect {
		t.Errorf("element 1 type = %q, want rect", rect.Type)
	}
	near(t, "rect width", rect.W, dotsToMM(200), 0.01)
	near(t, "rect height", rect.H, dotsToMM(80), 0.01)
	near(t, "rect stroke", rect.Style.StrokeWidthMM, dotsToMM(3), 0.01)

	barcode := tpl.Elements[2]
	if barcode.Type != label.ElementBarcode || barcode.Barcode == nil {
		t.Fatalf("element 2 is not a barcode: %#v", barcode)
	}
	if barcode.Barcode.Symbology != "code128" {
		t.Errorf("symbology = %q, want code128", barcode.Barcode.Symbology)
	}
	if barcode.Barcode.Data != "1234567890" {
		t.Errorf("barcode data = %q, want 1234567890", barcode.Barcode.Data)
	}
	if !barcode.Barcode.ShowText {
		t.Error("ShowText = false, want true")
	}
	near(t, "barcode height", barcode.H, dotsToMM(100), 0.01)

	assertElementsValid(t, tpl)
	if !hasWarning(warnings, "^GFA") {
		t.Errorf("warnings = %v, want one mentioning ^GFA", warnings)
	}
}

func TestParseEPL(t *testing.T) {
	tpl, warnings, err := Parse("EPL", eplSample)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	near(t, "width", tpl.Size.WidthMM, dotsToMM(812), 0.01)
	near(t, "height", tpl.Size.HeightMM, dotsToMM(1218), 0.01)

	if len(tpl.Elements) != 2 {
		t.Fatalf("got %d elements, want 2", len(tpl.Elements))
	}

	text := tpl.Elements[0]
	if text.Type != label.ElementText || text.Text != "HELLO EPL" {
		t.Errorf("unexpected text element: %#v", text)
	}
	near(t, "text font size", text.Style.FontSizePt, 12, 0.01)

	barcode := tpl.Elements[1]
	if barcode.Type != label.ElementBarcode || barcode.Barcode == nil {
		t.Fatalf("element 1 is not a barcode: %#v", barcode)
	}
	if barcode.Barcode.Symbology != "code128" {
		t.Errorf("symbology = %q, want code128", barcode.Barcode.Symbology)
	}
	if barcode.Barcode.Data != "12345" {
		t.Errorf("barcode data = %q, want 12345", barcode.Barcode.Data)
	}
	near(t, "barcode height", barcode.H, dotsToMM(60), 0.01)
	if barcode.Barcode.ShowText {
		t.Error("ShowText = true, want false")
	}

	assertElementsValid(t, tpl)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestParseTSPL(t *testing.T) {
	tpl, warnings, err := Parse("tspl", tsplSample)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	near(t, "width", tpl.Size.WidthMM, 60, 0.001)
	near(t, "height", tpl.Size.HeightMM, 40, 0.001)

	if len(tpl.Elements) != 3 {
		t.Fatalf("got %d elements, want 3", len(tpl.Elements))
	}

	text := tpl.Elements[0]
	if text.Type != label.ElementText || text.Text != "Hello, TSPL" {
		t.Errorf("unexpected text element: %#v", text)
	}
	near(t, "text font size", text.Style.FontSizePt, 8, 0.01)

	barcode := tpl.Elements[1]
	if barcode.Type != label.ElementBarcode || barcode.Barcode == nil {
		t.Fatalf("element 1 is not a barcode: %#v", barcode)
	}
	if barcode.Barcode.Symbology != "code128" {
		t.Errorf("symbology = %q, want code128", barcode.Barcode.Symbology)
	}
	if barcode.Barcode.Data != "ABC123" {
		t.Errorf("barcode data = %q, want ABC123", barcode.Barcode.Data)
	}
	near(t, "barcode height", barcode.H, dotsToMM(50), 0.01)

	box := tpl.Elements[2]
	if box.Type != label.ElementRect {
		t.Errorf("element 2 type = %q, want rect", box.Type)
	}
	near(t, "box x", box.X, dotsToMM(10), 0.01)
	near(t, "box width", box.W, dotsToMM(450), 0.01)
	near(t, "box height", box.H, dotsToMM(290), 0.01)
	near(t, "box stroke", box.Style.StrokeWidthMM, dotsToMM(2), 0.01)

	assertElementsValid(t, tpl)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestDetectAndAutoParse(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{"zpl", zplSample, "zpl"},
		{"epl", eplSample, "epl"},
		{"tspl", tsplSample, "tspl"},
	}
	for _, tc := range cases {
		if got := Detect(tc.code); got != tc.want {
			t.Errorf("Detect(%s) = %q, want %q", tc.name, got, tc.want)
		}
		for _, format := range []string{"auto", "", "AUTO"} {
			if _, _, err := Parse(format, tc.code); err != nil {
				t.Errorf("Parse(%q, %s) returned error: %v", format, tc.name, err)
			}
		}
	}
}

func TestUnknownCommandWarning(t *testing.T) {
	code := "^XA\n^ZZfoo\n^FO0,0^A0N,30,30^FDX^FS\n^XZ"
	tpl, warnings, err := Parse("zpl", code)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(tpl.Elements) != 1 {
		t.Fatalf("got %d elements, want 1", len(tpl.Elements))
	}
	if !hasWarning(warnings, "^ZZ") {
		t.Errorf("warnings = %v, want one mentioning ^ZZ", warnings)
	}
}

func TestZPLHexEscape(t *testing.T) {
	code := `^XA
^FH\
^FO10,10^A0N,30,30^FD\41\42^FS
^XZ`
	tpl, _, err := Parse("zpl", code)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(tpl.Elements) != 1 || tpl.Elements[0].Text != "AB" {
		t.Fatalf("got elements %#v, want one text element AB", tpl.Elements)
	}
}

func TestDefaultsAndErrors(t *testing.T) {
	tpl, _, err := Parse("zpl", "^XA^FO0,0^A0N,30,30^FDX^FS^XZ")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	near(t, "default width", tpl.Size.WidthMM, 100, 0.001)
	near(t, "default height", tpl.Size.HeightMM, 150, 0.001)

	if _, _, err := Parse("zpl", "   "); err == nil {
		t.Error("Parse(empty) returned nil error")
	}
	if _, _, err := Parse("nope", "^XA^XZ"); err == nil {
		t.Error("Parse(unknown format) returned nil error")
	}
}

func assertElementsValid(t *testing.T, tpl *label.Template) {
	t.Helper()
	seen := map[string]bool{}
	for i, el := range tpl.Elements {
		if el.ID == "" || seen[el.ID] {
			t.Errorf("element %d has empty or duplicate ID %q", i, el.ID)
		}
		seen[el.ID] = true
		if el.Z != i {
			t.Errorf("element %d has z=%d, want %d", i, el.Z, i)
		}
		if el.W <= 0 || el.H <= 0 {
			t.Errorf("element %d has non-positive size %vx%v", i, el.W, el.H)
		}
	}
}

func hasWarning(warnings []string, needle string) bool {
	for _, w := range warnings {
		if strings.Contains(w, needle) {
			return true
		}
	}
	return false
}

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %v, want %v (±%v)", name, got, want, tolerance)
	}
}

const labelarySample = `^XA
^FX Top section with logo, name and address.
^CF0,60
^FO50,50^GB100,100,100^FS
^FO75,75^FR^GB100,100,100^FS
^FO93,93^GB40,40,40^FS
^FO220,50^FDIntershipping, Inc.^FS
^CF0,30
^FO220,115^FD1000 Shipping Lane^FS
^FO220,155^FDShelbyville TN 38102^FS
^FO220,195^FDUnited States (USA)^FS
^FO50,250^GB700,3,3^FS
^CFA,30
^FO50,300^FDJohn Doe^FS
^FO50,340^FD100 Main Street^FS
^FO50,380^FDSpringfield TN 39021^FS
^FO50,420^FDUnited States (USA)^FS
^CFA,15
^FO600,300^GB150,150,3^FS
^FO638,340^FDPermit^FS
^FO638,390^FD123456^FS
^FO50,500^GB700,3,3^FS
^BY5,2,270
^FO100,550^BC^FD12345678^FS
^FO50,900^GB700,250,3^FS
^FO400,900^GB3,250,3^FS
^CF0,40
^FO100,960^FDCtr. X34B-1^FS
^FO100,1010^FDREF1 F00B47^FS
^FO100,1060^FDREF2 BL4H8^FS
^CF0,190
^FO470,955^FDCA^FS
^XZ`

func TestParseBestLabelarySample(t *testing.T) {
	tpl, warnings, format, err := ParseBest(labelarySample)
	if err != nil {
		t.Fatalf("ParseBest: %v", err)
	}
	if format != "zpl" {
		t.Fatalf("format = %q, want zpl", format)
	}
	if len(tpl.Elements) < 15 {
		t.Fatalf("got %d elements, want at least 15", len(tpl.Elements))
	}
	if hasWarning(warnings, "^CF") {
		t.Fatalf("^CF should be handled, warnings = %v", warnings)
	}
	var barcode *label.Element
	for i := range tpl.Elements {
		if tpl.Elements[i].Type == label.ElementBarcode {
			barcode = &tpl.Elements[i]
			break
		}
	}
	if barcode == nil || barcode.Barcode == nil || barcode.Barcode.Data != "12345678" {
		t.Fatalf("barcode = %#v", barcode)
	}
	if !barcode.Barcode.ShowText {
		t.Fatal("^BC without explicit text flag should show human-readable text")
	}
	// ^BY5,2,270 supplies the height when the ^BC field omits it.
	near(t, "barcode height", barcode.H, dotsToMM(270), 0.01)
}

func TestParseBestFallsBackToTSPL(t *testing.T) {
	// Explicit ZPL is wrong for this TSPL sample; ParseBest should still find it.
	tpl, _, format, err := ParseBest(tsplSample)
	if err != nil {
		t.Fatalf("ParseBest: %v", err)
	}
	if format != "tspl" {
		t.Fatalf("format = %q, want tspl", format)
	}
	if len(tpl.Elements) != 3 {
		t.Fatalf("got %d elements, want 3", len(tpl.Elements))
	}
}

func TestZPLQRAndSymbologies(t *testing.T) {
	cases := []struct {
		name string
		code string
		sym  string
		data string
	}{
		{"qr", "^XA^FO10,10^BQN,2,5^FDQA,HELLO^FS^XZ", "qr", "HELLO"},
		{"datamatrix", "^XA^FO10,10^BXN,10,200^FDABC^FS^XZ", "datamatrix", "ABC"},
		{"aztec", "^XA^FO10,10^BO^FDABC^FS^XZ", "aztec", "ABC"},
		{"codabar", "^XA^FO10,10^BBN,2,60,Y^FD1234^FS^XZ", "codabar", "1234"},
		{"code93", "^XA^FO10,10^BAN,2,60,Y^FD1234^FS^XZ", "code93", "1234"},
	}
	for _, tc := range cases {
		tpl, _, err := Parse("zpl", tc.code)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(tpl.Elements) == 0 || tpl.Elements[0].Barcode == nil {
			t.Fatalf("%s: no barcode: %#v", tc.name, tpl.Elements)
		}
		bc := tpl.Elements[0].Barcode
		if bc.Symbology != tc.sym || bc.Data != tc.data {
			t.Fatalf("%s: got %s %q, want %s %q", tc.name, bc.Symbology, bc.Data, tc.sym, tc.data)
		}
	}
}

func TestZPLFieldTypesetAndCF(t *testing.T) {
	code := "^XA\n^FT40,80^CF0,60^A0N,20,20^FDBaseline^FS\n^XZ"
	tpl, _, err := Parse("zpl", code)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(tpl.Elements) != 1 || tpl.Elements[0].Text != "Baseline" {
		t.Fatalf("elements = %#v", tpl.Elements)
	}
	near(t, "x", tpl.Elements[0].X, dotsToMM(40), 0.01)
	near(t, "y", tpl.Elements[0].Y, dotsToMM(80), 0.01)
	// ^A0N,20 overrides ^CF's 60-dot default.
	near(t, "font", tpl.Elements[0].Style.FontSizePt, dotsToPt(20), 0.01)
}
