package print

import (
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestCJKNativePrintUsesRasterFallback(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 80, HeightMM: 40}, DPI: 203,
		Elements: []label.Element{{
			ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 76, H: 14,
			Text:  "한국어 中文 日本語 繁體中文 Tiếng Việt",
			Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 12, Color: "#111827"},
		}},
	}
	cases := []struct {
		protocol string
		marker   string
	}{
		{"zpl", "^GFA"},
		{"tspl", "BITMAP"},
	}
	for _, tc := range cases {
		profile := Profile{
			ID: "test", Protocol: tc.protocol, Mode: "native",
			DPI: 203, Darkness: 10, Speed: 4,
		}
		out, err := Render(tpl, profile, 1)
		if err != nil {
			t.Fatalf("%s: %v", tc.protocol, err)
		}
		if len(out) == 0 || !strings.Contains(string(out), tc.marker) {
			t.Fatalf("%s: expected raster fallback, got %q", tc.protocol, out)
		}
	}
}
