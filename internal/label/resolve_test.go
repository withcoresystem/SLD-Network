package label

import "testing"

func TestResolveData(t *testing.T) {
	tpl := &Template{
		Elements: []Element{
			{ID: "t", Type: ElementText, Text: "static", Binding: &Binding{Field: "customer"}},
			{ID: "b", Type: ElementBarcode, Text: "", Barcode: &Barcode{Symbology: "code128", Data: "static"}, Binding: &Binding{Field: "order"}},
			{ID: "x", Type: ElementText, Text: "unchanged"},
		},
	}
	out := ResolveData(tpl, map[string]any{"customer": "Nguyễn Văn A", "order": "SO-001"})
	if out.Elements[0].Text != "Nguyễn Văn A" {
		t.Fatalf("text = %q", out.Elements[0].Text)
	}
	if out.Elements[1].Barcode.Data != "SO-001" {
		t.Fatalf("barcode = %q", out.Elements[1].Barcode.Data)
	}
	if out.Elements[2].Text != "unchanged" {
		t.Fatalf("unbound text changed")
	}
	if tpl.Elements[0].Text != "static" {
		t.Fatal("source template mutated")
	}
}
