package render

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestRenderRichTextRuns(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 60, HeightMM: 30},
		DPI:  203,
		Elements: []label.Element{{
			ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 56, H: 26,
			Text: "H2O Bold normal",
			Style: label.Style{
				FontFamily: "Noto Sans", FontSizePt: 10, Color: "#111827", LineSpacing: 1.4,
			},
			Runs: []label.TextRun{
				{Text: "H", Bold: true, Underline: true, Highlight: "#fef08a"},
				{Text: "2", Subscript: true, Strikethrough: true},
				{Text: "O "},
				{Text: "x", Superscript: true},
				{Text: "2", Superscript: true},
				{Text: " normal\nsecond line", Color: "#0f766e"},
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
		t.Fatal("rich text rendered nothing")
	}
}

func TestRenderListPrefixRuns(t *testing.T) {
	render := func(runs []label.TextRun) []byte {
		tpl := &label.Template{
			Size: label.Size{WidthMM: 60, HeightMM: 30}, DPI: 203,
			Elements: []label.Element{{
				ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 56, H: 26,
				Runs:  runs,
				Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 10, Color: "#111827"},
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
			t.Fatal("list text rendered nothing")
		}
		return res.PNG
	}

	base := []label.TextRun{{Text: "Alpha\nBeta"}}
	bulleted := []label.TextRun{
		{Text: "• "}, {Text: "Alpha"}, {Text: "\n"},
		{Text: "• "}, {Text: "Beta"},
	}
	numbered := []label.TextRun{
		{Text: "1. "}, {Text: "Alpha"}, {Text: "\n"},
		{Text: "2. "}, {Text: "Beta"},
	}
	if bytes.Equal(render(base), render(bulleted)) {
		t.Fatal("bullet prefixes did not change rendered output")
	}
	if bytes.Equal(render(base), render(numbered)) {
		t.Fatal("number prefixes did not change rendered output")
	}
}

func TestRenderItalicDiffers(t *testing.T) {
	render := func(italic bool) []byte {
		tpl := &label.Template{
			Size: label.Size{WidthMM: 40, HeightMM: 20}, DPI: 203,
			Elements: []label.Element{{
				ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 36, H: 10,
				Runs:  []label.TextRun{{Text: "Italic sample", Italic: italic, Bold: true}},
				Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 12, Color: "#111827"},
			}},
		}
		res, err := RenderPNG(tpl, Options{})
		if err != nil {
			t.Fatalf("RenderPNG: %v", err)
		}
		return res.PNG
	}
	if bytes.Equal(render(false), render(true)) {
		t.Fatal("italic run produced identical output")
	}
}
