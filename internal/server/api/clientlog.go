package api

import (
	"net/http"
	"strings"
)

type clientLogRequest struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	Context any    `json:"context,omitempty"`
	Stack   string `json:"stack,omitempty"`
	Route   string `json:"route,omitempty"`
	At      string `json:"at,omitempty"`
}

func (s *Server) handleClientLog(w http.ResponseWriter, r *http.Request) {
	var req clientLogRequest
	if err := decodeJSON(w, r, &req, 64<<10); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid client log")
		return
	}
	level := strings.ToLower(strings.TrimSpace(req.Level))
	args := []any{
		"client_message", req.Message,
		"client_context", req.Context,
		"client_stack", req.Stack,
		"client_route", req.Route,
		"client_at", req.At,
		"ip", clientIP(r),
	}
	switch level {
	case "error":
		s.logger.Error("client log", args...)
	case "warn", "warning":
		s.logger.Warn("client log", args...)
	default:
		s.logger.Info("client log", args...)
	}
	w.WriteHeader(http.StatusNoContent)
}
