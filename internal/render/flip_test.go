package render

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderFlipChangesOutput(t *testing.T) {
	base := label.Element{
		ID: "a", Type: label.ElementRect, Shape: "arrowRight", X: 5, Y: 5, W: 40, H: 20,
		Style: label.Style{Fill: "#111827", Stroke: "#111827", StrokeWidthMM: 0.3},
	}
	render := func(flip bool) []byte {
		el := base
		el.FlipX = flip
		tpl := &label.Template{
			Size: label.Size{WidthMM: 50, HeightMM: 30}, DPI: 203,
			Elements: []label.Element{el},
		}
		res, err := RenderPNG(tpl, Options{})
		if err != nil {
			t.Fatalf("RenderPNG: %v", err)
		}
		return res.PNG
	}
	a := render(false)
	b := render(true)
	if bytes.Equal(a, b) {
		t.Fatal("flip did not change rendering")
	}
	img, _ := png.Decode(bytes.NewReader(b))
	if !hasInk(img) {
		t.Fatal("flipped shape has no ink")
	}
}
