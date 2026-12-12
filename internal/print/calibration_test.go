package print

import (
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestCalibrationCommands(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30}, DPI: 203,
		Elements: []label.Element{{ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8,
			Text: "HELLO", Style: label.Style{FontSizePt: 10, Color: "#111827"}}},
	}
	zpl := Profile{ID: "z", Protocol: "zpl", Mode: "native", DPI: 203, Darkness: 15, Speed: 4,
		OffsetXMM: 2, OffsetYMM: -1, GapMM: 3, MediaType: "blackmark"}
	out, err := Render(tpl, zpl, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"^LH16,-8", "^MNM"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("ZPL missing %q: %s", want, out)
		}
	}

	tspl := Profile{ID: "t", Protocol: "tspl", Mode: "native", DPI: 203, Darkness: 8, Speed: 4,
		OffsetXMM: 2, OffsetYMM: -1, GapMM: 3, MediaType: "blackmark"}
	out, err = Render(tpl, tspl, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"BLINE 3.0 mm,0", "OFFSET 16,-8"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("TSPL missing %q: %s", want, out)
		}
	}
}
