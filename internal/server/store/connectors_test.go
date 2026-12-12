package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestConnectorOptionsAndAssetPath(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	asset, err := st.SaveAsset(ctx, "connector_file", "text/csv", []byte("id,name\n1,A\n"), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreateConnector(ctx, ConnectorInput{
		Name: "CSV source", Kind: "csv", Path: "asset:" + asset.ID,
		Status: "active", Options: map[string]any{"delimiter": ";", "fileName": "data.csv"},
	}, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatalf("create connector: %v", err)
	}
	if item.Options["delimiter"] != ";" || item.Options["fileName"] != "data.csv" {
		t.Fatalf("options not stored: %+v", item.Options)
	}
	cfg, _, err := st.ConnectorConfig(ctx, item.ID)
	if err != nil {
		t.Fatalf("connector config: %v", err)
	}
	if cfg.Path == "asset:"+asset.ID || !filepath.IsAbs(cfg.Path) {
		t.Fatalf("asset path was not resolved: %q", cfg.Path)
	}
	if raw, err := os.ReadFile(cfg.Path); err != nil || len(raw) == 0 {
		t.Fatalf("resolved asset is not readable: %v", err)
	}
	if cfg.Options["delimiter"] != ";" {
		t.Fatalf("config options not loaded: %+v", cfg.Options)
	}
}
