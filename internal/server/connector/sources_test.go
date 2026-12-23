package connector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestPreviewCSVAndJSON(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(csvPath, []byte("id,name,qty\n1,Widget,10\n2,Bolt,007\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err := RunPreview(ctx, Config{Kind: "csv", Path: csvPath}, "", 10)
	if err != nil {
		t.Fatalf("csv preview: %v", err)
	}
	if len(preview.Columns) != 3 || preview.RowCount != 2 {
		t.Fatalf("csv preview = %+v", preview)
	}
	if preview.Rows[1]["qty"] != "007" {
		t.Fatalf("leading zero lost: %+v", preview.Rows[1])
	}

	jsonPath := filepath.Join(dir, "data.json")
	raw := `{"data":{"items":[{"id":1,"name":"A"},{"id":2,"name":"B"}]}}`
	if err := os.WriteFile(jsonPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err = RunPreview(ctx, Config{Kind: "json", Path: jsonPath, Options: map[string]any{"jsonPath": "data.items"}}, "", 10)
	if err != nil {
		t.Fatalf("json preview: %v", err)
	}
	if len(preview.Columns) != 2 || preview.RowCount != 2 || preview.Rows[0]["name"] != "A" {
		t.Fatalf("json preview = %+v", preview)
	}
}

func TestPreviewXLSX(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.xlsx")
	book := excelize.NewFile()
	sheet := book.GetSheetName(0)
	rows := [][]any{{"id", "name"}, {1, "Widget"}, {2, "Bolt"}}
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := book.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = book.Close()
	preview, err := RunPreview(context.Background(), Config{Kind: "xlsx", Path: path}, "", 10)
	if err != nil {
		t.Fatalf("xlsx preview: %v", err)
	}
	if len(preview.Columns) != 2 || preview.RowCount != 2 || preview.Rows[1]["name"] != "Bolt" {
		t.Fatalf("xlsx preview = %+v", preview)
	}
}

func TestHTTPConnectorPreviewAndTest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/rows" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"rows": []map[string]any{{"id": 1, "name": "A"}, {"id": 2, "name": "B"}}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	cfg := Config{Kind: "http", Host: server.URL, Path: "/api/rows", Options: map[string]any{"jsonPath": "data.rows"}}
	if err := Test(context.Background(), cfg); err != nil {
		t.Fatalf("http test: %v", err)
	}
	preview, err := RunPreview(context.Background(), cfg, "", 10)
	if err != nil {
		t.Fatalf("http preview: %v", err)
	}
	if preview.RowCount != 2 || preview.Rows[1]["name"] != "B" {
		t.Fatalf("http preview = %+v", preview)
	}
}

func TestSidecarPreviewAndTest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/preview":
			_ = json.NewEncoder(w).Encode(Preview{
				Columns: []Column{{Name: "id", Type: "int"}, {Name: "name", Type: "string"}},
				Rows:    []map[string]any{{"id": 1, "name": "A"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := Config{Kind: "sidecar", Host: server.URL}
	if err := Test(context.Background(), cfg); err != nil {
		t.Fatalf("sidecar test: %v", err)
	}
	preview, err := RunPreview(context.Background(), cfg, "", 10)
	if err != nil {
		t.Fatalf("sidecar preview: %v", err)
	}
	if preview.RowCount != 1 || preview.Rows[0]["name"] != "A" || preview.Fingerprint == "" {
		t.Fatalf("sidecar preview = %+v", preview)
	}
}

func TestSidecarAuthAndParams(t *testing.T) {
	var gotAuth string
	var gotParams map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/preview":
			gotAuth = r.Header.Get("Authorization")
			var body struct {
				Params map[string]string `json:"params"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotParams = body.Params
			_ = json.NewEncoder(w).Encode(Preview{
				Columns: []Column{{Name: "sku", Type: "string"}},
				Rows:    []map[string]any{{"sku": body.Params["sku"]}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := Config{
		Kind: "sidecar", Host: server.URL, Password: "secret-token",
		Options: map[string]any{"auth": "bearer"},
	}
	preview, err := RunPreviewParams(context.Background(), cfg, "stock_lots", 10, map[string]string{"sku": "SKU-1001"})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("auth header = %q", gotAuth)
	}
	if gotParams["sku"] != "SKU-1001" {
		t.Fatalf("params = %#v", gotParams)
	}
	if preview.RowCount != 1 || preview.Rows[0]["sku"] != "SKU-1001" {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPreviewMaterializedAccessSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "access.snapshot.json")
	snapshot := `[{"id":1,"customer":"ACME","product":"Chair"},{"id":2,"customer":"Globex","product":"Table"}]`
	if err := os.WriteFile(path, []byte(snapshot), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Kind: "access", Path: path,
		Options: map[string]any{"materialized": true, "jsonPath": "ignored.path", "fileName": "sample.mdb"},
	}
	if err := Test(context.Background(), cfg); err != nil {
		t.Fatalf("materialized access test: %v", err)
	}
	preview, err := RunPreview(context.Background(), cfg, "", 10)
	if err != nil {
		t.Fatalf("materialized access preview: %v", err)
	}
	if preview.RowCount != 2 || preview.Rows[1]["customer"] != "Globex" {
		t.Fatalf("materialized access preview = %+v", preview)
	}
	if _, err := RunPreview(context.Background(), Config{Kind: "access", Path: path}, "", 10); err == nil {
		t.Fatal("raw access path without snapshot should return an explicit error")
	}
}
