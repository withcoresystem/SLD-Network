package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/secretbox"
)

type NotificationSettings struct {
	Enabled              bool   `json:"enabled"`
	Provider             string `json:"provider"`
	FromAddress          string `json:"fromAddress"`
	Recipients           string `json:"recipients"`
	HasAPIKey            bool   `json:"hasApiKey"`
	WebhookURL           string `json:"webhookUrl"`
	NotifyHealthFailed   bool   `json:"notifyHealthFailed"`
	NotifyDrift          bool   `json:"notifyDrift"`
	NotifyRecovered      bool   `json:"notifyRecovered"`
	SMTPHost             string `json:"smtpHost"`
	SMTPPort             int    `json:"smtpPort"`
	SMTPUsername         string `json:"smtpUsername"`
	SMTPAuth             string `json:"smtpAuth"`
	SMTPTLS              string `json:"smtpTls"`
	HasSMTPPassword      bool   `json:"hasSmtpPassword"`
	OAuthProvider        string `json:"oauthProvider"`
	OAuthClientID        string `json:"oauthClientId"`
	OAuthTenant          string `json:"oauthTenant"`
	OAuthTokenURL        string `json:"oauthTokenUrl"`
	OAuthScope           string `json:"oauthScope"`
	HasOAuthClientSecret bool   `json:"hasOAuthClientSecret"`
	HasOAuthRefreshToken bool   `json:"hasOAuthRefreshToken"`
	WebhookAuth          string `json:"webhookAuth"`
	WebhookUsername      string `json:"webhookUsername"`
	HasWebhookSecret     bool   `json:"hasWebhookSecret"`
	WebhookAPIKeyHeader  string `json:"webhookApiKeyHeader"`
	HasWebhookHMACSecret bool   `json:"hasWebhookHmacSecret"`
	WebhookHMACHeader    string `json:"webhookHmacHeader"`
	UpdatedBy            string `json:"updatedBy,omitempty"`
	UpdatedAt            string `json:"updatedAt"`
}

type NotificationSettingsInput struct {
	Enabled                bool   `json:"enabled"`
	Provider               string `json:"provider"`
	FromAddress            string `json:"fromAddress"`
	Recipients             string `json:"recipients"`
	APIKey                 string `json:"apiKey"`
	ClearAPIKey            bool   `json:"clearApiKey"`
	WebhookURL             string `json:"webhookUrl"`
	NotifyHealthFailed     bool   `json:"notifyHealthFailed"`
	NotifyDrift            bool   `json:"notifyDrift"`
	NotifyRecovered        bool   `json:"notifyRecovered"`
	SMTPHost               string `json:"smtpHost"`
	SMTPPort               int    `json:"smtpPort"`
	SMTPUsername           string `json:"smtpUsername"`
	SMTPAuth               string `json:"smtpAuth"`
	SMTPTLS                string `json:"smtpTls"`
	SMTPPassword           string `json:"smtpPassword"`
	ClearSMTPPassword      bool   `json:"clearSmtpPassword"`
	OAuthProvider          string `json:"oauthProvider"`
	OAuthClientID          string `json:"oauthClientId"`
	OAuthTenant            string `json:"oauthTenant"`
	OAuthTokenURL          string `json:"oauthTokenUrl"`
	OAuthScope             string `json:"oauthScope"`
	OAuthClientSecret      string `json:"oauthClientSecret"`
	ClearOAuthClientSecret bool   `json:"clearOAuthClientSecret"`
	OAuthRefreshToken      string `json:"oauthRefreshToken"`
	ClearOAuthRefreshToken bool   `json:"clearOAuthRefreshToken"`
	WebhookAuth            string `json:"webhookAuth"`
	WebhookUsername        string `json:"webhookUsername"`
	WebhookSecret          string `json:"webhookSecret"`
	ClearWebhookSecret     bool   `json:"clearWebhookSecret"`
	WebhookAPIKeyHeader    string `json:"webhookApiKeyHeader"`
	WebhookHMACSecret      string `json:"webhookHmacSecret"`
	ClearWebhookHMACSecret bool   `json:"clearWebhookHmacSecret"`
	WebhookHMACHeader      string `json:"webhookHmacHeader"`
}

