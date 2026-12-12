package store

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPrinterAndPrintJobFlow(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	content := json.RawMessage(`{"schemaVersion":2,"name":"print","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "Print Test", "", "", "", nil, content, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "printable", user.ID, ""); err != nil {
		t.Fatal(err)
	}

	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Zebra Line 1", Protocol: "zpl", Mode: "native",
		Address: "file:/tmp/sld-test.job", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !printer.Enabled {
		t.Fatalf("new printer should be enabled: %+v", printer)
	}
	printers, err := st.ListPrinters(ctx)
	if err != nil || len(printers) != 1 || printers[0].ID != printer.ID {
		t.Fatalf("printers: %v %+v", err, printers)
	}

	job, err := st.CreatePrintJob(ctx, CreatePrintJobInput{
		TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 2,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "queued" || job.TemplateVersion != 1 || job.Copies != 2 {
		t.Fatalf("job: %+v", job)
	}
	if job.TemplateName != "Print Test" || job.PrinterName != "Zebra Line 1" {
		t.Fatalf("job joins: %+v", job)
	}

	claimed, ok, err := st.ClaimNextPrintJob(ctx)
	if err != nil || !ok || claimed.ID != job.ID || claimed.Status != "sending" {
		t.Fatalf("claim: %v %v %+v", err, ok, claimed)
	}
	if _, ok, err := st.ClaimNextPrintJob(ctx); err != nil || ok {
		t.Fatalf("second claim should be empty: %v %v", err, ok)
	}
	if err := st.FinishPrintJob(ctx, job.ID, "sent", 1234, "abc123", "", "", ""); err != nil {
		t.Fatal(err)
	}
	done, err := st.GetPrintJob(ctx, job.ID)
	if err != nil || done.Status != "sent" || done.Bytes != 1234 || done.CompletedAt == "" {
		t.Fatalf("done: %v %+v", err, done)
	}
	events, err := st.ListPrintJobEvents(ctx, job.ID)
	if err != nil || len(events) != 3 {
		t.Fatalf("events: %v %+v", err, events)
	}
	if events[0].Status != "queued" || events[1].Status != "sending" || events[2].Status != "sent" {
		t.Fatalf("event order: %+v", events)
	}

	second, err := st.CreatePrintJob(ctx, CreatePrintJobInput{
		TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := st.CancelPrintJob(ctx, second.ID, user.ID, "")
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel: %v %+v", err, cancelled)
	}
	if _, err := st.CancelPrintJob(ctx, second.ID, user.ID, ""); err == nil {
		t.Fatal("expected second cancel to fail")
	}

	if err := st.DisablePrinter(ctx, printer.ID, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePrintJob(ctx, CreatePrintJobInput{
		TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
	}, user.ID, ""); err == nil {
		t.Fatal("expected disabled printer to reject jobs")
	}
}

func TestPrinterDPIOnlyPresets(t *testing.T) {
	base := PrinterInput{Name: "Line 1", Address: "192.168.1.50:9100", Protocol: "zpl", Mode: "native"}
	base.DPI = 203
	if out, err := normalizePrinterInput(base); err != nil || out.DPI != 203 {
		t.Fatalf("203 dpi should be accepted: %+v %v", out, err)
	}
	base.DPI = 300
	if _, err := normalizePrinterInput(base); err != nil {
		t.Fatalf("300 dpi should be accepted: %v", err)
	}
	base.DPI = 600
	if _, err := normalizePrinterInput(base); err != nil {
		t.Fatalf("600 dpi should be accepted: %v", err)
	}
	base.DPI = 152
	if _, err := normalizePrinterInput(base); err == nil {
		t.Fatal("152 dpi should be rejected")
	}
}

func TestSidecarPrinterValidationAndConfig(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	agent, _, err := st.CreateAgent(ctx, CreateAgentInput{Name: "Sidecar Agent", Platform: "linux"}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateSystemSettings(ctx, SystemSettings{SidecarPrintEnabled: true}, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"url": "http://127.0.0.1:18800/print", "pack": "escpos", "target": "usb:/dev/usb/lp0"}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Sidecar printer", Protocol: "sidecar", Mode: "sidecar",
		Address: "usb:/dev/usb/lp0", ProtocolConfig: cfg, AgentID: agent.ID, DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if printer.Protocol != "sidecar" || printer.Mode != "sidecar" || printer.ProtocolConfig["pack"] != "escpos" {
		t.Fatalf("sidecar printer: %+v", printer)
	}
	if _, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "No agent", Protocol: "sidecar", Mode: "sidecar",
		Address: "usb:/dev/usb/lp0", ProtocolConfig: cfg, DPI: 203, Enabled: true,
	}, user.ID, ""); err == nil {
		t.Fatal("sidecar printer without agent should fail")
	}
	if _, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "No url", Protocol: "sidecar", Mode: "sidecar",
		Address: "usb:/dev/usb/lp0", AgentID: agent.ID, DPI: 203, Enabled: true,
	}, user.ID, ""); err == nil {
		t.Fatal("sidecar printer without protocolConfig.url should fail")
	}
}
