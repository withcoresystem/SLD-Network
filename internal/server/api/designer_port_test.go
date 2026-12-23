package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

func multiPageContent() json.RawMessage {
	return json.RawMessage(`{
		"schemaVersion": 3,
		"name": "Multi Page",
		"size": { "widthMm": 50, "heightMm": 30 },
		"dpi": 203,
		"layout": { "media": "label", "orientation": "landscape", "columns": 1, "rows": 1 },
		"pages": [
			{
				"id": "pg_front",
				"name": "Front",
				"elements": [
					{ "id": "t1", "type": "text", "x": 2, "y": 2, "w": 40, "h": 8, "text": "Hi {{name}}", "style": { "fontSizePt": 10 } }
				]
			},
			{
				"id": "pg_back",
				"name": "Back",
				"size": { "widthMm": 80, "heightMm": 40 },
				"dpi": 300,
				"elements": [
					{ "id": "b2", "type": "barcode", "x": 2, "y": 2, "w": 60, "h": 16, "barcode": { "symbology": "ean13", "data": "5901234123457" } },
					{ "id": "t2", "type": "text", "x": 2, "y": 22, "w": 60, "h": 8, "text": "Second {{missing}}", "style": { "fontSizePt": 12 } }
				]
			}
		]
	}`)
}

func TestMultiPageValidatePreviewAndExport(t *testing.T) {
	ts, _ := newTestServer(t)
	content := multiPageContent()
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Multi Page", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}

	// Validation walks every page and tags each issue with its page.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/validate", map[string]any{
		"content": content, "data": map[string]any{"other": "x"}, "index": 0,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("validate: %d %s", resp.StatusCode, data)
	}
	var validation struct {
		Issues []struct {
			Code      string `json:"code"`
			PageIndex int    `json:"pageIndex"`
			PageName  string `json:"pageName"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(data, &validation); err != nil {
		t.Fatal(err)
	}
	seenFront, seenBack := false, false
	for _, issue := range validation.Issues {
		if issue.Code == "field_missing" && issue.PageIndex == 0 && issue.PageName == "Front" {
			seenFront = true
		}
		if issue.Code == "field_missing" && issue.PageIndex == 1 && issue.PageName == "Back" {
			seenBack = true
		}
	}
	if !seenFront || !seenBack {
		t.Fatalf("missing page-tagged issues: %s", data)
	}

	// Page preview honors the per-page size override.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/page-preview", map[string]any{
		"content": content, "data": map[string]any{"name": "A"}, "index": 0, "dpi": 96, "page": 1,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("page preview: %d %s", resp.StatusCode, data)
	}
	var preview struct {
		DataURL  string `json:"dataUrl"`
		WidthPx  int    `json:"widthPx"`
		HeightPx int    `json:"heightPx"`
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.WidthPx != int(math.Round(80*96/25.4)) || preview.HeightPx != int(math.Round(40*96/25.4)) {
		t.Fatalf("page preview size = %dx%d, want %dx%d", preview.WidthPx, preview.HeightPx,
			int(math.Round(80*96/25.4)), int(math.Round(40*96/25.4)))
	}

	rows := []map[string]any{{"name": "A"}, {"name": "B"}}
	// Multiple records/pages as PDF -> one multi-page PDF.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", map[string]any{
		"content": content, "format": "pdf", "rows": rows, "pages": []int{0, 1},
		"order": "record", "baseName": "multi", "filenameSuffix": "-all",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("multi PDF export: %d %s", resp.StatusCode, data)
	}
	if resp.Header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("multi PDF bad content: type=%s len=%d", resp.Header.Get("Content-Type"), len(data))
	}
	if got := bytes.Count(data, []byte("/MediaBox")); got != 4 {
		t.Fatalf("multi PDF page count = %d, want 4", got)
	}
	if disposition := resp.Header.Get("Content-Disposition"); !strings.Contains(disposition, "multi-all.pdf") {
		t.Fatalf("multi PDF filename = %q", disposition)
	}

	// Multiple records/pages as PNG -> ZIP with one PNG per job.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", map[string]any{
		"content": content, "format": "png", "rows": rows, "pages": []int{0, 1},
		"order": "record", "baseName": "multi", "filenameSuffix": "-all",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("multi PNG export: %d %s", resp.StatusCode, data)
	}
	if resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("multi PNG type = %q", resp.Header.Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 4 {
		t.Fatalf("zip entries = %d, want 4", len(zr.File))
	}
	for _, entry := range zr.File {
		rc, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(rc)
		_ = rc.Close()
		if !bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("zip entry %s is not PNG", entry.Name)
		}
	}

	// SVG vector export for a single page.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", map[string]any{
		"content": content, "format": "svg", "rows": []map[string]any{{"name": "A"}},
		"pages": []int{0}, "baseName": "multi",
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("svg export: %d %s", resp.StatusCode, data)
	}
	if resp.Header.Get("Content-Type") != "image/svg+xml" || !bytes.Contains(data, []byte("<svg")) {
		t.Fatalf("svg bad content: %s", resp.Header.Get("Content-Type"))
	}

	// Single page of a multi-page template preview endpoint.
	resp, pngData := ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/export-media", map[string]any{
		"content": content, "format": "png", "rows": []map[string]any{{"name": "A"}},
		"pages": []int{1}, "baseName": "multi",
	}, true)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(pngData, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("single page overwrite PNG: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestFormatDataEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/format-data", map[string]any{
		"rows": []map[string]any{{"qty": "1234.5", "active": true, "lot": " ab ", "date": "2026-12-23"}},
		"formats": map[string]any{
			"qty":    map[string]any{"type": "number", "decimals": 2, "thousands": true, "prefix": "Q="},
			"active": map[string]any{"type": "boolean", "trueLabel": "Yes", "falseLabel": "No"},
			"lot":    map[string]any{"type": "string", "trim": true, "case": "upper", "prefix": "LOT-"},
			"date":   map[string]any{"type": "date", "dateInput": "date", "dateFormat": "02/01/2006"},
			"sum":    map[string]any{"type": "concat", "fields": []string{"lot", "qty"}, "separator": "/"},
		},
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("format data: %d %s", resp.StatusCode, data)
	}
	var out struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 1 {
		t.Fatalf("rows = %d", len(out.Rows))
	}
	row := out.Rows[0]
	for key, want := range map[string]string{
		"qty": "Q=1,234.50", "active": "Yes", "lot": "LOT-AB", "date": "23/12/2026", "sum": "LOT-AB/Q=1,234.50",
	} {
		if fmt.Sprint(row[key]) != want {
			t.Fatalf("%s = %v, want %s (row=%v)", key, row[key], want, row)
		}
	}
}

func TestFontsIncludeBundledFamilies(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, data := ts.request(t, http.MethodGet, "/api/v1/fonts", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fonts: %d %s", resp.StatusCode, data)
	}
	body := string(data)
	for _, want := range []string{"OpenMono Nerd", "Liberation Sans", "Arial"} {
		if !strings.Contains(body, want) {
			t.Fatalf("fonts list missing %q: %s", want, body)
		}
	}
}

func TestPrinterRasterLanguages(t *testing.T) {
	ts, _ := newTestServer(t)
	content := json.RawMessage(`{"schemaVersion":2,"name":"Lang","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[{"id":"t","type":"text","x":2,"y":2,"w":40,"h":8,"text":"Hello","style":{"fontSizePt":10}}]}`)
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Language Label", "content": content,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "lang"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}

	// Native mode is rejected for raster-only languages.
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Bad SBPL", "protocol": "sbpl", "mode": "native",
		"address": "file:" + filepath.Join(t.TempDir(), "bad.sbpl"), "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode == http.StatusCreated {
		t.Fatalf("sbpl native mode should be rejected: %s", data)
	}

	for _, tc := range []struct {
		protocol string
		check    func([]byte) bool
	}{
		{"sbpl", func(b []byte) bool {
			return bytes.HasPrefix(b, []byte{0x1b, 'A'}) && bytes.Contains(b, []byte{0x1b, 'G', 'H'})
		}},
		{"dpl", func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x01, 'D', 0x02, 'I', 'D', 'A', 'B'}) }},
		{"ipl", func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x02, 0x1b, 'C', 0x03, 0x02, 0x1b, 'P', 0x03}) }},
	} {
		path := filepath.Join(t.TempDir(), "label."+tc.protocol)
		resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
			"name": "Printer " + tc.protocol, "protocol": tc.protocol, "mode": "raster",
			"address": "file:" + path, "dpi": 203, "enabled": true,
		}, true)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s printer: %d %s", tc.protocol, resp.StatusCode, data)
		}
		var printer store.Printer
		if err := json.Unmarshal(data, &printer); err != nil {
			t.Fatal(err)
		}
		if printer.Mode != "raster" {
			t.Fatalf("%s mode = %q", tc.protocol, printer.Mode)
		}
		resp, payload := ts.request(t, http.MethodPost, "/api/v1/print-jobs/payload", map[string]any{
			"templateId": tpl.ID, "printerId": printer.ID, "copies": 1,
		}, true)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s payload: %d %s", tc.protocol, resp.StatusCode, payload)
		}
		if !tc.check(payload) {
			t.Fatalf("%s payload header mismatch: % x", tc.protocol, payload[:min(len(payload), 32)])
		}
	}
}

