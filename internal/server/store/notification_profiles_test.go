package store

import (
	"context"
	"strings"
	"testing"
)

func TestNotificationProfilesRouteAndTemplates(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	if _, err := st.SaveNotificationSettings(ctx, NotificationSettingsInput{
		Enabled: true, Provider: "webhook", WebhookURL: "http://example.invalid/hook",
		Recipients: "fallback@example.com", NotifyHealthFailed: true, NotifyDrift: true, NotifyRecovered: true,
	}, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	profile, err := st.CreateNotificationProfile(ctx, NotificationProfileInput{
		Name: "IT operations", Enabled: true, Recipients: "it@example.com",
		Events:          []string{"connector.health_failed"},
		SubjectTemplate: "ALERT {{event}} · {{subject}}",
		BodyTemplate:    "{{body}}\nProfile: {{profile}}",
	}, user.ID, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	queued, err := st.EnqueueNotification(ctx, "connector.health_failed", "Connector down", "Warehouse DB is unreachable")
	if err != nil || !queued {
		t.Fatalf("enqueue: %v %v", queued, err)
	}
	outbox, err := st.ListNotificationOutbox(ctx, 10)
	if err != nil || len(outbox) != 1 {
		t.Fatalf("outbox: %v %+v", err, outbox)
	}
	item := outbox[0]
	if item.ProfileID != profile.ID || item.Recipients != "it@example.com" {
		t.Fatalf("profile routing failed: %+v", item)
	}
	if !strings.Contains(item.Subject, "ALERT connector.health_failed") || !strings.Contains(item.Body, "Warehouse DB is unreachable") {
		t.Fatalf("templates not rendered: %+v", item)
	}

	// With an enabled profile, non-matching events are not sent to the fallback.
	if queued, err := st.EnqueueNotification(ctx, "connector.drift", "Schema changed", "Columns changed"); err != nil || queued {
		t.Fatalf("non-matching event should not queue: %v %v", queued, err)
	}
	if err := st.DeleteNotificationProfile(ctx, profile.ID, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	// Without profiles, the transport-level recipients are used as fallback.
	if queued, err := st.EnqueueNotification(ctx, "connector.drift", "Schema changed", "Columns changed"); err != nil || !queued {
		t.Fatalf("fallback enqueue: %v %v", queued, err)
	}
	outbox, err = st.ListNotificationOutbox(ctx, 10)
	if err != nil || len(outbox) != 2 {
		t.Fatalf("fallback outbox: %v %+v", err, outbox)
	}
	if outbox[0].ProfileID != "" || outbox[0].Recipients != "fallback@example.com" {
		t.Fatalf("fallback routing failed: %+v", outbox[0])
	}
}

func TestRetryNotificationResetsOutbox(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user := testTemplateUser(t, st)
	if _, err := st.SaveNotificationSettings(ctx, NotificationSettingsInput{
		Enabled: true, Provider: "webhook", WebhookURL: "http://example.invalid/hook",
		NotifyHealthFailed: true, NotifyDrift: true, NotifyRecovered: true,
	}, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if queued, err := st.EnqueueNotification(ctx, "connector.drift", "Drift", "Details"); err != nil || !queued {
		t.Fatalf("enqueue: %v %v", queued, err)
	}
	outbox, err := st.ListNotificationOutbox(ctx, 10)
	if err != nil || len(outbox) != 1 {
		t.Fatalf("outbox: %v %+v", err, outbox)
	}
	id := outbox[0].ID
	if err := st.FinishNotification(ctx, id, "failed", "disabled", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.RetryNotification(ctx, id); err != nil {
		t.Fatalf("retry: %v", err)
	}
	again, err := st.ListNotificationOutbox(ctx, 10)
	if err != nil || len(again) != 1 || again[0].Status != "pending" || again[0].Attempts != 0 || again[0].LastError != "" {
		t.Fatalf("retry result: %v %+v", err, again)
	}
}
