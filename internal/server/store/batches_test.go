package store

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPrintBatchLifecycle(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	content := json.RawMessage(`{"schemaVersion":2,"name":"batch","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "Batch Label", "", "", "", nil, content, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "batch", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Batch Zebra", Protocol: "zpl", Mode: "native",
		Address: "file:/tmp/sld-batch.job", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := st.CreatePrintBatch(ctx, CreatePrintBatchInput{
		Name: "Two rows", TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
		DatasetName: "assets.csv",
		Rows: []map[string]any{
			{"name": "alpha", "asset_tag": "A-1"},
			{"name": "beta", "asset_tag": "A-2"},
		},
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if batch.Total != 2 || batch.Status != "queued" || batch.TemplateVersion != 1 {
		t.Fatalf("batch: %+v", batch)
	}
	rows, err := st.LoadPrintBatchRows(ctx, batch.ID)
	if err != nil || len(rows) != 2 || rows[1]["name"] != "beta" {
		t.Fatalf("dataset: %v %+v", err, rows)
	}
	jobs, err := st.ListPrintJobs(ctx, PrintJobFilter{BatchID: batch.ID})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs: %v %+v", err, jobs)
	}
	first, ok, err := st.ClaimNextPrintJob(ctx)
	if err != nil || !ok || first.BatchID != batch.ID || first.RowIndex != 0 {
		t.Fatalf("claim first: %v %v %+v", err, ok, first)
	}
	running, _ := st.GetPrintBatch(ctx, batch.ID)
	if running.Status != "running" || running.StartedAt == "" {
		t.Fatalf("running batch: %+v", running)
	}
	if err := st.FinishPrintJob(ctx, first.ID, "sent", 10, "sha", "", "", ""); err != nil {
		t.Fatal(err)
	}
	partial, _ := st.GetPrintBatch(ctx, batch.ID)
	if partial.Completed != 1 || partial.Status != "running" {
		t.Fatalf("partial batch: %+v", partial)
	}
	second, ok, err := st.ClaimNextPrintJob(ctx)
	if err != nil || !ok || second.RowIndex != 1 {
		t.Fatalf("claim second: %v %v %+v", err, ok, second)
	}
	if err := st.FinishPrintJob(ctx, second.ID, "sent", 10, "sha", "", "", ""); err != nil {
		t.Fatal(err)
	}
	done, _ := st.GetPrintBatch(ctx, batch.ID)
	if done.Status != "done" || done.Completed != 2 || done.FinishedAt == "" {
		t.Fatalf("done batch: %+v", done)
	}

	cancelBatch, err := st.CreatePrintBatch(ctx, CreatePrintBatchInput{
		Name: "Cancel rows", TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
		DatasetName: "cancel.csv",
		Rows:        []map[string]any{{"name": "one"}, {"name": "two"}, {"name": "three"}},
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := st.CancelPrintBatch(ctx, cancelBatch.ID, user.ID, "")
	if err != nil || cancelled.Status != "cancelled" || cancelled.Cancelled != 3 {
		t.Fatalf("cancel batch: %v %+v", err, cancelled)
	}
	if _, err := st.CancelPrintBatch(ctx, cancelBatch.ID, user.ID, ""); err == nil {
		t.Fatal("expected second batch cancel to fail")
	}
}
