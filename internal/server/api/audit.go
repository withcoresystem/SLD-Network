package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

func auditFilter(r *http.Request) store.AuditFilter {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	return store.AuditFilter{
		Query: q.Get("q"), Action: q.Get("action"), Outcome: q.Get("outcome"),
		Severity: q.Get("severity"), ActorID: q.Get("actorId"),
		From: q.Get("from"), To: q.Get("to"), Limit: limit, Offset: offset,
	}
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	filter := auditFilter(r)
	items, total, err := s.store.ListAuditEvents(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "audit.list_failed", "Could not read audit events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": filter.Limit, "offset": filter.Offset,
	})
}

func (s *Server) handleExportAudit(w http.ResponseWriter, r *http.Request) {
	filter := auditFilter(r)
	filter.Limit = 500
	filter.Offset = 0
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "sld-audit.jsonl"))
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	exported := 0
	for exported < 10000 {
		items, total, err := s.store.ListAuditEvents(r.Context(), filter)
		if err != nil {
			return
		}
		for _, item := range items {
			if err := enc.Encode(item); err != nil {
				return
			}
			exported++
		}
		if len(items) < filter.Limit || filter.Offset+len(items) >= total {
			break
		}
		filter.Offset += filter.Limit
	}
}
