package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListBackups(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup.list_failed", "Could not list backups")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func clearResponseDeadlines(w http.ResponseWriter) {
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	_ = controller.SetReadDeadline(time.Time{})
}

func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request) {
	clearResponseDeadlines(w)
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	item, err := s.store.CreateBackup(r.Context(), settings, principal(r).User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "backup.run_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handlePendingRestore(w http.ResponseWriter, r *http.Request) {
	info, err := store.PendingRestore(s.cfg.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "restore.pending_failed", "Could not read staged restore")
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleDiscardRestore(w http.ResponseWriter, r *http.Request) {
	if err := store.DiscardPendingRestore(s.cfg.DataDir); err != nil {
		writeError(w, http.StatusInternalServerError, "restore.discard_failed", err.Error())
		return
	}
	p := principal(r)
	if err := s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
		ActorType: "user", ActorID: p.User.ID, Action: "restore.discarded",
		ResourceType: "restore", ResourceID: "pending", SourceIP: clientIP(r),
	}); err != nil {
		s.logger.Warn("audit restore discard", "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": false})
}

func (s *Server) handleResticStatus(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	writeJSON(w, http.StatusOK, s.store.GetResticStatus(r.Context(), settings))
}

func (s *Server) handleListResticSnapshots(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	items, err := s.store.ListResticSnapshots(r.Context(), settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, "backup.snapshots_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCheckRestic(w http.ResponseWriter, r *http.Request) {
	clearResponseDeadlines(w)
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	p := principal(r)
	output, err := s.store.CheckRestic(r.Context(), settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, "backup.check_failed", err.Error())
		return
	}
	if err := s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
		ActorType: "user", ActorID: p.User.ID, Action: "backup.checked",
		ResourceType: "backup", ResourceID: "restic", SourceIP: clientIP(r),
	}); err != nil {
		s.logger.Warn("audit restic check", "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": output})
}

type resticRestoreRequest struct {
	SnapshotID string `json:"snapshotId"`
}

func (s *Server) handleRestoreRestic(w http.ResponseWriter, r *http.Request) {
	clearResponseDeadlines(w)
	var req resticRestoreRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	p := principal(r)
	path, err := s.store.StageResticRestore(r.Context(), settings, req.SnapshotID, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "restore.stage_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"staged": path, "restartRequired": true,
		"message": "Restic snapshot validated and staged. Restart SLD-Network to apply it.",
	})
}

func (s *Server) handleInitRestic(w http.ResponseWriter, r *http.Request) {
	clearResponseDeadlines(w)
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	status, err := s.store.InitRestic(r.Context(), settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, "backup.init_failed", err.Error())
		return
	}
	p := principal(r)
	if err := s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
		ActorType: "user", ActorID: p.User.ID, Action: "backup.repo_initialized",
		ResourceType: "backup", ResourceID: "restic", SourceIP: clientIP(r),
	}); err != nil {
		s.logger.Warn("audit restic init", "error", err)
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handlePrepareResticMount(w http.ResponseWriter, r *http.Request) {
	clearResponseDeadlines(w)
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	res, err := s.store.PrepareResticMount(r.Context(), settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, "backup.mount_failed", err.Error())
		return
	}
	p := principal(r)
	if err := s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
		ActorType: "user", ActorID: p.User.ID, Action: "backup.mount_prepared",
		ResourceType: "backup", ResourceID: settings.BackupProtocol, SourceIP: clientIP(r),
		Metadata: map[string]any{"mountPoint": res.MountPoint, "repoPath": res.RepoPath},
	}); err != nil {
		s.logger.Warn("audit restic mount", "error", err)
	}
	writeJSON(w, http.StatusOK, res)
}
