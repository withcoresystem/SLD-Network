package label

import (
	"testing"
	"time"
)

func TestDynamicTokens(t *testing.T) {
	tpl := &Template{
		Size:   Size{WidthMM: 60, HeightMM: 40},
		DPI:    203,
		Serial: &SerialSettings{Start: 100, Step: 2, Padding: 3},
		Elements: []Element{{
			ID: "t", Type: ElementText, X: 2, Y: 2, W: 56, H: 10,
			Text:  "SN-{{serial:5}} · {{date:DD/MM/YYYY}} {{time:HH:mm}}",
			Style: Style{FontSizePt: 10, Color: "#111827"},
		}},
	}
	now := time.Date(2026, 12, 4, 9, 7, 5, 0, time.UTC)
	got := ResolveDataAt(tpl, nil, ResolveOptions{Index: 2, Now: now})
	if got.Elements[0].Text != "SN-00104 · 04/12/2026 09:07" {
		t.Fatalf("text = %q", got.Elements[0].Text)
	}
}

func TestDynamicTokensPreferDatasetColumn(t *testing.T) {
	tpl := &Template{Elements: []Element{{
		ID: "t", Type: ElementText, X: 0, Y: 0, W: 40, H: 8,
		Text: "{{serial}} / {{date}}",
	}}}
	got := ResolveData(tpl, map[string]any{"serial": "ABC", "date": "2020-01-01"})
	if got.Elements[0].Text != "ABC / 2020-01-01" {
		t.Fatalf("text = %q", got.Elements[0].Text)
	}
}

func TestSerialInTableRuns(t *testing.T) {
	tpl := &Template{
		Serial: &SerialSettings{Start: 7, Step: 1, Padding: 2},
		Elements: []Element{{
			ID: "tbl", Type: ElementTable, X: 0, Y: 0, W: 40, H: 20,
			Table: &Table{
				Columns: []float64{40}, Rows: []TableRow{{HeightMM: 20, Cells: []TableCell{{
					Runs: []TextRun{{Text: "No {{serial}}"}},
				}}}},
			},
		}},
	}
	got := ResolveDataAt(tpl, nil, ResolveOptions{Index: 4})
	cell := got.Elements[0].Table.Rows[0].Cells[0]
	if cell.Text != "No 11" {
		t.Fatalf("cell = %q", cell.Text)
	}
}
