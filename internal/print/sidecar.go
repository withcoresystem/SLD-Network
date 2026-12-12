package print

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/export"
	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

// SidecarConfig describes a print-protocol sidecar target. The sidecar turns
// the neutral PNG payload into the device-specific command set and prints it.
type SidecarConfig struct {
	URL                string `json:"url"`
	Pack               string `json:"pack"`
	Target             string `json:"target"`
	TimeoutSeconds     int    `json:"timeoutSeconds"`
	CACert             string `json:"caCert"`
	ClientCert         string `json:"clientCert"`
	ClientKey          string `json:"clientKey"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	ContentType        string `json:"contentType"`
	ContentEncoding    string `json:"contentEncoding"`
}

func ParseSidecarConfig(raw map[string]any) (SidecarConfig, error) {
	if raw == nil {
		return SidecarConfig{}, fmt.Errorf("sidecar protocolConfig is required")
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return SidecarConfig{}, err
	}
	var cfg SidecarConfig
	if err := json.Unmarshal(encoded, &cfg); err != nil {
		return SidecarConfig{}, err
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	if !strings.HasPrefix(cfg.URL, "http://") && !strings.HasPrefix(cfg.URL, "https://") {
		return SidecarConfig{}, fmt.Errorf("sidecar url must start with http:// or https://")
	}
	if cfg.TimeoutSeconds <= 0 || cfg.TimeoutSeconds > 120 {
		cfg.TimeoutSeconds = 20
	}
	if cfg.ContentType == "" {
		cfg.ContentType = "image/png"
	}
	if cfg.ContentType != "image/png" && cfg.ContentType != "image/svg+xml" {
		return SidecarConfig{}, fmt.Errorf("unsupported sidecar content type %q", cfg.ContentType)
	}
	if cfg.ContentEncoding != "" && cfg.ContentEncoding != "gzip" {
		return SidecarConfig{}, fmt.Errorf("unsupported sidecar content encoding %q", cfg.ContentEncoding)
	}
	return cfg, nil
}

// RenderSidecarPayload renders the label as the negotiated payload. PNG is the
// default; SVG is outlined and can be gzipped so the client/agent can rasterize
// it without server-side full-page rendering.
func RenderSidecarPayload(t *label.Template, profile Profile, config map[string]any) ([]byte, string, string, error) {
	if t == nil {
		return nil, "", "", fmt.Errorf("template is nil")
	}
	cfg, err := ParseSidecarConfig(config)
	if err != nil {
		return nil, "", "", err
	}
	encoding := strings.ToLower(strings.TrimSpace(cfg.ContentEncoding))
	if cfg.ContentType == "image/svg+xml" {
		raw, err := export.SVGOutlined(t, nil, 0)
		if err != nil {
			return nil, "", "", err
		}
		if encoding == "gzip" {
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			if _, err := zw.Write(raw); err != nil {
				return nil, "", "", err
			}
			if err := zw.Close(); err != nil {
				return nil, "", "", err
			}
			raw = buf.Bytes()
		}
		return raw, cfg.ContentType, encoding, nil
	}
	dpi := profile.DPI
	if dpi <= 0 {
		dpi = t.DPI
	}
	if dpi <= 0 {
		dpi = 203
	}
	layout := t.Layout.Normalized(t.Size)
	var raw []byte
	if layout.Multi(t.Size) {
		page, err := render.RenderPagePNG(t, render.PageOptions{
			DPI: dpi, Data: []map[string]any{{}}, StartIndex: 0,
		})
		if err != nil {
			return nil, "", "", err
		}
		raw = page.PNG
	} else {
		res, err := render.RenderPNG(t, render.Options{DPI: dpi, Transparent: false})
		if err != nil {
			return nil, "", "", err
		}
		raw = res.PNG
	}
	if encoding == "gzip" {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(raw); err != nil {
			return nil, "", "", err
		}
		if err := zw.Close(); err != nil {
			return nil, "", "", err
		}
		raw = buf.Bytes()
	}
	return raw, cfg.ContentType, encoding, nil
}

type sidecarPrintRequest struct {
	ContractVersion int            `json:"contractVersion"`
	JobID           string         `json:"jobId"`
	Pack            string         `json:"pack"`
	Target          string         `json:"target,omitempty"`
	Printer         map[string]any `json:"printer,omitempty"`
	Config          map[string]any `json:"config,omitempty"`
	ContentType     string         `json:"contentType"`
	ContentEncoding string         `json:"contentEncoding,omitempty"`
	PayloadBase64   string         `json:"payloadBase64"`
	Copies          int            `json:"copies"`
}

func sidecarHTTPClient(cfg SidecarConfig) (*http.Client, error) {
	if cfg.CACert == "" && cfg.ClientCert == "" && cfg.ClientKey == "" && !cfg.InsecureSkipVerify {
		return &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second}, nil
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.InsecureSkipVerify {
		tlsConfig.InsecureSkipVerify = true
	}
	if cfg.CACert != "" {
		pem, err := os.ReadFile(cfg.CACert)
		if err != nil {
			return nil, fmt.Errorf("read sidecar caCert: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("sidecar caCert contains no valid PEM certificates")
		}
		tlsConfig.RootCAs = pool
	}
	if cfg.ClientCert != "" || cfg.ClientKey != "" {
		if cfg.ClientCert == "" || cfg.ClientKey == "" {
			return nil, fmt.Errorf("sidecar clientCert and clientKey must be set together")
		}
		cert, err := tls.LoadX509KeyPair(cfg.ClientCert, cfg.ClientKey)
		if err != nil {
			return nil, fmt.Errorf("load sidecar client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	return &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second, Transport: transport}, nil
}

// SendSidecar posts a rendered PNG to the print protocol sidecar. The sidecar
// is responsible for idempotency by jobId; the agent may retry after a lost ACK.
func SendSidecar(cfg SidecarConfig, token, jobID string, printer map[string]any, config map[string]any, payload []byte, copies int) error {
	client, err := sidecarHTTPClient(cfg)
	if err != nil {
		return err
	}
	meta := map[string]any{}
	for key, value := range printer {
		meta[key] = value
	}
	if info, err := png.DecodeConfig(bytes.NewReader(payload)); err == nil {
		meta["widthPx"] = info.Width
		meta["heightPx"] = info.Height
	}
	body, err := json.Marshal(sidecarPrintRequest{
		ContractVersion: 2, JobID: jobID, Pack: cfg.Pack, Target: cfg.Target, Printer: meta, Config: config,
		ContentType: cfg.ContentType, ContentEncoding: cfg.ContentEncoding,
		PayloadBase64: base64.StdEncoding.EncodeToString(payload),
		Copies:        copies,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", jobID)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sidecar request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("sidecar returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
