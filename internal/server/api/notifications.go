package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/notifier"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type notificationSettingsRequest struct {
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

func (r notificationSettingsRequest) input() store.NotificationSettingsInput {
	return store.NotificationSettingsInput{
		Enabled: r.Enabled, Provider: r.Provider, FromAddress: r.FromAddress,
		Recipients: r.Recipients, APIKey: r.APIKey, ClearAPIKey: r.ClearAPIKey,
		WebhookURL: r.WebhookURL, NotifyHealthFailed: r.NotifyHealthFailed,
		NotifyDrift: r.NotifyDrift, NotifyRecovered: r.NotifyRecovered,
		SMTPHost: r.SMTPHost, SMTPPort: r.SMTPPort, SMTPUsername: r.SMTPUsername,
		SMTPAuth: r.SMTPAuth, SMTPTLS: r.SMTPTLS, SMTPPassword: r.SMTPPassword,
		ClearSMTPPassword: r.ClearSMTPPassword, OAuthProvider: r.OAuthProvider,
		OAuthClientID: r.OAuthClientID, OAuthTenant: r.OAuthTenant,
		OAuthTokenURL: r.OAuthTokenURL, OAuthScope: r.OAuthScope,
		OAuthClientSecret:      r.OAuthClientSecret,
		ClearOAuthClientSecret: r.ClearOAuthClientSecret,
		OAuthRefreshToken:      r.OAuthRefreshToken,
		ClearOAuthRefreshToken: r.ClearOAuthRefreshToken,
		WebhookAuth:            r.WebhookAuth,
		WebhookUsername:        r.WebhookUsername,
		WebhookSecret:          r.WebhookSecret,
		ClearWebhookSecret:     r.ClearWebhookSecret,
		WebhookAPIKeyHeader:    r.WebhookAPIKeyHeader,
		WebhookHMACSecret:      r.WebhookHMACSecret,
		ClearWebhookHMACSecret: r.ClearWebhookHMACSecret,
		WebhookHMACHeader:      r.WebhookHMACHeader,
	}
}

func (s *Server) handleGetNotificationSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetNotificationSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "notification.read_failed", "Could not read notification settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateNotificationSettings(w http.ResponseWriter, r *http.Request) {
	var req notificationSettingsRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	settings, err := s.store.SaveNotificationSettings(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.save_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type notificationProfileRequest struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Recipients      string   `json:"recipients"`
	Events          []string `json:"events"`
	SubjectTemplate string   `json:"subjectTemplate"`
	BodyTemplate    string   `json:"bodyTemplate"`
}

func (r notificationProfileRequest) input() store.NotificationProfileInput {
	return store.NotificationProfileInput{
		Name: r.Name, Enabled: r.Enabled, Recipients: r.Recipients,
		Events: r.Events, SubjectTemplate: r.SubjectTemplate, BodyTemplate: r.BodyTemplate,
	}
}

