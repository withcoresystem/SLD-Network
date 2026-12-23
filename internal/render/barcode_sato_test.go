package render

import (
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestSATOBarcodeFamilyEncodes(t *testing.T) {
	cases := []struct {
		sym  string
		data string
		want int // expected module width for 1D checks; 0 means only non-empty
	}{
		{"industrial2of5", "123456", 0},
		{"matrix2of5", "123456", 8 + 6*10 + 7},
		{"msi", "123456", 0},
		{"postnet", "01234", 63},
		{"postnet", "012345", 73},
		{"postnet", "012345678", 103},
		{"postnet", "01234567890", 123},
		{"upcaddon", "05", 20},
		{"upcaddon", "12345", 47},
		{"bookland", "978-1-56581-231-4", 95},
		{"bookland", "156581231X", 95},
		{"uspsimb", "5337977723499454492851135759461", 0},
		{"gs1databartruncated", "(01)09521234543213", 0},
		{"gs1databarstacked", "(01)09521234543213", 0},
		{"gs1databarstackedomni", "(01)09521234543213", 0},
		{"gs1databarexpanded", "(01)09521234543213(3103)000123", 0},
		{"gs1databarexpandedstacked", "(01)09521234543213(3103)000123", 0},
		{"microqr", "1234", 0},
		{"micropdf417", "SLD-000123", 0},
		{"maxicode", "SLD-000123", 0},
		{"gs1datamatrix", "(01)09521234543213(17)120508(10)ABCD1234", 0},
		{"gs1qr", "(01)09521234543213(17)120508(10)ABCD1234", 0},
		{"rmqr", "SLD-000123", 0},
	}
	for _, tc := range cases {
		bc, err := EncodeBarcode(&label.Barcode{Symbology: tc.sym, Data: tc.data})
		if err != nil {
			t.Fatalf("%s %q: %v", tc.sym, tc.data, err)
		}
		b := bc.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			t.Fatalf("%s %q: empty bounds %v", tc.sym, tc.data, b)
		}
		if tc.want > 0 && b.Dx() != tc.want {
			t.Fatalf("%s %q: width %d, want %d", tc.sym, tc.data, b.Dx(), tc.want)
		}
	}
}

func TestSATOBarcodeValidation(t *testing.T) {
	bad := []struct {
		sym  string
		data string
	}{
		{"industrial2of5", "12A"},
		{"matrix2of5", ""},
		{"matrix2of5", "12A"},
		{"msi", "12A"},
		{"postnet", "1234"},
		{"postnet", "12345a"},
		{"upcaddon", "123"},
		{"upcaddon", "1a"},
		{"bookland", "9771234567898"},
		{"bookland", "978-1-56581-231-5"},
		{"bookland", "1565812318"},
		{"uspsimb", "5337977723499454492"},
		{"uspsimb", "5637977723499454492851135759461"}, // second barcode ID digit must be 0-4
		{"gs1databartruncated", "(02)09521234543213"},
		{"gs1databarexpanded", "not a GS1 string"},
		{"gs1datamatrix", "not a GS1 string"},
		{"gs1qr", "not a GS1 string"},
		{"microqr", "https://sld.local/too-long-for-micro"},
		{"rmqr", ""},
	}
	for _, tc := range bad {
		if _, err := EncodeBarcode(&label.Barcode{Symbology: tc.sym, Data: tc.data}); err == nil {
			t.Fatalf("%s %q: expected error", tc.sym, tc.data)
		}
	}
}

func TestMatrix2Of5Pattern(t *testing.T) {
	bc, err := EncodeBarcode(&label.Barcode{Symbology: "matrix2of5", Data: "1"})
	if err != nil {
		t.Fatal(err)
	}
	// Start 311111 + digit 1 (311131) + stop 31111, alternating from a bar.
	want := "1110101011101011101110101"
	var got strings.Builder
	for x := 0; x < bc.Bounds().Dx(); x++ {
		r, _, _, _ := bc.At(x, 0).RGBA()
		if r < 0x8000 {
			got.WriteByte('1')
		} else {
			got.WriteByte('0')
		}
	}
	if got.String() != want {
		t.Fatalf("matrix2of5 bits = %s, want %s", got.String(), want)
	}
}

func TestBooklandNormalization(t *testing.T) {
	for input, want := range map[string]string{
		"978-1-56581-231-4": "9781565812314",
		"156581231X":        "9781565812314",
		"9781565812314":     "9781565812314",
		"9791032305690":     "9791032305690",
	} {
		got, err := normalizeBookland(input)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if got != want {
			t.Fatalf("%q = %q, want %q", input, got, want)
		}
	}
}
