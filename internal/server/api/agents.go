package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type agentConfigResponse struct {
	ServerURL          string `json:"serverUrl"`
	Token              string `json:"token"`
	WorkDir            string `json:"workDir"`
	PollSeconds        int    `json:"pollSeconds"`
	HeartbeatSeconds   int    `json:"heartbeatSeconds"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	CAPem              string `json:"caPem,omitempty"`
}

func (s *Server) requireAgent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		token := ""
		if strings.HasPrefix(strings.ToLower(header), "bearer ") {
			token = strings.TrimSpace(header[7:])
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, "agent.unauthenticated", "Agent token required")
			return
		}
		agent, err := s.store.GetAgentByToken(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "agent.unauthenticated", "Invalid agent token")
			return
		}
		if agent.Status == "revoked" {
			writeError(w, http.StatusForbidden, "agent.revoked", "Agent is revoked")
			return
		}
		ctx := context.WithValue(r.Context(), ctxAgent, agent)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func agentFrom(r *http.Request) store.Agent {
	value, _ := r.Context().Value(ctxAgent).(store.Agent)
	return value
}

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	allowed, restricted, err := s.templateScope(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent.access_failed", "Could not check agent access")
		return
	}
	out, err := s.store.ListAgentsScoped(r.Context(), allowed, restricted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent.list_failed", "Could not list agents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var req store.CreateAgentInput
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardTemplateFolder(w, r, req.FolderID) {
		return
	}
	p := principal(r)
	agent, token, err := s.store.CreateAgent(r.Context(), req, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "agent.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"agent": agent, "token": token, "config": s.agentConfig(r, agent, token),
	})
}

func (s *Server) agentConfig(r *http.Request, agent store.Agent, token string) agentConfigResponse {
	heartbeat := agent.HeartbeatSeconds
	if heartbeat < 5 || heartbeat > 300 {
		heartbeat = 15
	}
	workDir := "/var/lib/sld-agent"
	if strings.EqualFold(strings.TrimSpace(agent.Platform), "windows") {
		workDir = "C:/ProgramData/SLD-Agent/data"
	}
	return agentConfigResponse{
		ServerURL:          publicBaseURL(r),
		Token:              token,
		WorkDir:            workDir,
		PollSeconds:        2,
		HeartbeatSeconds:   heartbeat,
		InsecureSkipVerify: false,
		CAPem:              s.agentCAPem(),
	}
}

func publicBaseURL(r *http.Request) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); proto != "" {
		scheme = proto
	}
	host := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0])
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host
}

func (s *Server) agentCAPem() string {
	path := strings.TrimSpace(s.cfg.AgentCAFile)
	if path == "" {
		path = "/etc/sld-network/caddy-root.pem"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.logger.Warn("read agent CA file", "path", path, "error", err)
		}
		return ""
	}
	if len(data) > 2<<20 {
		s.logger.Warn("agent CA file is too large", "path", path, "bytes", len(data))
		return ""
	}
	return string(data)
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	if !s.guardAgent(w, r, r.PathValue("id")) {
		return
	}
	var req store.CreateAgentInput
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardTemplateFolder(w, r, req.FolderID) {
		return
	}
	p := principal(r)
	agent, err := s.store.UpdateAgent(r.Context(), r.PathValue("id"), req, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "agent.update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, agent)
}

func (s *Server) handleRevokeAgent(w http.ResponseWriter, r *http.Request) {
	if !s.guardAgent(w, r, r.PathValue("id")) {
		return
	}
	p := principal(r)
	if err := s.store.RevokeAgent(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, "agent.revoke_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type agentHeartbeatRequest struct {
	Platform         string `json:"platform"`
	Hostname         string `json:"hostname"`
	Version          string `json:"version"`
	HeartbeatSeconds int    `json:"heartbeatSeconds"`
}

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	var req agentHeartbeatRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	agent := agentFrom(r)
	updated, err := s.store.HeartbeatAgent(r.Context(), agent.ID, req.Platform, req.Hostname, req.Version, req.HeartbeatSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent.heartbeat_failed", "Could not update heartbeat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "agent": updated, "claimIntervalSeconds": 3,
		"heartbeatSeconds": updated.HeartbeatSeconds,
	})
}

func (s *Server) handleAgentClaim(w http.ResponseWriter, r *http.Request) {
	agent := agentFrom(r)
	job, printer, ok, err := s.store.ClaimAgentJob(r.Context(), agent.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent.claim_failed", "Could not claim job")
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job": job, "printer": printer,
		"payloadUrl":   "/api/v1/agent/jobs/" + job.ID + "/payload",
		"leaseSeconds": 300,
	})
}

func (s *Server) handleAgentJobPayload(w http.ResponseWriter, r *http.Request) {
	agent := agentFrom(r)
	job, printer, err := s.store.GetAgentJob(r.Context(), agent.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "agent.job_not_found", "Job not assigned to this agent")
		return
	}
	payload, err := s.buildPrintPayloadForJob(r.Context(), job, printer)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "agent.payload_failed", err.Error())
		return
	}
	sum := sha256.Sum256(payload)
	contentType := "text/plain; charset=utf-8"
	if printer.Protocol == "sidecar" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Payload-Bytes", strconv.Itoa(len(payload)))
	w.Header().Set("X-Payload-SHA256", hex.EncodeToString(sum[:]))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(payload)
}

type agentAckRequest struct {
	Status string `json:"status"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
	Error  string `json:"error"`
}

func (s *Server) handleAgentAck(w http.ResponseWriter, r *http.Request) {
	var req agentAckRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if req.Status != "sent" && req.Status != "failed" && req.Status != "uncertain" {
		writeError(w, http.StatusBadRequest, "agent.status_invalid", "Ack status must be sent, failed or uncertain")
		return
	}
	agent := agentFrom(r)
	err := s.store.AckAgentJob(r.Context(), agent.ID, r.PathValue("id"), req.Status,
		req.Bytes, req.SHA256, strings.TrimSpace(req.Error), clientIP(r))
	if err != nil {
		writeError(w, http.StatusConflict, "agent.ack_failed", err.Error())
		return
	}
	if req.Status == "failed" || req.Status == "uncertain" {
		if job, err := s.store.GetPrintJob(r.Context(), r.PathValue("id")); err == nil {
			printer, _ := s.store.GetPrinter(r.Context(), job.PrinterID)
			message := strings.TrimSpace(req.Error)
			if message == "" {
				message = "agent reported " + req.Status
			}
			s.notifyPrintFailure(r.Context(), job, printer, message)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
