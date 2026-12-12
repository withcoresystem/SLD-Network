package render

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderTable(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 80, HeightMM: 40},
		DPI:  203,
		Elements: []label.Element{{
			ID: "t", Type: label.ElementTable, X: 5, Y: 5, W: 70, H: 30,
			Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 8, Color: "#111827"},
			Table: &label.Table{
				Columns:       []float64{20, 25, 25},
				BorderColor:   "#111827",
				BorderWidthMM: 0.2,
				CellPaddingMM: 1,
				HeaderRows:    1,
				Rows: []label.TableRow{
					{HeightMM: 10, Cells: []label.TableCell{{Text: "Item", Bold: true}, {Text: "Qty", Bold: true}, {Text: "Price", Bold: true}}},
					{HeightMM: 10, Cells: []label.TableCell{{Text: "Widget"}, {Text: "2"}, {Text: "10.00"}}},
					{HeightMM: 10, Cells: []label.TableCell{{Text: "Gadget"}, {Text: "1"}, {Text: "25.00"}}},
				},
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
		t.Fatal("table rendered nothing")
	}
}

func TestTableCellStylePrecedence(t *testing.T) {
	el := label.Element{
		Style: label.Style{Align: "left", VerticalAlign: "top", FontSizePt: 7},
		Table: &label.Table{
			HeaderAlign:         "center",
			HeaderVerticalAlign: "bottom",
			DataAlign:           "right",
			DataVerticalAlign:   "top",
		},
	}
	header := tableCellStyle(el, label.TableCell{Text: "H"}, true)
	if header.Align != "center" || header.VerticalAlign != "bottom" || !header.Bold {
		t.Fatalf("header style = %#v", header)
	}
	data := tableCellStyle(el, label.TableCell{Text: "D"}, false)
	if data.Align != "right" || data.VerticalAlign != "top" || data.Bold {
		t.Fatalf("data style = %#v", data)
	}
	override := tableCellStyle(el, label.TableCell{Text: "X", Align: "left", VerticalAlign: "middle", FontFamily: "DejaVu Sans", FontSizePt: 9}, false)
	if override.Align != "left" || override.VerticalAlign != "middle" || override.FontFamily != "DejaVu Sans" || override.FontSizePt != 9 {
		t.Fatalf("cell override style = %#v", override)
	}
	plain := tableCellStyle(label.Element{Style: label.Style{Align: "center"}}, label.TableCell{Text: "P"}, false)
	if plain.Align != "center" || plain.VerticalAlign != "middle" || plain.FontSizePt != 8 {
		t.Fatalf("plain style = %#v", plain)
	}
}

func TestTableVerticalAlignmentInk(t *testing.T) {
	const dpi = 203
	for _, va := range []string{"top", "middle", "bottom"} {
		tpl := &label.Template{
			Size: label.Size{WidthMM: 60, HeightMM: 40},
			DPI:  dpi,
			Elements: []label.Element{{
				ID: "t", Type: label.ElementTable, X: 5, Y: 5, W: 50, H: 20,
				Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 12, Color: "#000000", Align: "left"},
				Table: &label.Table{
					Columns:       []float64{50},
					BorderColor:   "#ffffff",
					BorderWidthMM: 0.01,
					CellPaddingMM: 1,
					Rows: []label.TableRow{{
						HeightMM: 20,
						Cells:    []label.TableCell{{Text: "Hg", VerticalAlign: va, Align: "left"}},
					}},
				},
			}},
		}
		res, err := RenderPNG(tpl, Options{DPI: dpi, Transparent: true})
		if err != nil {
			t.Fatalf("%s: RenderPNG: %v", va, err)
		}
		img, err := png.Decode(bytes.NewReader(res.PNG))
		if err != nil {
			t.Fatalf("%s: decode: %v", va, err)
		}
		minY, maxY := inkYRange(img, 45, 195)
		if minY > maxY {
			t.Fatalf("%s: no text ink", va)
		}
		top := int(math.Round((5 + 1) * dpi / 25.4))
		bottom := int(math.Round((25 - 1) * dpi / 25.4))
		center := (top + bottom) / 2
		switch va {
		case "top":
			if minY > top+3 {
				t.Fatalf("top: ink starts at %d, cell top %d", minY, top)
			}
		case "middle":
			if got := (minY + maxY) / 2; got < center-3 || got > center+3 {
				t.Fatalf("middle: ink center %d, cell center %d", got, center)
			}
		case "bottom":
			if maxY < bottom-3 {
				t.Fatalf("bottom: ink ends at %d, cell bottom %d", maxY, bottom)
			}
		}
	}
}

func inkYRange(img image.Image, yMin, yMax int) (int, int) {
	minY, maxY := 1<<30, -1
	b := img.Bounds()
	for y := yMin; y <= yMax && y < b.Dy(); y++ {
		for x := 45; x < b.Dx(); x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a > 0x4000 && r < 0x8000 && g < 0x8000 && bl < 0x8000 {
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	return minY, maxY
}

func TestTableRichTextVerticalAlignmentInk(t *testing.T) {
	const dpi = 203
	for _, va := range []string{"top", "middle", "bottom"} {
		tpl := &label.Template{
			Size: label.Size{WidthMM: 60, HeightMM: 40},
			DPI:  dpi,
			Elements: []label.Element{{
				ID: "t", Type: label.ElementTable, X: 5, Y: 5, W: 50, H: 20,
				Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 12, Color: "#000000", Align: "left"},
				Table: &label.Table{
					Columns:       []float64{50},
					BorderColor:   "#ffffff",
					BorderWidthMM: 0.01,
					CellPaddingMM: 1,
					Rows: []label.TableRow{{
						HeightMM: 20,
						Cells: []label.TableCell{{
							Runs:          []label.TextRun{{Text: "Hg"}},
							VerticalAlign: va,
							Align:         "left",
						}},
					}},
				},
			}},
		}
		res, err := RenderPNG(tpl, Options{DPI: dpi, Transparent: true})
		if err != nil {
			t.Fatalf("%s: RenderPNG: %v", va, err)
		}
		img, err := png.Decode(bytes.NewReader(res.PNG))
		if err != nil {
			t.Fatalf("%s: decode: %v", va, err)
		}
		minY, maxY := inkYRange(img, 45, 195)
		if minY > maxY {
			t.Fatalf("%s: no text ink", va)
		}
		top := int(math.Round((5 + 1) * dpi / 25.4))
		bottom := int(math.Round((25 - 1) * dpi / 25.4))
		center := (top + bottom) / 2
		switch va {
		case "top":
			if minY > top+3 {
				t.Fatalf("top: ink starts at %d, cell top %d", minY, top)
			}
		case "middle":
			if got := (minY + maxY) / 2; got < center-3 || got > center+3 {
				t.Fatalf("middle: ink center %d, cell center %d", got, center)
			}
		case "bottom":
			if maxY < bottom-3 {
				t.Fatalf("bottom: ink ends at %d, cell bottom %d", maxY, bottom)
			}
		}
	}
}
