package print

import (
	"bytes"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderZPL(t *testing.T) {
	profile := Profile{
		ID: "test", Protocol: "zpl", Address: "127.0.0.1:9100",
		DPI: 203, Darkness: 15, Speed: 4,
	}
	out, err := Render(label.SampleTemplate(), profile, 2)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(out)
	for _, want := range []string{"^XA", "^PW", "^BC", "^BQ", "^A0N", "^PQ2", "^XZ"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in ZPL", want)
		}
	}
	// Native ZPL should stay far below the full-label raster size.
	if len(out) > 80000 {
		t.Fatalf("native ZPL is too large: %d bytes", len(out))
	}
	if !bytes.Contains(out, []byte("^GFA,")) {
		t.Fatal("expected raster fallback for Vietnamese text")
	}
}

func TestRenderTSPL(t *testing.T) {
	profile := Profile{
		ID: "test", Protocol: "tspl", Address: "127.0.0.1:9100",
		DPI: 203, Darkness: 8, Speed: 4,
	}
	out, err := Render(label.SampleTemplate(), profile, 3)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(out)
	for _, want := range []string{"SIZE", "GAP", "CLS", "BITMAP", "PRINT 1,3"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in TSPL", want)
		}
	}
}

func TestRenderZPLRasterMode(t *testing.T) {
	p := DefaultProfiles()[2]
	if p.Mode != "raster" {
		t.Fatalf("profile mode = %q", p.Mode)
	}
	out, err := Render(label.SampleTemplate(), p, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if len(out) < 200000 {
		t.Fatalf("expected full raster, got %d bytes", len(out))
	}
	if !strings.Contains(string(out), "^GFA,") {
		t.Fatal("missing ^GFA")
	}
}

func TestRenderZPL600DPI(t *testing.T) {
	p := Profile{
		ID: "test-600", Protocol: "zpl", Mode: "raster",
		Address: "127.0.0.1:9100", DPI: 600, Darkness: 15, Speed: 4,
	}
	out, err := Render(label.SampleTemplate(), p, 1)
	if err != nil {
		t.Fatalf("Render 600 dpi: %v", err)
	}
	s := string(out)
	for _, want := range []string{"^XA", "^PW2362", "^LL3543", "^GFA,", "^XZ"} {
		if !strings.Contains(s, want) {
			t.Fatalf("600 dpi ZPL missing %q", want)
		}
	}
}

func TestRenderTSPLNativeSimple(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30},
		DPI:  203,
		Elements: []label.Element{
			{ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8, Text: "HELLO",
				Style: label.Style{FontSizePt: 10, Color: "#111827"}},
			{ID: "b", Type: label.ElementBarcode, X: 3, Y: 12, W: 44, H: 14,
				Barcode: &label.Barcode{Symbology: "code128", Data: "SLD-0001", ShowText: true},
				Style:   label.Style{Color: "#000000"}},
		},
	}
	profile := Profile{ID: "t", Protocol: "tspl", Address: "127.0.0.1:9100", DPI: 203, Darkness: 8, Speed: 4}
	out, err := Render(tpl, profile, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(out)
	for _, want := range []string{"TEXT ", "BARCODE ", "PRINT 1,1"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in native TSPL:\n%s", want, s)
		}
	}
	if strings.Contains(s, "BITMAP ") {
		t.Fatal("unexpected raster fallback")
	}
}

func TestInvertBits(t *testing.T) {
	got := invertBits([]byte{0x00, 0xFF, 0xAA})
	want := []byte{0xFF, 0x00, 0x55}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("byte %d = %02x, want %02x", i, got[i], want[i])
		}
	}
}

func TestRenderRejectsBadCopies(t *testing.T) {
	_, err := Render(label.SampleTemplate(), DefaultProfiles()[0], 0)
	if err == nil {
		t.Fatal("expected error for zero copies")
	}
}

func TestNativeSkipsHiddenGroup(t *testing.T) {
	tpl := &label.Template{
		Size:   label.Size{WidthMM: 50, HeightMM: 30},
		DPI:    203,
		Groups: []label.Group{{ID: "g1", Name: "Parts", Hidden: true}},
		Elements: []label.Element{
			{ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8, Text: "HIDDEN",
				GroupID: "g1", Style: label.Style{FontSizePt: 10, Color: "#111827"}},
		},
	}
	profile := Profile{ID: "t", Protocol: "zpl", Address: "127.0.0.1:9100", DPI: 203, Darkness: 15, Speed: 4}
	out, err := Render(tpl, profile, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(string(out), "HIDDEN") {
		t.Fatalf("hidden group text was encoded:\n%s", out)
	}
	tpl.Groups[0].Hidden = false
	out, err = Render(tpl, profile, 1)
	if err != nil {
		t.Fatalf("Render visible: %v", err)
	}
	if !strings.Contains(string(out), "HIDDEN") {
		t.Fatal("visible group text missing from native job")
	}
}

func TestNativeFallsBackForComplexShapes(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30},
		DPI:  203,
		Elements: []label.Element{
			{ID: "star", Type: label.ElementRect, Shape: "star", X: 3, Y: 3, W: 20, H: 16,
				Style: label.Style{Fill: "#111827", Stroke: "#111827", StrokeWidthMM: 0.4}},
			{ID: "dash", Type: label.ElementRect, X: 28, Y: 3, W: 16, H: 16,
				Style: label.Style{Fill: "#ffffff", Stroke: "#111827", StrokeWidthMM: 0.4, LineStyle: "dash"}},
		},
	}
	profile := Profile{ID: "t", Protocol: "zpl", Address: "127.0.0.1:9100", DPI: 203, Darkness: 15, Speed: 4}
	out, err := Render(tpl, profile, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(string(out), "^GFA,") {
		t.Fatal("expected raster fallback for complex shapes")
	}
}
