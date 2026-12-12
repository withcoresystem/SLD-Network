package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestPrintScheduleLifecycle(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	content := json.RawMessage(`{"schemaVersion":2,"name":"sched","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "Scheduled Label", "", "", "", nil, content, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "sched", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Sched Zebra", Protocol: "zpl", Mode: "raster",
		Address: "file:/tmp/sld-sched.job", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}

	sch, err := st.CreatePrintSchedule(ctx, PrintScheduleInput{
		Name: "Every 5 minutes", TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
		ScheduleType: "interval", IntervalMinutes: 5, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if sch.NextRunAt == "" || !sch.Enabled || sch.TemplateName != "Scheduled Label" {
		t.Fatalf("schedule: %+v", sch)
	}
	next, err := time.Parse(time.RFC3339, sch.NextRunAt)
	if err != nil {
		t.Fatal(err)
	}
	due, err := st.DuePrintSchedules(ctx, next.Add(-time.Minute))
	if err != nil || len(due) != 0 {
		t.Fatalf("not due yet: %v %+v", err, due)
	}
	due, err = st.DuePrintSchedules(ctx, next.Add(time.Minute))
	if err != nil || len(due) != 1 || due[0].ID != sch.ID {
		t.Fatalf("due: %v %+v", err, due)
	}

	advanced := next.Add(5 * time.Minute)
	job, err := st.FirePrintSchedule(ctx, sch.ID, &advanced, false, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "queued" || job.Source != "schedule" || job.ScheduleID != sch.ID {
		t.Fatalf("job: %+v", job)
	}
	updated, err := st.GetPrintSchedule(ctx, sch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.LastStatus != "queued" || updated.NextRunAt != advanced.Format(time.RFC3339) {
		t.Fatalf("updated schedule: %+v", updated)
	}
	due, err = st.DuePrintSchedules(ctx, next.Add(time.Minute))
	if err != nil || len(due) != 0 {
		t.Fatalf("schedule should have advanced: %v %+v", err, due)
	}
	if err := st.AdvancePrintSchedule(ctx, sch.ID, next.Add(10*time.Minute).Format(time.RFC3339),
		"failed", "printer offline", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	failed, _ := st.GetPrintSchedule(ctx, sch.ID)
	if failed.LastStatus != "failed" || failed.LastError != "printer offline" {
		t.Fatalf("failed schedule: %+v", failed)
	}

	disabled, err := st.SetPrintScheduleEnabled(ctx, sch.ID, false, user.ID, "")
	if err != nil || disabled.Enabled || disabled.NextRunAt != "" {
		t.Fatalf("disable: %v %+v", err, disabled)
	}
	if _, err := st.FirePrintSchedule(ctx, sch.ID, &advanced, false, user.ID, ""); err == nil {
		t.Fatal("disabled schedule should not fire automatically")
	}
	nowJob, err := st.FirePrintSchedule(ctx, sch.ID, nil, true, user.ID, "")
	if err != nil || nowJob.Source != "schedule" {
		t.Fatalf("manual run: %v %+v", err, nowJob)
	}
	reenabled, err := st.SetPrintScheduleEnabled(ctx, sch.ID, true, user.ID, "")
	if err != nil || !reenabled.Enabled || reenabled.NextRunAt == "" {
		t.Fatalf("enable: %v %+v", err, reenabled)
	}
	if err := st.DeletePrintSchedule(ctx, sch.ID, user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetPrintSchedule(ctx, sch.ID); err == nil {
		t.Fatal("schedule should be deleted")
	}
}

func TestConnectorBackedScheduleFields(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	content := json.RawMessage(`{"schemaVersion":2,"name":"sched","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "Lot Label", "", "", "", nil, content, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "sched", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Lot Zebra", Protocol: "zpl", Mode: "raster",
		Address: "file:/tmp/sld-lot.job", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnector(ctx, ConnectorInput{
		Name: "Lot DB", Kind: "sqlite", Path: "/tmp/lots.db", Status: "active",
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	sch, err := st.CreatePrintSchedule(ctx, PrintScheduleInput{
		Name: "Lot sync", TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 1,
		ConnectorID: conn.ID, Query: "SELECT lot FROM lots WHERE sku = :sku",
		Params: map[string]string{"sku": "SKU-1001"}, RowLimit: 25,
		ScheduleType: "interval", IntervalMinutes: 5, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if sch.ConnectorID != conn.ID || sch.ConnectorName != "Lot DB" || sch.RowLimit != 25 || sch.Params["sku"] != "SKU-1001" {
		t.Fatalf("schedule fields: %+v", sch)
	}
	if _, err := st.FirePrintSchedule(ctx, sch.ID, nil, true, user.ID, ""); err == nil {
		t.Fatal("connector schedule must not create a static job")
	}
	next := time.Now().Add(5 * time.Minute)
	if err := st.MarkPrintScheduleQueued(ctx, sch.ID, &next, user.ID, "", map[string]any{"batch": "bat_test"}); err != nil {
		t.Fatal(err)
	}
	updated, err := st.GetPrintSchedule(ctx, sch.ID)
	if err != nil || updated.LastStatus != "queued" || updated.LastError != "" {
		t.Fatalf("updated: %v %+v", err, updated)
	}
}

func TestPrintProfileAndScheduleProfileBinding(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	content := json.RawMessage(`{"schemaVersion":2,"name":"profile","size":{"widthMm":50,"heightMm":30},"dpi":203,"elements":[]}`)
	tpl, err := st.CreateTemplate(ctx, "Profile Label", "", "", "", nil, content, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PublishDraft(ctx, tpl.ID, "profile", user.ID, ""); err != nil {
		t.Fatal(err)
	}
	printer, err := st.CreatePrinter(ctx, PrinterInput{
		Name: "Profile Zebra", Protocol: "zpl", Mode: "raster",
		Address: "file:/tmp/sld-profile.job", DPI: 203, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := st.CreateConnector(ctx, ConnectorInput{
		Name: "Profile DB", Kind: "sqlite", Path: "/tmp/profiles.db", Status: "active",
		Query: `SELECT 1 AS sku`, FieldMap: map[string]string{"sku": "sku"},
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := st.CreatePrintProfile(ctx, PrintProfileInput{
		Name: "Lots by SKU", Description: "one label per lot", ConnectorID: conn.ID,
		Query: "SELECT lot FROM lots WHERE sku = :sku", Params: map[string]string{"sku": "SKU-1"},
		TemplateID: tpl.ID, PrinterID: printer.ID, Copies: 2, RowLimit: 25, Mode: "per_row", Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if profile.ConnectorName != "Profile DB" || profile.TemplateName != "Profile Label" ||
		profile.PrinterName != "Profile Zebra" || profile.Params["sku"] != "SKU-1" || !profile.Enabled {
		t.Fatalf("profile: %+v", profile)
	}
	profiles, err := st.ListPrintProfilesScoped(ctx, nil, false)
	if err != nil || len(profiles) != 1 || profiles[0].ID != profile.ID {
		t.Fatalf("list: %v %+v", err, profiles)
	}
	sch, err := st.CreatePrintSchedule(ctx, PrintScheduleInput{
		Name: "Profile schedule", ProfileID: profile.ID, ScheduleType: "interval",
		IntervalMinutes: 5, Enabled: true,
	}, user.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if sch.ProfileID != profile.ID || sch.TemplateID != tpl.ID || sch.PrinterID != printer.ID ||
		sch.Copies != 2 || sch.RowLimit != 25 || sch.ConnectorID != conn.ID {
		t.Fatalf("profile schedule: %+v", sch)
	}
	if _, err := st.FirePrintSchedule(ctx, sch.ID, nil, true, user.ID, ""); err == nil {
		t.Fatal("profile schedule must go through the profile runner")
	}
	if err := st.DeletePrintProfile(ctx, profile.ID, user.ID, ""); err != nil {
		t.Fatal(err)
	}
}
