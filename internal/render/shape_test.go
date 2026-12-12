package render

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderShapes(t *testing.T) {
	shapes := []string{
		"rect", "roundRect", "ellipse", "triangle", "rightTriangle", "diamond",
		"pentagon", "hexagon", "octagon", "star", "arrowRight", "arrowLeft",
		"arrowUp", "arrowDown", "parallelogram", "trapezoid", "cross", "cylinder",
	}
	for _, shape := range shapes {
		t.Run(shape, func(t *testing.T) {
			tpl := &label.Template{
				Size: label.Size{WidthMM: 30, HeightMM: 20},
				DPI:  203,
				Elements: []label.Element{{
					ID: "s", Type: label.ElementRect, Shape: shape,
					X: 3, Y: 3, W: 24, H: 14,
					Style: label.Style{Fill: "#000000", Stroke: "#000000", StrokeWidthMM: 0.3},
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
			if !hasInk(img) {
				t.Fatalf("shape %q rendered nothing", shape)
			}
		})
	}
}

func TestRenderLineStylesAndArrows(t *testing.T) {
	for _, style := range []string{"solid", "dash", "dot", "dashdot"} {
		t.Run(style, func(t *testing.T) {
			tpl := &label.Template{
				Size: label.Size{WidthMM: 40, HeightMM: 20},
				DPI:  203,
				Elements: []label.Element{{
					ID: "l", Type: label.ElementLine, X: 4, Y: 4, W: 30, H: 12,
					Style: label.Style{
						Stroke: "#000000", StrokeWidthMM: 0.4,
						LineStyle: style, StartArrow: "circle", EndArrow: "triangle",
					},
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
			if !hasInk(img) {
				t.Fatalf("line style %q rendered nothing", style)
			}
		})
	}
}

func TestListFontsIncludesEmbedded(t *testing.T) {
	fonts := ListFonts()
	if len(fonts) == 0 || fonts[0] != "Noto Sans" {
		t.Fatalf("fonts = %#v", fonts)
	}
}

func TestShapesRenderStrokeWithFill(t *testing.T) {
	shapes := []string{"triangle", "diamond", "pentagon", "hexagon", "star", "arrowRight", "cylinder", "cross"}
	for _, shape := range shapes {
		t.Run(shape, func(t *testing.T) {
			tpl := &label.Template{
				Size: label.Size{WidthMM: 30, HeightMM: 20},
				DPI:  203,
				Elements: []label.Element{{
					ID: "s", Type: label.ElementRect, Shape: shape,
					X: 3, Y: 3, W: 24, H: 14,
					Style: label.Style{Fill: "#ffffff", Stroke: "#000000", StrokeWidthMM: 0.6},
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
			if !hasInk(img) {
				t.Fatalf("shape %q has fill but no stroke", shape)
			}
		})
	}
}

func TestListFontsUnique(t *testing.T) {
	fonts := ListFonts()
	seen := map[string]bool{}
	for _, font := range fonts {
		key := strings.ToLower(font)
		if seen[key] {
			t.Fatalf("duplicate font family %q", font)
		}
		seen[key] = true
	}
}
