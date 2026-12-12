package notifier

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type smtpCapture struct {
	authMechanism string
	authPayload   string
	mailFrom      string
	recipients    []string
	message       string
}

func fakeSMTP(t *testing.T, validate func(*smtpCapture) bool) (string, <-chan smtpCapture) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan smtpCapture, 1)
	go func() {
		defer listener.Close()
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewScanner(conn)
		writer := bufio.NewWriter(conn)
		reply := func(value string) {
			_, _ = writer.WriteString(value + "\r\n")
			_ = writer.Flush()
		}
		reply("220 fake-smtp")
		var capture smtpCapture
		inData := false
		for reader.Scan() {
			line := reader.Text()
			if inData {
				if line == "." {
					inData = false
					reply("250 queued")
					continue
				}
				capture.message += line + "\n"
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = writer.WriteString("250-fake-smtp\r\n250-AUTH PLAIN XOAUTH2\r\n250 OK\r\n")
				_ = writer.Flush()
			case strings.HasPrefix(upper, "AUTH "):
				parts := strings.SplitN(line, " ", 3)
				capture.authMechanism = strings.ToUpper(parts[1])
				if len(parts) == 3 {
					capture.authPayload = parts[2]
				}
				if validate != nil && !validate(&capture) {
					reply("535 5.7.8 authentication failed")
					continue
				}
				reply("235 2.7.0 authenticated")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				capture.mailFrom = strings.TrimSpace(line[len("MAIL FROM:"):])
				reply("250 ok")
			case strings.HasPrefix(upper, "RCPT TO:"):
				capture.recipients = append(capture.recipients, strings.TrimSpace(line[len("RCPT TO:"):]))
				reply("250 ok")
			case strings.HasPrefix(upper, "DATA"):
				reply("354 send data")
				inData = true
			case strings.HasPrefix(upper, "QUIT"):
				reply("221 bye")
				out <- capture
				return
			default:
				reply("250 ok")
			}
		}
		out <- capture
	}()
	return listener.Addr().String(), out
}

func hostPort(t *testing.T, address string) (string, int) {
	t.Helper()
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	var port int
	if _, err := fmt.Sscanf(portText, "%d", &port); err != nil {
		t.Fatal(err)
	}
	return host, port
}

func TestSMTPPasswordAndOAuth2(t *testing.T) {
	addr, messages := fakeSMTP(t, func(capture *smtpCapture) bool { return true })
	host, port := hostPort(t, addr)
	err := Send(context.Background(), Config{
		Provider: "smtp", From: "SLD <alerts@example.com>", Recipients: "ops@example.com",
		SMTPHost: host, SMTPPort: port, SMTPAuth: "password", SMTPTLS: "none",
		SMTPUsername: "alerts@example.com", SMTPPassword: "app-password",
	}, "connector.drift", "Schema drift", "MariaDB ERP changed")
	if err != nil {
		t.Fatal(err)
	}
	capture := <-messages
	if capture.authMechanism != "PLAIN" {
		t.Fatalf("auth mechanism: %s", capture.authMechanism)
	}
	if capture.mailFrom != "<alerts@example.com>" {
		t.Fatalf("mail from: %s", capture.mailFrom)
	}
	if len(capture.recipients) != 1 || capture.recipients[0] != "<ops@example.com>" {
		t.Fatalf("recipients: %+v", capture.recipients)
	}
	if !strings.Contains(capture.message, "Subject: Schema drift") || !strings.Contains(capture.message, "MariaDB ERP changed") {
		t.Fatalf("message: %s", capture.message)
	}

	var tokenForm string
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		tokenForm = r.Form.Encode()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "token-123"})
	}))
	defer tokenServer.Close()
	addr2, messages2 := fakeSMTP(t, func(capture *smtpCapture) bool {
		raw, err := base64.StdEncoding.DecodeString(capture.authPayload)
		return err == nil && strings.Contains(string(raw), "user=alerts@example.com") &&
			strings.Contains(string(raw), "auth=Bearer token-123")
	})
	host2, port2 := hostPort(t, addr2)
	err = Send(context.Background(), Config{
		Provider: "smtp", From: "alerts@example.com", Recipients: "ops@example.com",
		SMTPHost: host2, SMTPPort: port2, SMTPAuth: "oauth2", SMTPTLS: "none",
		SMTPUsername:  "alerts@example.com",
		OAuthProvider: "custom", OAuthClientID: "client", OAuthClientSecret: "secret",
		OAuthRefreshToken: "refresh", OAuthTokenURL: tokenServer.URL,
	}, "connector.health_failed", "Health failed", "details")
	if err != nil {
		t.Fatal(err)
	}
	capture2 := <-messages2
	if capture2.authMechanism != "XOAUTH2" {
		t.Fatalf("oauth auth mechanism: %s", capture2.authMechanism)
	}
	if !strings.Contains(tokenForm, "grant_type=refresh_token") || !strings.Contains(tokenForm, "client_id=client") {
		t.Fatalf("token form: %s", tokenForm)
	}
}
