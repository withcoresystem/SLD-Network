package render

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderHiddenGroup(t *testing.T) {
	tpl := &label.Template{
		Size:   label.Size{WidthMM: 40, HeightMM: 20},
		DPI:    203,
		Groups: []label.Group{{ID: "g1", Name: "Parts", Hidden: true}},
		Elements: []label.Element{{
			ID: "box", Type: label.ElementRect, X: 5, Y: 5, W: 10, H: 10, Z: 1,
			GroupID: "g1", Style: label.Style{Fill: "#000000"},
		}},
	}
	res, err := RenderPNG(tpl, Options{})
	if err != nil {
		t.Fatalf("RenderPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.PNG))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if hasInk(img) {
		t.Fatal("hidden group should not render")
	}

	tpl.Groups[0].Hidden = false
	res, err = RenderPNG(tpl, Options{})
	if err != nil {
		t.Fatalf("RenderPNG visible: %v", err)
	}
	img, _ = png.Decode(bytes.NewReader(res.PNG))
	if !hasInk(img) {
		t.Fatal("visible group should render")
	}
}
