package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/store"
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

func TestConnectorAccessMaterializedSnapshotAndFileDownload(t *testing.T) {
	ts, _ := newTestServer(t)
	upload := func(name string, data []byte) (int, []byte) {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		part, _ := mw.CreateFormFile("file", name)
		_, _ = part.Write(data)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.url+"/api/v1/connectors/files", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-CSRF-Token", ts.csrf)
		resp, err := ts.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	accessBytes := []byte("fake-access-database")
	status, raw := upload("legacy.mdb", accessBytes)
	if status != http.StatusCreated {
		t.Fatalf("upload mdb: %d %s", status, raw)
	}
	var source connectorFileResponse
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if source.MIME != "application/x-msaccess" || !strings.HasPrefix(source.Path, "asset:") {
		t.Fatalf("unexpected mdb upload response: %+v", source)
	}
	resp, downloaded := ts.request(t, http.MethodGet, "/api/v1/connectors/files/"+source.AssetID, nil, false)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(downloaded, accessBytes) {
		t.Fatalf("download mdb source: %d %s", resp.StatusCode, downloaded)
	}

	snapshot := []byte(`[{"id":1,"name":"Alpha"},{"id":2,"name":"Beta"}]`)
	status, raw = upload("legacy.snapshot.json", snapshot)
	if status != http.StatusCreated {
		t.Fatalf("upload snapshot: %d %s", status, raw)
	}
	var snap connectorFileResponse
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	resp, data := ts.request(t, http.MethodPost, "/api/v1/connectors", map[string]any{
		"name": "Access snapshot", "kind": "access", "path": snap.Path, "status": "active",
		"options": map[string]any{
			"materialized": true, "sourcePath": source.Path, "sourceAssetId": source.AssetID,
			"fileName": "legacy.mdb", "tableMode": "join", "tableLabel": "joined orders + customers",
			"join": map[string]any{"baseTable": "orders", "joins": []any{}},
		},
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create access connector: %d %s", resp.StatusCode, data)
	}
	var con store.Connector
	if err := json.Unmarshal(data, &con); err != nil {
		t.Fatal(err)
	}
	if con.Kind != "access" || con.Options["tableLabel"] != "joined orders + customers" {
		t.Fatalf("unexpected access connector: %+v", con)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/preview",
		map[string]any{"query": "", "limit": 10}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview access connector: %d %s", resp.StatusCode, data)
	}
	var preview struct {
		RowCount int              `json:"rowCount"`
		Rows     []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.RowCount != 2 || preview.Rows[1]["name"] != "Beta" {
		t.Fatalf("unexpected access preview: %s", data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/connectors/"+con.ID+"/test", map[string]any{}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("test access connector: %d %s", resp.StatusCode, data)
	}
}
