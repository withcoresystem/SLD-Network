package label

import "testing"

func TestResolveDocumentV2AndV3(t *testing.T) {
	_, legacy, err := ResolveDocumentJSON([]byte(`{"schemaVersion":2,"name":"Legacy","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t","type":"text","x":1,"y":1,"w":20,"h":5,"text":"Hi","style":{}}]}`))
	if err != nil {
		t.Fatalf("legacy: %v", err)
	}
	if len(legacy) != 1 || legacy[0].Name != "Page 1" || len(legacy[0].Template.Elements) != 1 {
		t.Fatalf("legacy pages = %+v", legacy)
	}

	_, pages, err := ResolveDocumentJSON([]byte(`{
		"schemaVersion":3,"name":"Multi","size":{"widthMm":50,"heightMm":30},"dpi":203,
		"layout":{"media":"label","orientation":"landscape","columns":1,"rows":1},
		"pages":[
			{"id":"p1","name":"Front","elements":[]},
			{"id":"p2","name":"Back","size":{"widthMm":80,"heightMm":40},"dpi":300,"layout":{"media":"label","orientation":"portrait"},"elements":[]}
		]
	}`))
	if err != nil {
		t.Fatalf("v3: %v", err)
	}
	if len(pages) != 2 || pages[1].Name != "Back" || !pages[1].Overridden {
		t.Fatalf("v3 pages = %+v", pages)
	}
	if pages[1].Template.Size.WidthMM != 80 || pages[1].Template.DPI != 300 {
		t.Fatalf("page override not applied: %+v", pages[1].Template)
	}
	if pages[0].Template.Size.WidthMM != 50 || pages[0].Template.DPI != 203 {
		t.Fatalf("page defaults not inherited: %+v", pages[0].Template)
	}
	if pages[1].Template.Layout.Normalized(pages[1].Template.Size).MediaWidthMM != 80 {
		t.Fatalf("page layout did not normalize to page size: %+v", pages[1].Template.Layout)
	}
}
