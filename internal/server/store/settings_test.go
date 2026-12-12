package store

import (
	"context"
	"testing"
)

func TestSidecarSettingGatesPrinter(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	settings, err := st.GetSystemSettings(ctx)
	if err != nil || settings.SidecarPrintEnabled {
		t.Fatalf("default settings = %+v, %v", settings, err)
	}
	agent, _, err := st.CreateAgent(ctx, CreateAgentInput{Name: "Document Agent", Platform: "linux"}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"url": "http://127.0.0.1:18800/print", "pack": "test"}
	if _, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Sidecar label", Protocol: "sidecar", Mode: "sidecar",
		Address: "file:/tmp/label.bin", ProtocolConfig: cfg, AgentID: agent.ID, DPI: 203, Enabled: true,
	}, user.ID, ""); err == nil {
		t.Fatal("sidecar printer should be blocked while setting is off")
	}
	if _, err := st.UpdateSystemSettings(ctx, SystemSettings{SidecarPrintEnabled: true}, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Sidecar label", Protocol: "sidecar", Mode: "sidecar",
		Address: "file:/tmp/label.bin", ProtocolConfig: cfg, AgentID: agent.ID, DPI: 203, Enabled: true,
	}, user.ID, ""); err != nil {
		t.Fatalf("sidecar printer should be allowed: %v", err)
	}
}

func TestSidecarAllowsCustomDPI(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	if _, err := st.UpdateSystemSettings(ctx, SystemSettings{SidecarPrintEnabled: true}, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.CreateAgent(ctx, CreateAgentInput{Name: "DPI Agent", Platform: "linux"}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Document 150", Protocol: "sidecar", Mode: "sidecar",
		Address: "file:/tmp/doc.pdf", ProtocolConfig: map[string]any{
			"url": "http://127.0.0.1:18800/print", "class": "document",
			"paperSize": "A4", "paperWidthMm": 210, "paperHeightMm": 297,
		}, AgentID: agent.ID, DPI: 150, Enabled: true,
	}, user.ID, "")
	if err != nil || printer.DPI != 150 {
		t.Fatalf("custom sidecar dpi: %v %+v", err, printer)
	}
	if _, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "ZPL 150", Protocol: "zpl", Mode: "native",
		Address: "file:/tmp/label.zpl", DPI: 150, Enabled: true,
	}, user.ID, ""); err == nil {
		t.Fatal("ZPL should keep 203/300/600 presets")
	}
}
