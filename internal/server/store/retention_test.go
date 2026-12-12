package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestPurgePrintHistory(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	tpl, err := st.CreateTemplate(ctx, "Retention", "", "", "", nil,
		json.RawMessage(`{"schemaVersion":2,"name":"r","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`), user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "r", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Retention printer", Protocol: "zpl", Mode: "native",
		Address: "file:/tmp/retention.zpl", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	job, err := st.CreatePrintJob(ctx, CreatePrintJobInput{TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.ClaimNextPrintJob(ctx); err != nil || !ok {
		t.Fatalf("claim: %v %v", err, ok)
	}
	if err := st.FinishPrintJob(ctx, job.ID, "sent", 10, "sha", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE print_jobs SET created_at = '2020-01-01T00:00:00Z' WHERE id = ?`, job.ID); err != nil {
		t.Fatal(err)
	}
	deleted, err := st.PurgePrintHistory(ctx, time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || deleted == 0 {
		t.Fatalf("purge: %v %d", err, deleted)
	}
	if _, err := st.GetPrintJob(ctx, job.ID); err == nil {
		t.Fatal("old job should be purged")
	}
}
