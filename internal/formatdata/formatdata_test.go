package formatdata

import "testing"

func TestApplyCommonFormats(t *testing.T) {
	decimals := 2
	rows := []map[string]any{{
		"name": "  alice  ", "qty": 1234.5, "active": true,
		"date": "2026-12-10T01:30:00Z", "lot": "A1", "sku": "X9", "empty": nil,
	}}
	formats := map[string]FieldFormat{
		"name":   {Type: "string", Trim: true, Case: "upper", Prefix: "C-", MaxLength: 5},
		"qty":    {Type: "number", Decimals: &decimals, Thousands: true, Suffix: " kg"},
		"active": {Type: "boolean", TrueLabel: "Yes", FalseLabel: "No"},
		"date":   {Type: "date", DateInput: "iso", DateFormat: "02/01/2006", Timezone: "Asia/Ho_Chi_Minh"},
		"empty":  {Type: "string", Default: "N/A"},
		"label":  {Type: "concat", Fields: []string{"lot", "sku"}, Separator: "-"},
	}
	out, err := Apply(rows, formats)
	if err != nil {
		t.Fatal(err)
	}
	row := out[0]
	if row["name"] != "C-ALI" {
		t.Fatalf("name=%v", row["name"])
	}
	if row["qty"] != "1,234.50 kg" {
		t.Fatalf("qty=%v", row["qty"])
	}
	if row["active"] != "Yes" || row["empty"] != "N/A" || row["label"] != "A1-X9" {
		t.Fatalf("row=%+v", row)
	}
	if row["date"] != "10/12/2026" {
		t.Fatalf("date=%v", row["date"])
	}
	if rows[0]["name"] != "  alice  " {
		t.Fatal("input rows must not be mutated")
	}
}

func TestValidateRejectsBadRules(t *testing.T) {
	if err := Validate(map[string]FieldFormat{"x": {Type: "eval"}}); err == nil {
		t.Fatal("unknown type should fail")
	}
	if err := Validate(map[string]FieldFormat{"x": {Type: "string", Pattern: "("}}); err == nil {
		t.Fatal("bad regex should fail")
	}
	if err := Validate(map[string]FieldFormat{"x": {Type: "concat"}}); err == nil {
		t.Fatal("concat without fields should fail")
	}
}

func TestDerivedColumns(t *testing.T) {
	extra := DerivedColumns([]string{"sku", "lot"}, map[string]FieldFormat{
		"label": {Type: "concat"}, "sku": {Type: "string"}, "note": {Type: "string"},
	})
	if len(extra) != 2 || extra[0] != "label" || extra[1] != "note" {
		t.Fatalf("extra=%v", extra)
	}
}
