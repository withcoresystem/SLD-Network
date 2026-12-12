package agent

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentUsesConfiguredCA(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	certPEM := string(pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: srv.Certificate().Raw,
	}))
	cfg := Config{
		ServerURL: srv.URL,
		Token:     "test-token",
		WorkDir:   t.TempDir(),
		CAPem:     certPEM,
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.doJSON(context.Background(), http.MethodPost, "/api/v1/agent/heartbeat", map[string]string{}, nil); err != nil {
		t.Fatalf("configured CA should validate test server: %v", err)
	}
}

func TestAgentRejectsInvalidCA(t *testing.T) {
	_, err := New(Config{
		ServerURL: "https://127.0.0.1",
		Token:     "test-token",
		WorkDir:   t.TempDir(),
		CAPem:     "not a certificate",
	})
	if err == nil || !strings.Contains(err.Error(), "caPem") {
		t.Fatalf("expected caPem error, got %v", err)
	}
}
