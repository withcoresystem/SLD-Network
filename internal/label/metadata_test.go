package label

import (
	"testing"
	"time"
)

func TestMetadataCloneAndTouch(t *testing.T) {
	tpl := &Template{
		SchemaVersion: 1,
		Metadata: &Metadata{
			Author: "An",
			Tags:   []string{"asset", "it"},
			Custom: map[string]string{"po": "PO-1"},
		},
	}
	cp := tpl.Clone()
	cp.Metadata.Tags[0] = "changed"
	cp.Metadata.Custom["po"] = "PO-2"
	if tpl.Metadata.Tags[0] != "asset" || tpl.Metadata.Custom["po"] != "PO-1" {
		t.Fatal("metadata was not deep-copied")
	}

	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	TouchMetadata(tpl, now)
	if tpl.SchemaVersion != 2 || tpl.Metadata.CreatedAt == "" || tpl.Metadata.ModifiedAt == "" {
		t.Fatalf("metadata/timestamps = %#v schema=%d", tpl.Metadata, tpl.SchemaVersion)
	}
	created := tpl.Metadata.CreatedAt
	TouchMetadata(tpl, now.Add(time.Hour))
	if tpl.Metadata.CreatedAt != created {
		t.Fatal("createdAt was overwritten")
	}
	if tpl.Metadata.ModifiedAt == created {
		t.Fatal("modifiedAt was not updated")
	}
}