func (s *Server) handleListNotificationProfiles(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListNotificationProfiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "notification.profile_list_failed", "Could not list notification profiles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateNotificationProfile(w http.ResponseWriter, r *http.Request) {
	var req notificationProfileRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	item, err := s.store.CreateNotificationProfile(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.profile_create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateNotificationProfile(w http.ResponseWriter, r *http.Request) {
	var req notificationProfileRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	item, err := s.store.UpdateNotificationProfile(r.Context(), r.PathValue("id"), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.profile_update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteNotificationProfile(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if err := s.store.DeleteNotificationProfile(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, "notification.profile_delete_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestNotificationProfile(w http.ResponseWriter, r *http.Request) {
	queued, err := s.store.EnqueueProfileTest(r.Context(), r.PathValue("id"),
		"[SLD-Network] Profile test",
		"This is a profile test from SLD-Network.\n\nTime: "+store.Now()+"\n")
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.profile_test_failed", err.Error())
		return
	}
	if queued {
		s.notifyNotificationSender()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": queued})
}

func (s *Server) handleTestNotification(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.NotificationConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.config_failed", err.Error())
		return
	}
	subject := "[SLD-Network] Test notification"
	body := "This is a test notification from SLD-Network.\n\nTime: " + store.Now() + "\n"
	err = notifier.Send(r.Context(), notificationNotifierConfig(cfg), "notification.test", subject, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "notification.test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRetryNotification(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetNotificationSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "notification.read_failed", "Could not read notification settings")
		return
	}
	if !settings.Enabled {
		writeError(w, http.StatusConflict, "notification.disabled", "Enable notifications before retrying")
		return
	}
	if err := s.store.RetryNotification(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "notification.not_found", "Notification not found or already sent")
			return
		}
		writeError(w, http.StatusBadRequest, "notification.retry_failed", "Could not retry notification")
		return
	}
	s.notifyNotificationSender()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := s.store.ListNotificationOutbox(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "notification.list_failed", "Could not list notifications")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) notifyNotificationSender() {
	select {
	case s.notifyWake <- struct{}{}:
	default:
	}
}

const notificationSenderInterval = 15 * time.Second

// StartNotificationSender drains the notification outbox. Failed sends use
// exponential-ish backoff and stop after five attempts.
func (s *Server) StartNotificationSender(ctx context.Context) {
	go func() {
		s.processNotifications(ctx)
		ticker := time.NewTicker(notificationSenderInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.notifyWake:
				s.processNotifications(ctx)
			case <-ticker.C:
				s.processNotifications(ctx)
			}
		}
	}()
}

func (s *Server) processNotifications(ctx context.Context) int {
	sent := 0
	for i := 0; i < 20; i++ {
		item, ok, err := s.store.ClaimNotification(ctx)
		if err != nil || !ok {
			break
		}
		cfg, err := s.store.NotificationConfig(ctx)
		if err != nil {
			_ = s.store.FinishNotification(ctx, item.ID, "failed", err.Error(), "")
			continue
		}
		if !cfg.Settings.Enabled {
			_ = s.store.FinishNotification(ctx, item.ID, "failed", "notifications are disabled", "")
			continue
		}
		msgCfg := notificationNotifierConfig(cfg)
		msgCfg.Provider = item.Provider
		if item.Recipients != "" {
			msgCfg.Recipients = item.Recipients
		}
		err = notifier.Send(ctx, msgCfg, item.Event, item.Subject, item.Body)
		if err == nil {
			_ = s.store.FinishNotification(ctx, item.ID, "sent", "", "")
			sent++
			continue
		}
		if item.Attempts >= 5 {
			_ = s.store.FinishNotification(ctx, item.ID, "failed", err.Error(), "")
			continue
		}
		delay := time.Duration(item.Attempts) * time.Minute
		if delay > 10*time.Minute {
			delay = 10 * time.Minute
		}
		next := time.Now().UTC().Add(delay).Format(time.RFC3339)
		_ = s.store.FinishNotification(ctx, item.ID, "pending", err.Error(), next)
	}
	return sent
}

// recordConnectorDrift records a fingerprint and enqueues an alert on the
// transition from accepted to drifted.
func (s *Server) recordConnectorDrift(ctx context.Context, id, fingerprint, actorID, ip string) (bool, error) {
	before, err := s.store.GetConnector(ctx, id)
	if err != nil {
		return false, err
	}
	drift, err := s.store.RecordConnectorFingerprint(ctx, id, fingerprint)
	if err != nil {
		return false, err
	}
	if drift && !before.SchemaDrift {
		subject := "[SLD-Network] Schema drift: " + before.Name
		body := "Connector: " + before.Name + " (" + before.Kind + ")\n" +
			"Baseline fingerprint: " + before.SchemaFingerprint + "\n" +
			"New fingerprint: " + fingerprint + "\n" +
			"Detected at: " + store.Now() + "\n"
		if queued, _ := s.store.EnqueueNotification(ctx, "connector.drift", subject, body); queued {
			s.notifyNotificationSender()
		}
	}
	return drift, nil
}

func (s *Server) notifyConnectorHealthTransition(ctx context.Context, before, after store.Connector) {
	switch {
	case before.HealthStatus != "failed" && after.HealthStatus == "failed":
		subject := "[SLD-Network] Connector health failed: " + after.Name
		body := "Connector: " + after.Name + " (" + after.Kind + ")\n" +
			"Error: " + after.HealthError + "\nChecked at: " + store.Now() + "\n"
		if queued, _ := s.store.EnqueueNotification(ctx, "connector.health_failed", subject, body); queued {
			s.notifyNotificationSender()
		}
	case before.HealthStatus == "failed" && after.HealthStatus == "ok":
		subject := "[SLD-Network] Connector recovered: " + after.Name
		body := "Connector: " + after.Name + " (" + after.Kind + ") is healthy again.\n" +
			"Checked at: " + store.Now() + "\n"
		if queued, _ := s.store.EnqueueNotification(ctx, "connector.health_recovered", subject, body); queued {
			s.notifyNotificationSender()
		}
	}
}

func notificationNotifierConfig(cfg store.NotificationConfig) notifier.Config {
	return notifier.Config{
		Provider: cfg.Settings.Provider, From: cfg.Settings.FromAddress,
		Recipients: cfg.Settings.Recipients, WebhookURL: cfg.Settings.WebhookURL,
		WebhookAuth: cfg.Settings.WebhookAuth, WebhookUsername: cfg.Settings.WebhookUsername,
		WebhookSecret: cfg.WebhookSecret, WebhookAPIKeyHeader: cfg.Settings.WebhookAPIKeyHeader,
		WebhookHMACSecret: cfg.WebhookHMACSecret, WebhookHMACHeader: cfg.Settings.WebhookHMACHeader,
		APIKey: cfg.APIKey, SMTPHost: cfg.Settings.SMTPHost,
		SMTPPort: cfg.Settings.SMTPPort, SMTPUsername: cfg.Settings.SMTPUsername,
		SMTPPassword: cfg.SMTPPassword, SMTPAuth: cfg.Settings.SMTPAuth,
		SMTPTLS: cfg.Settings.SMTPTLS, OAuthProvider: cfg.Settings.OAuthProvider,
		OAuthClientID: cfg.Settings.OAuthClientID, OAuthClientSecret: cfg.OAuthClientSecret,
		OAuthRefreshToken: cfg.OAuthRefreshToken, OAuthTokenURL: cfg.Settings.OAuthTokenURL,
		OAuthScope: cfg.Settings.OAuthScope, OAuthTenant: cfg.Settings.OAuthTenant,
	}
}
