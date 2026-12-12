package label

import "testing"

func TestCloneGroups(t *testing.T) {
	tpl := SampleTemplate()
	tpl.Groups = []Group{{ID: "g1", Name: "Parts"}}
	tpl.Elements[0].GroupID = "g1"

	clone := tpl.Clone()
	clone.Groups[0].Name = "Changed"
	clone.Elements[0].GroupID = "g2"

	if tpl.Groups[0].Name != "Parts" {
		t.Fatalf("original group mutated: %#v", tpl.Groups[0])
	}
	if tpl.Elements[0].GroupID != "g1" {
		t.Fatalf("original element group mutated: %q", tpl.Elements[0].GroupID)
	}
	if g := clone.GroupByID("g1"); g == nil || g.Name != "Changed" {
		t.Fatalf("clone group = %#v", g)
	}
	if clone.HiddenGroups()["g1"] {
		t.Fatal("group should not be hidden")
	}
	clone.Groups[0].Hidden = true
	if !clone.HiddenGroups()["g1"] {
		t.Fatal("expected hidden group")
	}
	if tpl.HiddenGroups()["g1"] {
		t.Fatal("original group should not be hidden")
	}
}
