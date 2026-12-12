package api

import (
	"net/http"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type systemSettingsRequest struct {
	SidecarPrintEnabled     bool   `json:"sidecarPrintEnabled"`
	SessionTimeoutMinutes   int    `json:"sessionTimeoutMinutes"`
	RetentionEnabled        bool   `json:"retentionEnabled"`
	RetentionDays           int    `json:"retentionDays"`
	RetentionCron           string `json:"retentionCron"`
	BackupEnabled           bool   `json:"backupEnabled"`
	BackupCron              string `json:"backupCron"`
	BackupRepoPath          string `json:"backupRepoPath"`
	BackupMountPoint        string `json:"backupMountPoint"`
	BackupRepoPassword      string `json:"backupRepoPassword"`
	BackupProtocol          string `json:"backupProtocol"`
	BackupServer            string `json:"backupServer"`
	BackupShare             string `json:"backupShare"`
	BackupSMBUsername       string `json:"backupSmbUsername"`
	BackupSMBPassword       string `json:"backupSmbPassword"`
	BackupSecurity          string `json:"backupSecurity"`
	BackupKerberosPrincipal string `json:"backupKerberosPrincipal"`
	BackupKerberosKeytab    string `json:"backupKerberosKeytab"`
	BackupKerberosPassword  string `json:"backupKerberosPassword"`
	BackupRetentionDaily    int    `json:"backupRetentionDaily"`
	BackupRetentionWeekly   int    `json:"backupRetentionWeekly"`
	BackupRetentionMonthly  int    `json:"backupRetentionMonthly"`
}

func (s *Server) handleGetSystemSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleRunRetention(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return
	}
	deleted, err := s.store.PurgePrintHistory(r.Context(), time.Now().AddDate(0, 0, -settings.RetentionDays))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "retention.failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "retentionDays": settings.RetentionDays})
}

func (s *Server) handleUpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	var req systemSettingsRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	settings, err := s.store.UpdateSystemSettings(r.Context(), store.SystemSettings{
		SidecarPrintEnabled:     req.SidecarPrintEnabled,
		SessionTimeoutMinutes:   req.SessionTimeoutMinutes,
		RetentionEnabled:        req.RetentionEnabled,
		RetentionDays:           req.RetentionDays,
		RetentionCron:           req.RetentionCron,
		BackupEnabled:           req.BackupEnabled,
		BackupCron:              req.BackupCron,
		BackupRepoPath:          req.BackupRepoPath,
		BackupMountPoint:        req.BackupMountPoint,
		BackupRepoPassword:      req.BackupRepoPassword,
		BackupProtocol:          req.BackupProtocol,
		BackupServer:            req.BackupServer,
		BackupShare:             req.BackupShare,
		BackupSMBUsername:       req.BackupSMBUsername,
		BackupSMBPassword:       req.BackupSMBPassword,
		BackupSecurity:          req.BackupSecurity,
		BackupKerberosPrincipal: req.BackupKerberosPrincipal,
		BackupKerberosKeytab:    req.BackupKerberosKeytab,
		BackupKerberosPassword:  req.BackupKerberosPassword,
		BackupRetentionDaily:    req.BackupRetentionDaily,
		BackupRetentionWeekly:   req.BackupRetentionWeekly,
		BackupRetentionMonthly:  req.BackupRetentionMonthly,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "settings.update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}
