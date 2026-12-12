// Package notifier sends notification outbox items through Resend or webhooks.
package notifier

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	Provider            string
	From                string
	Recipients          string
	WebhookURL          string
	WebhookAuth         string
	WebhookUsername     string
	WebhookSecret       string
	WebhookAPIKeyHeader string
	WebhookHMACSecret   string
	WebhookHMACHeader   string
	APIKey              string
	ResendURL           string // test override; defaults to https://api.resend.com/emails
	Client              *http.Client

	SMTPHost          string
	SMTPPort          int
	SMTPUsername      string
	SMTPPassword      string
	SMTPAuth          string
	SMTPTLS           string
	OAuthProvider     string
	OAuthClientID     string
	OAuthClientSecret string
	OAuthRefreshToken string
	OAuthTokenURL     string
	OAuthScope        string
	OAuthTenant       string
}

func Send(ctx context.Context, cfg Config, event, subject, body string) error {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "smtp":
		return sendSMTP(ctx, cfg, subject, body)
	case "resend":
		return sendResend(ctx, client, cfg, subject, body)
	case "webhook":
		return sendWebhook(ctx, client, cfg, event, subject, body)
	default:
		return fmt.Errorf("unsupported notification provider %q", cfg.Provider)
	}
}

func sendResend(ctx context.Context, client *http.Client, cfg Config, subject, body string) error {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("Resend API key is missing")
	}
	if strings.TrimSpace(cfg.From) == "" {
		return fmt.Errorf("from address is missing")
	}
	recipients := splitRecipients(cfg.Recipients)
	if len(recipients) == 0 {
		return fmt.Errorf("recipients are missing")
	}
	endpoint := cfg.ResendURL
	if endpoint == "" {
		endpoint = "https://api.resend.com/emails"
	}
	payload, err := json.Marshal(map[string]any{
		"from": cfg.From, "to": recipients, "subject": subject, "text": body,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	return doRequest(client, req, "Resend")
}

func sendWebhook(ctx context.Context, client *http.Client, cfg Config, event, subject, body string) error {
	if strings.TrimSpace(cfg.WebhookURL) == "" {
		return fmt.Errorf("webhook URL is missing")
	}
	payload, err := json.Marshal(map[string]any{
		"event": event, "subject": subject, "body": body,
		"occurredAt": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.WebhookURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.WebhookHMACSecret != "" {
		timestamp := time.Now().UTC().Format(time.RFC3339)
		mac := hmac.New(sha256.New, []byte(cfg.WebhookHMACSecret))
		mac.Write([]byte(timestamp + "."))
		mac.Write(payload)
		header := strings.TrimSpace(cfg.WebhookHMACHeader)
		if header == "" {
			header = "X-SLD-Signature"
		}
		req.Header.Set(header, "sha256="+hex.EncodeToString(mac.Sum(nil)))
		req.Header.Set("X-SLD-Timestamp", timestamp)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.WebhookAuth)) {
	case "basic":
		req.SetBasicAuth(cfg.WebhookUsername, cfg.WebhookSecret)
	case "bearer", "token":
		if cfg.WebhookSecret != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.WebhookSecret)
		}
	case "apikey", "api-key":
		header := strings.TrimSpace(cfg.WebhookAPIKeyHeader)
		if header == "" {
			header = "X-API-Key"
		}
		if cfg.WebhookSecret != "" {
			req.Header.Set(header, cfg.WebhookSecret)
		}
	}
	return doRequest(client, req, "webhook")
}

func doRequest(client *http.Client, req *http.Request, label string) error {
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s returned %d: %s", label, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func splitRecipients(value string) []string {
	out := []string{}
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
