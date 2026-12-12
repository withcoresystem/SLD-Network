package render

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestCJKFallbackFamilies(t *testing.T) {
	cases := []string{"한국어", "中文", "日本語", "繁體中文", "Tiếng Việt"}
	for _, text := range cases {
		if !containsCJK(text) {
			if text == "Tiếng Việt" {
				continue
			}
			t.Errorf("containsCJK(%q) = false", text)
			continue
		}
		if _, err := fontFaceForText("Noto Sans", false, false, 14, text); err != nil {
			t.Errorf("fontFaceForText(%q): %v", text, err)
		}
	}
	if !containsCJK("한국어 中文 日本語 繁體中文") {
		t.Fatal("mixed CJK text not detected")
	}
}

func TestRenderCJKText(t *testing.T) {
	cases := []string{
		"한국어 라벨",
		"中文标签",
		"日本語ラベル",
		"繁體中文標籤",
		"Tiếng Việt",
		"한국어 中文 日本語 繁體中文 · Tiếng Việt",
	}
	for _, text := range cases {
		tpl := &label.Template{
			Size: label.Size{WidthMM: 80, HeightMM: 30},
			DPI:  203,
			Elements: []label.Element{{
				ID: "t", Type: label.ElementText, X: 2, Y: 2, W: 76, H: 26,
				Text:  text,
				Style: label.Style{FontFamily: "Noto Sans", FontSizePt: 14, Color: "#111827"},
			}},
		}
		res, err := RenderPNG(tpl, Options{})
		if err != nil {
			t.Fatalf("RenderPNG(%q): %v", text, err)
		}
		img, err := png.Decode(bytes.NewReader(res.PNG))
		if err != nil {
			t.Fatalf("decode(%q): %v", text, err)
		}
		if !hasInk(img) {
			t.Fatalf("CJK text %q rendered nothing", text)
		}
	}
}
