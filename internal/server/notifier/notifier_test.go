package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendAndWebhookPayloads(t *testing.T) {
	var resendBody map[string]any
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &resendBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer resend.Close()
	err := Send(context.Background(), Config{
		Provider: "resend", From: "SLD <alerts@example.com>", Recipients: "a@example.com, b@example.com",
		APIKey: "test-key", ResendURL: resend.URL,
	}, "connector.drift", "Schema drift", "MariaDB ERP changed")
	if err != nil {
		t.Fatal(err)
	}
	if resendBody["from"] != "SLD <alerts@example.com>" || resendBody["subject"] != "Schema drift" {
		t.Fatalf("resend body: %+v", resendBody)
	}
	if len(resendBody["to"].([]any)) != 2 {
		t.Fatalf("recipients: %+v", resendBody["to"])
	}

	var hook map[string]any
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &hook)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer webhook.Close()
	err = Send(context.Background(), Config{Provider: "webhook", WebhookURL: webhook.URL},
		"connector.health_failed", "Health failed", "details")
	if err != nil {
		t.Fatal(err)
	}
	if hook["event"] != "connector.health_failed" || hook["subject"] != "Health failed" {
		t.Fatalf("webhook: %+v", hook)
	}
}

func TestWebhookAuthHeaders(t *testing.T) {
	var gotAuth, gotAPIKey string
	var gotUser, gotPass string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAPIKey = r.Header.Get("X-Custom-Key")
		gotUser, gotPass, _ = r.BasicAuth()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	if err := Send(context.Background(), Config{
		Provider: "webhook", WebhookURL: server.URL, WebhookAuth: "bearer", WebhookSecret: "tok",
	}, "agent.offline", "Agent offline", "details"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("bearer header = %q", gotAuth)
	}

	gotAuth = ""
	if err := Send(context.Background(), Config{
		Provider: "webhook", WebhookURL: server.URL, WebhookAuth: "basic",
		WebhookUsername: "user", WebhookSecret: "pass",
	}, "agent.offline", "Agent offline", "details"); err != nil {
		t.Fatal(err)
	}
	if gotUser != "user" || gotPass != "pass" {
		t.Fatalf("basic auth = %q/%q", gotUser, gotPass)
	}

	gotAPIKey = ""
	if err := Send(context.Background(), Config{
		Provider: "webhook", WebhookURL: server.URL, WebhookAuth: "apikey",
		WebhookSecret: "key", WebhookAPIKeyHeader: "X-Custom-Key",
	}, "agent.offline", "Agent offline", "details"); err != nil {
		t.Fatal(err)
	}
	if gotAPIKey != "key" {
		t.Fatalf("api key = %q", gotAPIKey)
	}
}

func TestWebhookHMACSignature(t *testing.T) {
	var body []byte
	var signature, timestamp string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		signature = r.Header.Get("X-SLD-Signature")
		timestamp = r.Header.Get("X-SLD-Timestamp")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if err := Send(context.Background(), Config{
		Provider: "webhook", WebhookURL: server.URL,
		WebhookHMACSecret: "hmac-secret", WebhookHMACHeader: "X-SLD-Signature",
	}, "agent.offline", "Agent offline", "details"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(signature, "sha256=") || timestamp == "" {
		t.Fatalf("missing signature headers: %q %q", signature, timestamp)
	}
	mac := hmac.New(sha256.New, []byte("hmac-secret"))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if signature != want {
		t.Fatalf("signature = %q want %q", signature, want)
	}
}
