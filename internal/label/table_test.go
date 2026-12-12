package label

import "testing"

func TestResolveTableCellsAndClone(t *testing.T) {
	tpl := &Template{
		Size: Size{WidthMM: 50, HeightMM: 30},
		Elements: []Element{{
			ID: "t", Type: ElementTable,
			Table: &Table{
				Columns: []float64{20, 20},
				Rows: []TableRow{{HeightMM: 10, Cells: []TableCell{
					{Text: "static", Binding: &Binding{Field: "name"}},
					{Text: "qty"},
				}}},
			},
		}},
	}
	clone := tpl.Clone()
	clone.Elements[0].Table.Rows[0].Cells[0].Text = "mutated"
	if tpl.Elements[0].Table.Rows[0].Cells[0].Text == "mutated" {
		t.Fatal("table clone shares cells")
	}
	out := ResolveData(tpl, map[string]any{"name": "Widget"})
	cell := out.Elements[0].Table.Rows[0].Cells[0]
	if cell.Text != "Widget" {
		t.Fatalf("resolved cell = %q", cell.Text)
	}
	if tpl.Elements[0].Table.Rows[0].Cells[0].Text == "Widget" {
		t.Fatal("resolve mutated source template")
	}
}