type NotificationOutbox struct {
	ID            string `json:"id"`
	ProfileID     string `json:"profileId,omitempty"`
	Event         string `json:"event"`
	Provider      string `json:"provider"`
	Recipients    string `json:"recipients,omitempty"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	Status        string `json:"status"`
	Attempts      int    `json:"attempts"`
	NextAttemptAt string `json:"nextAttemptAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	CreatedAt     string `json:"createdAt"`
	SentAt        string `json:"sentAt,omitempty"`
}

type NotificationConfig struct {
	Settings          NotificationSettings
	APIKey            string
	SMTPPassword      string
	OAuthClientSecret string
	OAuthRefreshToken string
	WebhookSecret     string
	WebhookHMACSecret string
}

func (s *Store) GetNotificationSettings(ctx context.Context) (NotificationSettings, error) {
	var item NotificationSettings
	var enabled, hasKey, healthFailed, drift, recovered int
	var hasSMTPPassword, hasOAuthClientSecret, hasOAuthRefreshToken, hasWebhookSecret, hasWebhookHMACSecret int
	err := s.db.QueryRowContext(ctx, `SELECT enabled, provider, from_address, recipients,
		api_key_cipher IS NOT NULL, webhook_url, notify_health_failed, notify_drift,
		notify_recovered, smtp_host, smtp_port, smtp_username, smtp_auth, smtp_tls,
		smtp_password_cipher IS NOT NULL, oauth_provider, oauth_client_id, oauth_tenant,
		oauth_token_url, oauth_scope, oauth_client_secret_cipher IS NOT NULL,
		oauth_refresh_token_cipher IS NOT NULL, webhook_auth, webhook_username,
		webhook_secret_cipher IS NOT NULL, webhook_api_key_header,
		webhook_hmac_cipher IS NOT NULL, webhook_hmac_header,
		COALESCE(updated_by,''), updated_at
		FROM notification_settings WHERE id = 1`).
		Scan(&enabled, &item.Provider, &item.FromAddress, &item.Recipients, &hasKey,
			&item.WebhookURL, &healthFailed, &drift, &recovered, &item.SMTPHost,
			&item.SMTPPort, &item.SMTPUsername, &item.SMTPAuth, &item.SMTPTLS,
			&hasSMTPPassword, &item.OAuthProvider, &item.OAuthClientID, &item.OAuthTenant,
			&item.OAuthTokenURL, &item.OAuthScope, &hasOAuthClientSecret,
			&hasOAuthRefreshToken, &item.WebhookAuth, &item.WebhookUsername,
			&hasWebhookSecret, &item.WebhookAPIKeyHeader, &hasWebhookHMACSecret,
			&item.WebhookHMACHeader, &item.UpdatedBy, &item.UpdatedAt)
	if err != nil {
		return NotificationSettings{}, err
	}
	item.Enabled = enabled == 1
	item.HasAPIKey = hasKey == 1
	item.NotifyHealthFailed = healthFailed == 1
	item.NotifyDrift = drift == 1
	item.NotifyRecovered = recovered == 1
	item.HasSMTPPassword = hasSMTPPassword == 1
	item.HasOAuthClientSecret = hasOAuthClientSecret == 1
	item.HasOAuthRefreshToken = hasOAuthRefreshToken == 1
	item.HasWebhookSecret = hasWebhookSecret == 1
	item.HasWebhookHMACSecret = hasWebhookHMACSecret == 1
	return item, nil
}

