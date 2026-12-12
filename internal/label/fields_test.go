package label

import "testing"

func TestResolveTextPlaceholders(t *testing.T) {
	data := map[string]any{"asset_tag": "IT-0001", "ram_gb": 16, "owner": "Nguyễn Văn A", "blank": nil}
	cases := map[string]string{
		"Asset {{asset_tag}}":            "Asset IT-0001",
		"{{ asset_tag }} / {{ram_gb}}GB": "IT-0001 / 16GB",
		"{{OWNER}}":                      "Nguyễn Văn A",
		"missing {{nope}}":               "missing {{nope}}",
		"empty {{blank}}":                "empty ",
		"no tokens":                      "no tokens",
	}
	for input, want := range cases {
		if got := ResolveText(input, data); got != want {
			t.Errorf("ResolveText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolveRichTextRunsKeepFormatting(t *testing.T) {
	tpl := &Template{Elements: []Element{{
		ID: "rich", Type: ElementRichText,
		Runs: []TextRun{
			{Text: "Serial: ", Bold: true, Color: "#0f766e"},
			{Text: "{{serial}}", Color: "#111827"},
			{Text: " / ", Bold: true},
			{Text: "{{hostname}}"},
		},
	}}}
	got := ResolveData(tpl, map[string]any{"serial": "SN-1", "hostname": "PC-01"})
	runs := got.Elements[0].Runs
	if len(runs) != 4 {
		t.Fatalf("runs = %#v", runs)
	}
	if runs[0].Text != "Serial: " || !runs[0].Bold || runs[0].Color != "#0f766e" {
		t.Fatalf("first run formatting lost: %#v", runs[0])
	}
	if runs[1].Text != "SN-1" || runs[1].Color != "#111827" {
		t.Fatalf("second run = %#v", runs[1])
	}
	if runs[3].Text != "PC-01" {
		t.Fatalf("fourth run = %#v", runs[3])
	}
	if got.Elements[0].Text != "Serial: SN-1 / PC-01" {
		t.Fatalf("text = %q", got.Elements[0].Text)
	}
}

func TestResolveTablePlaceholders(t *testing.T) {
	tpl := &Template{Elements: []Element{{
		ID: "tbl", Type: ElementTable,
		Table: &Table{
			Columns: []float64{20, 40},
			Rows: []TableRow{
				{HeightMM: 5, Cells: []TableCell{{Text: "SPEC"}, {Text: "VALUE"}}},
				{HeightMM: 5, Cells: []TableCell{{Text: "Owner"}, {Text: "{{owner}}"}}},
				{HeightMM: 5, Cells: []TableCell{{Text: "Serial"}, {Runs: []TextRun{{Text: "SN {{serial}}", Bold: true}}}}},
				{HeightMM: 5, Cells: []TableCell{{Binding: &Binding{Field: "model"}}}},
			},
		},
	}}}
	got := ResolveData(tpl, map[string]any{"owner": "An", "serial": "S-9", "model": "Latitude"})
	rows := got.Elements[0].Table.Rows
	if rows[1].Cells[1].Text != "An" {
		t.Fatalf("owner cell = %#v", rows[1].Cells[1])
	}
	if rows[2].Cells[1].Text != "SN S-9" || len(rows[2].Cells[1].Runs) != 1 || !rows[2].Cells[1].Runs[0].Bold {
		t.Fatalf("serial cell = %#v", rows[2].Cells[1])
	}
	if rows[3].Cells[0].Text != "Latitude" {
		t.Fatalf("bound cell = %#v", rows[3].Cells[0])
	}
}

func TestResolveBarcodePlaceholder(t *testing.T) {
	tpl := &Template{Elements: []Element{{
		ID: "qr", Type: ElementBarcode,
		Barcode: &Barcode{Symbology: "qr", Data: "{{asset_tag}}"},
	}}}
	got := ResolveData(tpl, map[string]any{"asset_tag": "IT-42"})
	if got.Elements[0].Barcode.Data != "IT-42" {
		t.Fatalf("barcode = %#v", got.Elements[0].Barcode)
	}
}

func TestResolveElementBindingKeepsFirstRunStyle(t *testing.T) {
	tpl := &Template{Elements: []Element{{
		ID: "t", Type: ElementRichText, Text: "{{name}}",
		Binding: &Binding{Field: "name"},
		Runs:    []TextRun{{Text: "old", Bold: true, Color: "#ff0000"}, {Text: " more"}},
	}}}
	got := ResolveData(tpl, map[string]any{"name": "New"})
	runs := got.Elements[0].Runs
	if len(runs) != 1 || runs[0].Text != "New" || !runs[0].Bold || runs[0].Color != "#ff0000" {
		t.Fatalf("runs = %#v", runs)
	}
}
