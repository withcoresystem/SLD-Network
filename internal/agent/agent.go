// Package agent implements the SLD print agent: claim server jobs, persist the
// payload locally, print through the OS transport, then acknowledge. Accepted
// jobs keep printing when the server is temporarily unreachable.
package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/print"
	"github.com/withcoresystem/sld-network/internal/version"
)

var Version = version.Version

const (
	statePending = "pending"
	stateSent    = "sent"
	stateFailed  = "failed"

	localRetryDelay  = 30 * time.Second
	maxLocalAttempts = 3
	maxQueuedJobs    = 20
	maxPayloadBytes  = 64 << 20
)

type Config struct {
	ServerURL          string `json:"serverUrl"`
	Token              string `json:"token"`
	WorkDir            string `json:"workDir"`
	PollSeconds        int    `json:"pollSeconds"`
	HeartbeatSeconds   int    `json:"heartbeatSeconds"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	CAPem              string `json:"caPem,omitempty"`
	SidecarToken       string `json:"sidecarToken"`
}

type localJob struct {
	ID             string         `json:"id"`
	PrinterAddress string         `json:"printerAddress"`
	PrinterName    string         `json:"printerName,omitempty"`
	Protocol       string         `json:"protocol,omitempty"`
	ProtocolConfig map[string]any `json:"protocolConfig,omitempty"`
	DPI            int            `json:"dpi,omitempty"`
	MediaType      string         `json:"mediaType,omitempty"`
	Copies         int            `json:"copies,omitempty"`
	State          string         `json:"state"`
	Attempts       int            `json:"attempts"`
	NextAttemptAt  string         `json:"nextAttemptAt,omitempty"`
	Bytes          int            `json:"bytes,omitempty"`
	SHA256         string         `json:"sha256,omitempty"`
	LastError      string         `json:"lastError,omitempty"`
	CreatedAt      string         `json:"createdAt"`
}

type claimResponse struct {
	Job struct {
		ID     string `json:"id"`
		Copies int    `json:"copies"`
	} `json:"job"`
	Printer struct {
		Name           string         `json:"name"`
		Address        string         `json:"address"`
		Protocol       string         `json:"protocol"`
		ProtocolConfig map[string]any `json:"protocolConfig"`
		DPI            int            `json:"dpi"`
		MediaType      string         `json:"mediaType"`
	} `json:"printer"`
	PayloadURL string `json:"payloadUrl"`
}

type Agent struct {
	cfg           Config
	client        *http.Client
	queueDir      string
	jobs          map[string]*localJob
	lastHeartbeat time.Time
	lastClaimLog  time.Time
}

func New(cfg Config) (*Agent, error) {
	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	cfg.Token = strings.TrimSpace(cfg.Token)
	if cfg.ServerURL == "" || cfg.Token == "" {
		return nil, fmt.Errorf("serverUrl and token are required")
	}
	if cfg.WorkDir == "" {
		return nil, fmt.Errorf("workDir is required")
	}
	if cfg.PollSeconds <= 0 {
		cfg.PollSeconds = 2
	}
	if cfg.HeartbeatSeconds <= 0 {
		cfg.HeartbeatSeconds = 15
	}
	if cfg.HeartbeatSeconds < 5 {
		cfg.HeartbeatSeconds = 5
	}
	if cfg.HeartbeatSeconds > 300 {
		cfg.HeartbeatSeconds = 300
	}
	queueDir := filepath.Join(cfg.WorkDir, "queue")
	if err := os.MkdirAll(queueDir, 0o700); err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.InsecureSkipVerify {
		tlsConfig.InsecureSkipVerify = true
	}
	if pemData := strings.TrimSpace(cfg.CAPem); pemData != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(pemData)) {
			return nil, fmt.Errorf("caPem does not contain a valid certificate")
		}
		tlsConfig.RootCAs = pool
	}
	transport.TLSClientConfig = tlsConfig
	return &Agent{
		cfg: cfg, queueDir: queueDir, jobs: map[string]*localJob{},
		client: &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}, nil
}

func (a *Agent) Run(ctx context.Context) error {
	if err := a.loadQueue(); err != nil {
		return err
	}
	a.heartbeat(ctx)
	a.enqueuePendingLog()
	ticker := time.NewTicker(time.Duration(a.cfg.PollSeconds) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if time.Since(a.lastHeartbeat) >= time.Duration(a.cfg.HeartbeatSeconds)*time.Second {
				a.heartbeat(ctx)
			}
			a.processQueue(ctx)
			a.claim(ctx)
			a.processQueue(ctx)
		}
	}
}

func (a *Agent) loadQueue() error {
	entries, err := os.ReadDir(a.queueDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(a.queueDir, entry.Name()))
		if err != nil {
			continue
		}
		var job localJob
		if err := json.Unmarshal(raw, &job); err != nil || job.ID == "" {
			continue
		}
		a.jobs[job.ID] = &job
	}
	log.Printf("agent queue loaded: %d job(s)", len(a.jobs))
	return nil
}

func (a *Agent) enqueuePendingLog() {
	pending, sent, failed := 0, 0, 0
	for _, job := range a.jobs {
		switch job.State {
		case statePending:
			pending++
		case stateSent:
			sent++
		case stateFailed:
			failed++
		}
	}
	log.Printf("queue: pending=%d sent-unacked=%d failed-unacked=%d", pending, sent, failed)
}

func (a *Agent) heartbeat(ctx context.Context) {
	hostname, _ := os.Hostname()
	body := map[string]any{
		"platform": runtime.GOOS, "hostname": hostname, "version": Version,
		"heartbeatSeconds": a.cfg.HeartbeatSeconds,
	}
	defer func() { a.lastHeartbeat = time.Now() }()
	if _, err := a.doJSON(ctx, http.MethodPost, "/api/v1/agent/heartbeat", body, nil); err != nil {
		log.Printf("heartbeat failed: %v", err)
	}
}

func (a *Agent) processQueue(ctx context.Context) {
	ids := make([]string, 0, len(a.jobs))
	for id := range a.jobs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return a.jobs[ids[i]].CreatedAt < a.jobs[ids[j]].CreatedAt
	})
	for _, id := range ids {
		job := a.jobs[id]
		if job == nil {
			continue
		}
		switch job.State {
		case statePending:
			if job.NextAttemptAt != "" {
				next, err := time.Parse(time.RFC3339, job.NextAttemptAt)
				if err == nil && time.Now().Before(next) {
					continue
				}
			}
			a.printJob(ctx, job)
		case stateSent, stateFailed:
			a.ackJob(ctx, job)
		}
	}
}

func (a *Agent) printJob(ctx context.Context, job *localJob) {
	payload, err := os.ReadFile(a.payloadPath(job.ID))
	if err != nil {
		job.LastError = "read payload: " + err.Error()
		job.State = stateFailed
		_ = a.saveJob(job)
		a.ackJob(ctx, job)
		return
	}
	var sendErr error
	if job.Protocol == "sidecar" {
		cfg, err := print.ParseSidecarConfig(job.ProtocolConfig)
		if err != nil {
			sendErr = err
		} else {
			meta := map[string]any{
				"name": job.PrinterName, "address": job.PrinterAddress,
				"dpi": job.DPI, "mediaType": job.MediaType, "copies": job.Copies,
			}
			sendErr = print.SendSidecar(cfg, a.cfg.SidecarToken, job.ID, meta, job.ProtocolConfig, payload, job.Copies)
		}
	} else {
		sendErr = print.Send(job.PrinterAddress, payload)
	}
	if sendErr != nil {
		err = sendErr
		job.Attempts++
		job.LastError = err.Error()
		if job.Attempts >= maxLocalAttempts {
			job.State = stateFailed
			job.NextAttemptAt = ""
		} else {
			job.NextAttemptAt = time.Now().UTC().Add(localRetryDelay).Format(time.RFC3339)
		}
		_ = a.saveJob(job)
		log.Printf("print %s failed (attempt %d): %v", job.ID, job.Attempts, err)
		if job.State == stateFailed {
			a.ackJob(ctx, job)
		}
		return
	}
	sum := sha256.Sum256(payload)
	job.State = stateSent
	job.Bytes = len(payload)
	job.SHA256 = hex.EncodeToString(sum[:])
	job.LastError = ""
	job.NextAttemptAt = ""
	if err := a.saveJob(job); err != nil {
		log.Printf("save job %s: %v", job.ID, err)
		return
	}
	log.Printf("printed job %s (%d bytes)", job.ID, len(payload))
	a.ackJob(ctx, job)
}

func (a *Agent) ackJob(ctx context.Context, job *localJob) {
	body := map[string]any{
		"status": job.State, "bytes": job.Bytes, "sha256": job.SHA256, "error": job.LastError,
	}
	status, err := a.doJSON(ctx, http.MethodPost, "/api/v1/agent/jobs/"+job.ID+"/ack", body, nil)
	if err != nil {
		if status == http.StatusConflict || status == http.StatusNotFound {
			log.Printf("ack %s rejected (%d): %v; dropping local job", job.ID, status, err)
			a.removeJob(job.ID)
			return
		}
		log.Printf("ack %s deferred: %v", job.ID, err)
		return
	}
	a.removeJob(job.ID)
}

func (a *Agent) claim(ctx context.Context) {
	if len(a.jobs) >= maxQueuedJobs {
		return
	}
	var claim claimResponse
	status, err := a.doJSON(ctx, http.MethodPost, "/api/v1/agent/claim", nil, &claim)
	if err != nil {
		if status != http.StatusNoContent && time.Since(a.lastClaimLog) > time.Minute {
			log.Printf("claim failed: %v", err)
			a.lastClaimLog = time.Now()
		}
		return
	}
	if claim.Job.ID == "" {
		return
	}
	if _, exists := a.jobs[claim.Job.ID]; exists {
		return
	}
	payload, sha, err := a.downloadPayload(ctx, claim.PayloadURL)
	if err != nil {
		log.Printf("download %s failed: %v", claim.Job.ID, err)
		return
	}
	if err := os.WriteFile(a.payloadPath(claim.Job.ID), payload, 0o600); err != nil {
		log.Printf("store payload %s: %v", claim.Job.ID, err)
		return
	}
	job := &localJob{
		ID: claim.Job.ID, PrinterAddress: claim.Printer.Address,
		PrinterName: claim.Printer.Name, Protocol: claim.Printer.Protocol,
		ProtocolConfig: claim.Printer.ProtocolConfig, DPI: claim.Printer.DPI,
		MediaType: claim.Printer.MediaType, Copies: claim.Job.Copies,
		State: statePending, Bytes: len(payload), SHA256: sha,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	a.jobs[job.ID] = job
	if err := a.saveJob(job); err != nil {
		log.Printf("save job %s: %v", job.ID, err)
		return
	}
	log.Printf("claimed job %s for %s", job.ID, job.PrinterAddress)
}

func (a *Agent) downloadPayload(ctx context.Context, path string) ([]byte, string, error) {
	if path == "" {
		return nil, "", fmt.Errorf("missing payload URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.ServerURL+path, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("payload status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPayloadBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxPayloadBytes {
		return nil, "", fmt.Errorf("payload exceeds %d bytes", maxPayloadBytes)
	}
	sha := resp.Header.Get("X-Payload-SHA256")
	if sha != "" {
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != sha {
			return nil, "", fmt.Errorf("payload sha256 mismatch")
		}
	}
	return data, sha, nil
}

func (a *Agent) doJSON(ctx context.Context, method, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.ServerURL+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return resp.StatusCode, nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, fmt.Errorf("server %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (a *Agent) payloadPath(id string) string {
	return filepath.Join(a.queueDir, id+".bin")
}

func (a *Agent) metaPath(id string) string {
	return filepath.Join(a.queueDir, id+".json")
}

func (a *Agent) saveJob(job *localJob) error {
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	path := a.metaPath(job.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *Agent) removeJob(id string) {
	delete(a.jobs, id)
	_ = os.Remove(a.metaPath(id))
	_ = os.Remove(a.payloadPath(id))
}
