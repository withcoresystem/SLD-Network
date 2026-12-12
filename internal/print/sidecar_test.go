package print

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSendSidecar(t *testing.T) {
	var seen map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/print" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Idempotency-Key") != "job-1" {
			http.Error(w, "missing idempotency", http.StatusBadRequest)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	buf := new(bytes.Buffer)
	if err := png.Encode(buf, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseSidecarConfig(map[string]any{
		"url": server.URL + "/print", "pack": "test-pack", "target": "file:/tmp/out",
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{"name": "Test printer", "address": "file:/tmp/out", "dpi": 203}
	if err := SendSidecar(cfg, "test-token", "job-1", meta, map[string]any{"url": server.URL + "/print"}, buf.Bytes(), 2); err != nil {
		t.Fatal(err)
	}
	if seen["contractVersion"] != float64(2) || seen["pack"] != "test-pack" || seen["target"] != "file:/tmp/out" || seen["contentType"] != "image/png" {
		t.Fatalf("request = %+v", seen)
	}
	raw, err := base64.StdEncoding.DecodeString(seen["payloadBase64"].(string))
	if err != nil || !bytes.Equal(raw, buf.Bytes()) {
		t.Fatalf("payload mismatch: %v", err)
	}
	printer, _ := seen["printer"].(map[string]any)
	if printer["widthPx"] != float64(2) || printer["heightPx"] != float64(2) {
		t.Fatalf("printer meta = %+v", printer)
	}
}
