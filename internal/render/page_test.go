package render

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderPageGrid(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30},
		DPI:  203,
		Layout: &label.Layout{
			Media: "custom", MediaWidthMM: 120, MediaHeightMM: 80,
			Margin:  label.Margin{Top: 5, Right: 5, Bottom: 5, Left: 5},
			Columns: 2, Rows: 2, GapXMM: 2, GapYMm: 2,
		},
		Elements: []label.Element{{
			ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 40, H: 8, Text: "HELLO",
			Style: label.Style{FontSizePt: 10, Color: "#111827"},
		}},
	}
	res, err := RenderPagePNG(tpl, PageOptions{Data: []map[string]any{{}}, Repeat: true, Guides: true})
	if err != nil {
		t.Fatalf("RenderPagePNG: %v", err)
	}
	if res.WidthPx != 959 || res.HeightPx != 639 {
		t.Fatalf("page size = %dx%d", res.WidthPx, res.HeightPx)
	}
	if res.Columns != 2 || res.Rows != 2 {
		t.Fatalf("grid = %dx%d", res.Columns, res.Rows)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !hasInk(img) {
		t.Fatal("page has no ink")
	}
}
