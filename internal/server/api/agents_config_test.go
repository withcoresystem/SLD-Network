package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateAgentConfigIncludesCA(t *testing.T) {
	ts, _ := newTestServer(t)
	caFile := filepath.Join(t.TempDir(), "caddy-root.pem")
	caPEM := "-----BEGIN CERTIFICATE-----\nTEST\n-----END CERTIFICATE-----\n"
	if err := os.WriteFile(caFile, []byte(caPEM), 0o644); err != nil {
		t.Fatal(err)
	}
	ts.server.cfg.AgentCAFile = caFile

	resp, data := ts.request(t, http.MethodPost, "/api/v1/agents", map[string]any{
		"name": "Windows agent", "platform": "windows", "heartbeatSeconds": 20,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create agent: %d %s", resp.StatusCode, data)
	}
	var out struct {
		Config agentConfigResponse `json:"config"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Config.CAPem != caPEM {
		t.Fatalf("caPem mismatch: %q", out.Config.CAPem)
	}
	if out.Config.WorkDir != "C:/ProgramData/SLD-Agent/data" {
		t.Fatalf("workDir = %q", out.Config.WorkDir)
	}
	if out.Config.HeartbeatSeconds != 20 || out.Config.InsecureSkipVerify {
		t.Fatalf("config = %+v", out.Config)
	}
	if !strings.HasPrefix(out.Config.ServerURL, "http://") {
		t.Fatalf("serverUrl = %q", out.Config.ServerURL)
	}
}
