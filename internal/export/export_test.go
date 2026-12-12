package export

import (
	"bytes"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func testTemplate() *label.Template {
	return &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30}, DPI: 203,
		Elements: []label.Element{{
			ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8,
			Text: "SLD-000123", Style: label.Style{FontSizePt: 10, Color: "#111827"},
		}},
	}
}

func TestPageBytesFormats(t *testing.T) {
	tpl := testTemplate()
	cases := []struct {
		format string
		magic  []byte
	}{
		{"png", []byte{0x89, 'P', 'N', 'G'}},
		{"jpeg", []byte{0xFF, 0xD8}},
		{"pdf", []byte("%PDF")},
		{"svg", []byte("<?xml")},
	}
	for _, tc := range cases {
		t.Run(tc.format, func(t *testing.T) {
			raw, ext, err := PageBytes(tpl, map[string]any{}, tc.format, 0, 203)
			if err != nil {
				t.Fatalf("PageBytes: %v", err)
			}
			if !bytes.HasPrefix(raw, tc.magic) {
				t.Fatalf("%s output does not start with %q: %x", tc.format, tc.magic, raw[:min(len(raw), 8)])
			}
			if ext == "" || len(raw) < 32 {
				t.Fatalf("invalid output ext=%q len=%d", ext, len(raw))
			}
		})
	}
}

func TestPageBytesRejectsUnknownFormat(t *testing.T) {
	if _, _, err := PageBytes(testTemplate(), nil, "webp", 0, 203); err == nil {
		t.Fatal("expected unsupported format error")
	}
}