func (s *Store) SaveNotificationSettings(ctx context.Context, in NotificationSettingsInput, actorID, ip string) (NotificationSettings, error) {
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.FromAddress = strings.TrimSpace(in.FromAddress)
	in.Recipients = strings.TrimSpace(in.Recipients)
	in.WebhookURL = strings.TrimSpace(in.WebhookURL)
	in.SMTPHost = strings.TrimSpace(in.SMTPHost)
	in.SMTPUsername = strings.TrimSpace(in.SMTPUsername)
	in.SMTPAuth = strings.ToLower(strings.TrimSpace(in.SMTPAuth))
	in.SMTPTLS = strings.ToLower(strings.TrimSpace(in.SMTPTLS))
	in.OAuthProvider = strings.ToLower(strings.TrimSpace(in.OAuthProvider))
	in.OAuthClientID = strings.TrimSpace(in.OAuthClientID)
	in.OAuthTenant = strings.TrimSpace(in.OAuthTenant)
	in.OAuthTokenURL = strings.TrimSpace(in.OAuthTokenURL)
	in.OAuthScope = strings.TrimSpace(in.OAuthScope)
	in.WebhookAuth = strings.ToLower(strings.TrimSpace(in.WebhookAuth))
	in.WebhookUsername = strings.TrimSpace(in.WebhookUsername)
	in.WebhookAPIKeyHeader = strings.TrimSpace(in.WebhookAPIKeyHeader)
	in.WebhookHMACHeader = strings.TrimSpace(in.WebhookHMACHeader)
	if in.WebhookAuth == "" {
		in.WebhookAuth = "none"
	}
	if in.WebhookAuth != "none" && in.WebhookAuth != "basic" && in.WebhookAuth != "bearer" && in.WebhookAuth != "apikey" {
		return NotificationSettings{}, fmt.Errorf("webhook auth must be none, basic, bearer or apikey")
	}
	if in.WebhookAPIKeyHeader == "" {
		in.WebhookAPIKeyHeader = "X-API-Key"
	}
	if in.WebhookHMACHeader == "" {
		in.WebhookHMACHeader = "X-SLD-Signature"
	}
	if in.Provider != "smtp" && in.Provider != "webhook" && in.Provider != "resend" {
		return NotificationSettings{}, fmt.Errorf("provider must be smtp or webhook")
	}
	if in.SMTPAuth == "" {
		in.SMTPAuth = "password"
	}
	if in.SMTPAuth != "password" && in.SMTPAuth != "oauth2" {
		return NotificationSettings{}, fmt.Errorf("SMTP auth must be password or oauth2")
	}
	if in.SMTPTLS == "" {
		in.SMTPTLS = "starttls"
	}
	if in.SMTPTLS != "starttls" && in.SMTPTLS != "tls" && in.SMTPTLS != "none" {
		return NotificationSettings{}, fmt.Errorf("SMTP TLS must be starttls, tls or none")
	}
	var currentAPIKey, currentSMTPPassword, currentClientSecret, currentRefreshToken, currentWebhookSecret, currentWebhookHMACSecret string
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(api_key_cipher,''),
		COALESCE(smtp_password_cipher,''), COALESCE(oauth_client_secret_cipher,''),
		COALESCE(oauth_refresh_token_cipher,''), COALESCE(webhook_secret_cipher,''),
		COALESCE(webhook_hmac_cipher,'')
		FROM notification_settings WHERE id = 1`).
		Scan(&currentAPIKey, &currentSMTPPassword, &currentClientSecret, &currentRefreshToken, &currentWebhookSecret, &currentWebhookHMACSecret); err != nil {
		return NotificationSettings{}, err
	}
	seal := func(current, next string, clear bool) (string, error) {
		if clear {
			return "", nil
		}
		if strings.TrimSpace(next) == "" {
			return current, nil
		}
		return secretbox.Seal(s.secretKey, strings.TrimSpace(next))
	}
	var err error
	apiKeyCipher, err := seal(currentAPIKey, in.APIKey, in.ClearAPIKey)
	if err != nil {
		return NotificationSettings{}, err
	}
	smtpPasswordCipher, err := seal(currentSMTPPassword, in.SMTPPassword, in.ClearSMTPPassword)
	if err != nil {
		return NotificationSettings{}, err
	}
	clientSecretCipher, err := seal(currentClientSecret, in.OAuthClientSecret, in.ClearOAuthClientSecret)
	if err != nil {
		return NotificationSettings{}, err
	}
	refreshTokenCipher, err := seal(currentRefreshToken, in.OAuthRefreshToken, in.ClearOAuthRefreshToken)
	if err != nil {
		return NotificationSettings{}, err
	}
	webhookSecretCipher, err := seal(currentWebhookSecret, in.WebhookSecret, in.ClearWebhookSecret)
	if err != nil {
		return NotificationSettings{}, err
	}
	webhookHMACCipher, err := seal(currentWebhookHMACSecret, in.WebhookHMACSecret, in.ClearWebhookHMACSecret)
	if err != nil {
		return NotificationSettings{}, err
	}

	if in.Enabled {
		switch in.Provider {
		case "smtp":
			if in.FromAddress == "" || in.Recipients == "" {
				return NotificationSettings{}, fmt.Errorf("from address and recipients are required")
			}
			if in.SMTPHost == "" {
				return NotificationSettings{}, fmt.Errorf("SMTP host is required")
			}
			if in.SMTPAuth == "oauth2" {
				if in.SMTPUsername == "" {
					return NotificationSettings{}, fmt.Errorf("SMTP username is required for OAuth2")
				}
				if in.OAuthProvider != "google" && in.OAuthProvider != "microsoft" && in.OAuthProvider != "custom" {
					return NotificationSettings{}, fmt.Errorf("OAuth2 provider must be google, microsoft or custom")
				}
				if in.OAuthClientID == "" || clientSecretCipher == "" || refreshTokenCipher == "" {
					return NotificationSettings{}, fmt.Errorf("OAuth2 client ID, client secret and refresh token are required")
				}
				if in.OAuthProvider == "custom" && in.OAuthTokenURL == "" {
					return NotificationSettings{}, fmt.Errorf("OAuth2 token URL is required for custom provider")
				}
			} else if in.SMTPUsername != "" && smtpPasswordCipher == "" {
				return NotificationSettings{}, fmt.Errorf("SMTP password is required when username is set")
			}
		case "webhook":
			if in.WebhookURL == "" {
				return NotificationSettings{}, fmt.Errorf("webhook URL is required")
			}
			if in.WebhookAuth == "basic" && in.WebhookUsername == "" {
				return NotificationSettings{}, fmt.Errorf("webhook username is required for basic auth")
			}
			if in.WebhookAuth != "none" && webhookSecretCipher == "" {
				return NotificationSettings{}, fmt.Errorf("webhook secret is required for %s auth", in.WebhookAuth)
			}
		case "resend":
			if in.FromAddress == "" || in.Recipients == "" {
				return NotificationSettings{}, fmt.Errorf("from address and recipients are required")
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationSettings{}, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `UPDATE notification_settings SET enabled = ?, provider = ?,
		from_address = ?, recipients = ?, api_key_cipher = NULLIF(?, ''), webhook_url = ?,
		notify_health_failed = ?, notify_drift = ?, notify_recovered = ?,
		smtp_host = ?, smtp_port = ?, smtp_username = ?, smtp_auth = ?, smtp_tls = ?,
		smtp_password_cipher = NULLIF(?, ''), oauth_provider = ?, oauth_client_id = ?,
		oauth_tenant = ?, oauth_token_url = ?, oauth_scope = ?,
		oauth_client_secret_cipher = NULLIF(?, ''), oauth_refresh_token_cipher = NULLIF(?, ''),
		webhook_auth = ?, webhook_username = ?, webhook_secret_cipher = NULLIF(?, ''),
		webhook_api_key_header = ?, webhook_hmac_cipher = NULLIF(?, ''),
		webhook_hmac_header = ?, updated_by = NULLIF(?, ''), updated_at = ? WHERE id = 1`,
		boolInt(in.Enabled), in.Provider, in.FromAddress, in.Recipients, apiKeyCipher, in.WebhookURL,
		boolInt(in.NotifyHealthFailed), boolInt(in.NotifyDrift), boolInt(in.NotifyRecovered),
		in.SMTPHost, in.SMTPPort, in.SMTPUsername, in.SMTPAuth, in.SMTPTLS,
		smtpPasswordCipher, in.OAuthProvider, in.OAuthClientID, in.OAuthTenant,
		in.OAuthTokenURL, in.OAuthScope, clientSecretCipher, refreshTokenCipher,
		in.WebhookAuth, in.WebhookUsername, webhookSecretCipher, in.WebhookAPIKeyHeader,
		webhookHMACCipher, in.WebhookHMACHeader, actorID, Now())
	if err != nil {
		return NotificationSettings{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID, Action: "notification.settings_updated",
		ResourceType: "notification_settings", ResourceID: "1", SourceIP: ip,
		Metadata: map[string]any{"enabled": in.Enabled, "provider": in.Provider},
	}); err != nil {
		return NotificationSettings{}, err
	}
	if err := tx.Commit(); err != nil {
		return NotificationSettings{}, err
	}
	return s.GetNotificationSettings(ctx)
}

func (s *Store) NotificationConfig(ctx context.Context) (NotificationConfig, error) {
	settings, err := s.GetNotificationSettings(ctx)
	if err != nil {
		return NotificationConfig{}, err
	}
	var apiKeyCipher, smtpCipher, clientSecretCipher, refreshTokenCipher, webhookSecretCipher, webhookHMACCipher string
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(api_key_cipher,''),
		COALESCE(smtp_password_cipher,''), COALESCE(oauth_client_secret_cipher,''),
		COALESCE(oauth_refresh_token_cipher,''), COALESCE(webhook_secret_cipher,''),
		COALESCE(webhook_hmac_cipher,'')
		FROM notification_settings WHERE id = 1`).
		Scan(&apiKeyCipher, &smtpCipher, &clientSecretCipher, &refreshTokenCipher, &webhookSecretCipher, &webhookHMACCipher); err != nil {
		return NotificationConfig{}, err
	}
	open := func(value string) (string, error) { return secretbox.Open(s.secretKey, value) }
	apiKey, err := open(apiKeyCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	smtpPassword, err := open(smtpCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	clientSecret, err := open(clientSecretCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	refreshToken, err := open(refreshTokenCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	webhookSecret, err := open(webhookSecretCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	webhookHMACSecret, err := open(webhookHMACCipher)
	if err != nil {
		return NotificationConfig{}, err
	}
	return NotificationConfig{
		Settings: settings, APIKey: apiKey, SMTPPassword: smtpPassword,
		OAuthClientSecret: clientSecret, OAuthRefreshToken: refreshToken,
		WebhookSecret: webhookSecret, WebhookHMACSecret: webhookHMACSecret,
	}, nil
}

// EnqueueNotification writes to the outbox only when notifications are enabled
// and the event type is enabled in settings.
func (s *Store) EnqueueNotification(ctx context.Context, event, subject, body string) (bool, error) {
	settings, err := s.GetNotificationSettings(ctx)
	if err != nil {
		return false, err
	}
	if !settings.Enabled {
		return false, nil
	}
	eventEnabled := func() bool {
		switch event {
		case "connector.health_failed":
			return settings.NotifyHealthFailed
		case "connector.drift":
			return settings.NotifyDrift
		case "connector.health_recovered":
			return settings.NotifyRecovered
		}
		return true
	}
	if !eventEnabled() {
		return false, nil
	}
	profiles, err := s.ListNotificationProfiles(ctx)
	if err != nil {
		return false, err
	}
	queued := 0
	hasEnabledProfile := false
	for _, profile := range profiles {
		if !profile.Enabled {
			continue
		}
		hasEnabledProfile = true
		if len(profile.Events) > 0 && !containsString(profile.Events, event) {
			continue
		}
		profileSubject := renderNotificationTemplate(profile.SubjectTemplate, event, subject, body, profile.Name)
		if strings.TrimSpace(profileSubject) == "" {
			profileSubject = subject
		}
		profileBody := renderNotificationTemplate(profile.BodyTemplate, event, subject, body, profile.Name)
		if strings.TrimSpace(profileBody) == "" {
			profileBody = body
		}
		recipients := profile.Recipients
		if recipients == "" && settings.Provider == "smtp" {
			recipients = settings.Recipients
		}
		if _, err := s.insertNotification(ctx, profile.ID, event, settings.Provider, recipients, profileSubject, profileBody); err != nil {
			return false, err
		}
		queued++
	}
	if queued > 0 {
		return true, nil
	}
	if hasEnabledProfile {
		return false, nil
	}
	if _, err := s.insertNotification(ctx, "", event, settings.Provider, settings.Recipients, subject, body); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) insertNotification(ctx context.Context, profileID, event, provider, recipients, subject, body string) (string, error) {
	id := NewID("ntf")
	now := Now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO notification_outbox(
		id, profile_id, event, provider, recipients, subject, body, status, attempts, created_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, 'pending', 0, ?)`,
		id, profileID, event, provider, recipients, subject, body, now); err != nil {
		return "", err
	}
	return id, nil
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func renderNotificationTemplate(template, event, subject, body, profile string) string {
	if strings.TrimSpace(template) == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"{{event}}", event,
		"{{subject}}", subject,
		"{{body}}", body,
		"{{profile}}", profile,
		"{{time}}", time.Now().UTC().Format(time.RFC3339),
	)
	return replacer.Replace(template)
}

// EnqueueProfileTest queues one test message for a specific profile.
func (s *Store) EnqueueProfileTest(ctx context.Context, profileID, subject, body string) (bool, error) {
	settings, err := s.GetNotificationSettings(ctx)
	if err != nil {
		return false, err
	}
	if !settings.Enabled {
		return false, fmt.Errorf("notifications are disabled")
	}
	profile, err := s.GetNotificationProfile(ctx, profileID)
	if err != nil {
		return false, err
	}
	profileSubject := renderNotificationTemplate(profile.SubjectTemplate, "notification.test", subject, body, profile.Name)
	if strings.TrimSpace(profileSubject) == "" {
		profileSubject = subject
	}
	profileBody := renderNotificationTemplate(profile.BodyTemplate, "notification.test", subject, body, profile.Name)
	if strings.TrimSpace(profileBody) == "" {
		profileBody = body
	}
	recipients := profile.Recipients
	if recipients == "" && settings.Provider == "smtp" {
		recipients = settings.Recipients
	}
	id, err := s.insertNotification(ctx, profile.ID, "notification.test", settings.Provider, recipients, profileSubject, profileBody)
	if err != nil {
		return false, err
	}
	return id != "", nil
}

func (s *Store) ListNotificationOutbox(ctx context.Context, limit int) ([]NotificationOutbox, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(profile_id,''), event, provider,
		COALESCE(recipients,''), subject, body, status, attempts, COALESCE(next_attempt_at,''),
		COALESCE(last_error,''), created_at, COALESCE(sent_at,'')
		FROM notification_outbox ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NotificationOutbox{}
	for rows.Next() {
		var item NotificationOutbox
		if err := rows.Scan(&item.ID, &item.ProfileID, &item.Event, &item.Provider,
			&item.Recipients, &item.Subject, &item.Body, &item.Status, &item.Attempts,
			&item.NextAttemptAt, &item.LastError, &item.CreatedAt, &item.SentAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ClaimNotification atomically leases one due outbox item.
func (s *Store) ClaimNotification(ctx context.Context) (NotificationOutbox, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return NotificationOutbox{}, false, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM notification_outbox
		WHERE status = 'pending' AND (next_attempt_at IS NULL OR julianday(next_attempt_at) <= julianday(?))
		ORDER BY created_at LIMIT 1`, timeText(time.Now().UTC())).Scan(&id)
	if err == sql.ErrNoRows {
		return NotificationOutbox{}, false, nil
	}
	if err != nil {
		return NotificationOutbox{}, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE notification_outbox SET status = 'sending',
		attempts = attempts + 1 WHERE id = ? AND status = 'pending'`, id); err != nil {
		return NotificationOutbox{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return NotificationOutbox{}, false, err
	}
	var item NotificationOutbox
	if err := s.db.QueryRowContext(ctx, `SELECT id, COALESCE(profile_id,''), event, provider,
		COALESCE(recipients,''), subject, body, status, attempts, COALESCE(next_attempt_at,''),
		COALESCE(last_error,''), created_at, COALESCE(sent_at,'')
		FROM notification_outbox WHERE id = ?`, id).
		Scan(&item.ID, &item.ProfileID, &item.Event, &item.Provider, &item.Recipients,
			&item.Subject, &item.Body, &item.Status, &item.Attempts, &item.NextAttemptAt,
			&item.LastError, &item.CreatedAt, &item.SentAt); err != nil {
		return NotificationOutbox{}, false, err
	}
	return item, true, nil
}

// RetryNotification re-queues a failed or pending outbox item.
func (s *Store) RetryNotification(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notification_outbox
		SET status = 'pending', attempts = 0, next_attempt_at = NULL, last_error = NULL
		WHERE id = ? AND status IN ('failed', 'pending')`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) FinishNotification(ctx context.Context, id, status, message, nextAttemptAt string) error {
	var sent any
	if status == "sent" {
		sent = Now()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE notification_outbox SET status = ?,
		last_error = NULLIF(?, ''), next_attempt_at = NULLIF(?, ''), sent_at = ? WHERE id = ?`,
		status, message, nextAttemptAt, sent, id)
	return err
}
