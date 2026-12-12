package api

import (
	"testing"

	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
)

func TestApplyFieldMapColumnsUsesTokenNames(t *testing.T) {
	columns := []connectorpkg.Column{
		{Name: "OrderNo", Type: "string"},
		{Name: "Customer", Type: "string"},
		{Name: "Qty", Type: "number"},
		{Name: "Lot", Type: "string"},
		{Name: "Other", Type: "string"},
	}
	mapping := map[string]string{
		"sku": "OrderNo", "product": "Customer", "qty": "Qty", "lot": "Lot",
	}
	got := applyFieldMapColumns(columns, mapping)
	want := []string{"sku", "product", "qty", "lot", "Other"}
	if len(got) != len(want) {
		t.Fatalf("got %d columns: %+v", len(got), got)
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("column %d = %q, want %q", i, got[i].Name, name)
		}
	}
}

func TestApplyFieldMapRowsKeepTokens(t *testing.T) {
	rows := []map[string]any{{"OrderNo": "A1", "Customer": "ACME"}}
	got := applyFieldMap(rows, map[string]string{"sku": "OrderNo", "product": "Customer"})
	if got[0]["sku"] != "A1" || got[0]["product"] != "ACME" || got[0]["Customer"] != "ACME" {
		t.Fatalf("row=%+v", got[0])
	}
	if rows[0]["sku"] != nil {
		t.Fatal("input rows must not be mutated")
	}
}
