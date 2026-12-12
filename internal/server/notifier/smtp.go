package notifier

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func sendSMTP(ctx context.Context, cfg Config, subject, body string) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	if host == "" {
		return fmt.Errorf("SMTP host is missing")
	}
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	fromAddress := strings.TrimSpace(cfg.From)
	if parsed, err := mailParse(fromAddress); err == nil {
		fromAddress = parsed
	}
	if fromAddress == "" {
		return fmt.Errorf("from address is missing")
	}
	recipients := splitRecipients(cfg.Recipients)
	if len(recipients) == 0 {
		return fmt.Errorf("recipients are missing")
	}
	var auth smtp.Auth
	username := strings.TrimSpace(cfg.SMTPUsername)
	switch strings.ToLower(strings.TrimSpace(cfg.SMTPAuth)) {
	case "", "password":
		if username != "" {
			auth = smtp.PlainAuth("", username, cfg.SMTPPassword, host)
		}
	case "oauth2":
		if username == "" {
			return fmt.Errorf("SMTP username is required for OAuth2")
		}
		token, err := oauthAccessToken(ctx, cfg)
		if err != nil {
			return err
		}
		auth = &xoauth2Auth{username: username, token: token}
	default:
		return fmt.Errorf("SMTP auth must be password or oauth2")
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	var client *smtp.Client
	mode := strings.ToLower(strings.TrimSpace(cfg.SMTPTLS))
	if mode == "" {
		mode = "starttls"
	}
	switch mode {
	case "tls", "implicit":
		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return err
		}
		client, err = smtp.NewClient(conn, host)
		if err != nil {
			conn.Close()
			return err
		}
	case "starttls":
		plain, err := smtp.Dial(addr)
		if err != nil {
			return err
		}
		if ok, _ := plain.Extension("STARTTLS"); !ok {
			plain.Close()
			return fmt.Errorf("SMTP server does not advertise STARTTLS")
		}
		if err := plain.StartTLS(tlsConfig); err != nil {
			plain.Close()
			return err
		}
		client = plain
	case "none":
		plain, err := smtp.Dial(addr)
		if err != nil {
			return err
		}
		client = plain
	default:
		return fmt.Errorf("SMTP TLS mode must be starttls, tls or none")
	}
	defer client.Close()
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); !ok {
			return fmt.Errorf("SMTP server does not advertise AUTH")
		}
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP auth: %w", err)
		}
	}
	if err := client.Mail(fromAddress); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := buildMessage(cfg.From, fromAddress, recipients, subject, body)
	if _, err := writer.Write([]byte(message)); err != nil {
		writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func buildMessage(from, envelopeFrom string, recipients []string, subject, body string) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(recipients, ", ") + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	if envelopeFrom != "" && envelopeFrom != from {
		b.WriteString("Sender: " + envelopeFrom + "\r\n")
	}
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	b.WriteString("\r\n")
	return b.String()
}

type xoauth2Auth struct {
	username string
	token    string
}

func (a *xoauth2Auth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + a.username + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2Auth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		return nil, fmt.Errorf("XOAUTH2 rejected: %s", strings.TrimSpace(string(fromServer)))
	}
	return nil, nil
}

func oauthAccessToken(ctx context.Context, cfg Config) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.OAuthProvider))
	tokenURL := strings.TrimSpace(cfg.OAuthTokenURL)
	scope := strings.TrimSpace(cfg.OAuthScope)
	tenant := strings.TrimSpace(cfg.OAuthTenant)
	if tenant == "" {
		tenant = "common"
	}
	switch provider {
	case "google", "gmail":
		if tokenURL == "" {
			tokenURL = "https://oauth2.googleapis.com/token"
		}
		if scope == "" {
			scope = "https://mail.google.com/"
		}
	case "microsoft", "m365", "outlook":
		if tokenURL == "" {
			tokenURL = "https://login.microsoftonline.com/" + url.PathEscape(tenant) + "/oauth2/v2.0/token"
		}
		if scope == "" {
			scope = "https://outlook.office.com/SMTP.Send offline_access"
		}
	case "custom":
		if tokenURL == "" {
			return "", fmt.Errorf("OAuth2 token URL is required")
		}
	default:
		return "", fmt.Errorf("OAuth2 provider must be google, microsoft or custom")
	}
	if cfg.OAuthClientID == "" || cfg.OAuthClientSecret == "" || cfg.OAuthRefreshToken == "" {
		return "", fmt.Errorf("OAuth2 client ID, client secret and refresh token are required")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", cfg.OAuthClientID)
	form.Set("client_secret", cfg.OAuthClientSecret)
	form.Set("refresh_token", cfg.OAuthRefreshToken)
	if scope != "" {
		form.Set("scope", scope)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("OAuth2 token endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var token struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(raw, &token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", fmt.Errorf("OAuth2 token response missing access_token: %s %s", token.Error, token.ErrorDescription)
	}
	return token.AccessToken, nil
}

func mailParse(value string) (string, error) {
	// Keep this dependency-free; ParseAddress is in net/mail. Importing it in
	// this file would be fine, but a tiny fallback is used for display names.
	if i := strings.LastIndex(value, "<"); i >= 0 && strings.HasSuffix(value, ">") {
		inner := strings.TrimSpace(value[i+1 : len(value)-1])
		if strings.Contains(inner, "@") {
			return inner, nil
		}
	}
	if strings.Contains(value, "@") {
		return value, nil
	}
	return "", fmt.Errorf("invalid from address")
}