func TestMultiPagePrintPayload(t *testing.T) {
	ts, _ := newTestServer(t)
	content := multiPageContent()
	resp, data := ts.request(t, http.MethodPost, "/api/v1/templates", map[string]any{
		"name": "Multi Print", "content": json.RawMessage(content),
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create template: %d %s", resp.StatusCode, data)
	}
	var tpl store.TemplateSummary
	if err := json.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/templates/"+tpl.ID+"/publish", map[string]any{"changelog": "multi"}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("publish: %d %s", resp.StatusCode, data)
	}
	resp, data = ts.request(t, http.MethodPost, "/api/v1/printers", map[string]any{
		"name": "Multi ZPL", "protocol": "zpl", "mode": "raster",
		"address": "file:" + filepath.Join(t.TempDir(), "multi.zpl"), "dpi": 203, "enabled": true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create printer: %d %s", resp.StatusCode, data)
	}
	var printer store.Printer
	if err := json.Unmarshal(data, &printer); err != nil {
		t.Fatal(err)
	}
	resp, payload := ts.request(t, http.MethodPost, "/api/v1/print-jobs/payload", map[string]any{
		"templateId": tpl.ID, "printerId": printer.ID, "copies": 2,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("multi payload: %d %s", resp.StatusCode, payload)
	}
	if count := bytes.Count(payload, []byte("^XA")); count != 4 {
		t.Fatalf("multi-page copies payload has %d labels, want 4", count)
	}
}
