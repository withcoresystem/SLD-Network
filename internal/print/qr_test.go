package print

import (
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestQRNativeUsesErrorCorrection(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30}, DPI: 203,
		Elements: []label.Element{{
			ID: "qr", Type: label.ElementBarcode, X: 4, Y: 4, W: 22, H: 22,
			Barcode: &label.Barcode{Symbology: "qr", Data: "SLD-000123", ErrorCorrection: "H"},
			Style:   label.Style{Color: "#000000"},
		}},
	}
	zpl := Profile{ID: "z", Protocol: "zpl", Mode: "native", DPI: 203, Darkness: 15, Speed: 4}
	out, err := Render(tpl, zpl, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "^FDHA,SLD-000123") {
		t.Fatalf("ZPL QR level missing: %s", out)
	}
	tpl.Elements[0].Barcode.ErrorCorrection = ""
	tspl := Profile{ID: "t", Protocol: "tspl", Mode: "native", DPI: 203, Darkness: 8, Speed: 4}
	out, err = Render(tpl, tspl, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "QRCODE ") || !strings.Contains(string(out), ",M,") {
		t.Fatalf("TSPL QR default level missing: %s", out)
	}
}
