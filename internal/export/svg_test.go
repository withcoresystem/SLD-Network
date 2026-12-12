package export

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestSVGAndOutlinedText(t *testing.T) {
	tpl := label.SampleTemplate()
	data := map[string]any{"asset_tag": "A-1"}
	plain, err := SVG(tpl, data, 0)
	if err != nil {
		t.Fatal(err)
	}
	text := string(plain)
	if !strings.Contains(text, "<svg") || !strings.Contains(text, "<text") || !strings.Contains(text, "</svg>") {
		t.Fatalf("plain SVG missing expected content")
	}
	var root struct{ XMLName xml.Name }
	if err := xml.Unmarshal(plain, &root); err != nil || root.XMLName.Local != "svg" {
		t.Fatalf("plain SVG invalid XML: %v %q", err, root.XMLName.Local)
	}
	outlined, err := SVGOutlined(tpl, data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(outlined), "<text") || !strings.Contains(string(outlined), "<path") {
		t.Fatalf("outlined SVG should use paths, not text")
	}
	if err := xml.Unmarshal(outlined, &root); err != nil || root.XMLName.Local != "svg" {
		t.Fatalf("outlined SVG invalid XML: %v", err)
	}
}
