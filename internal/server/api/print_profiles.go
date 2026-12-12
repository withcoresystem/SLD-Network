package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/formatdata"
	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type printProfileRequest struct {
	Name            string                            `json:"name"`
	Description     string                            `json:"description"`
	ConnectorID     string                            `json:"connectorId"`
	Query           string                            `json:"query"`
	Params          map[string]string                 `json:"params"`
	Formats         map[string]formatdata.FieldFormat `json:"formats"`
	TemplateID      string                            `json:"templateId"`
	TemplateVersion int                               `json:"templateVersion"`
	PrinterID       string                            `json:"printerId"`
	Copies          int                               `json:"copies"`
	RowLimit        int                               `json:"rowLimit"`
	Mode            string                            `json:"mode"`
	Enabled         *bool                             `json:"enabled"`
	FolderID        string                            `json:"folderId"`
}

func (r printProfileRequest) input() store.PrintProfileInput {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return store.PrintProfileInput{
		Name: r.Name, Description: r.Description, ConnectorID: r.ConnectorID,
		Query: r.Query, Params: r.Params, Formats: r.Formats, TemplateID: r.TemplateID,
		TemplateVersion: r.TemplateVersion, PrinterID: r.PrinterID, Copies: r.Copies,
		RowLimit: r.RowLimit, Mode: r.Mode, Enabled: enabled, FolderID: r.FolderID,
	}
}

type printProfileRunRequest struct {
	Params map[string]string `json:"params"`
	Copies int               `json:"copies"`
}

func (s *Server) handleListPrintProfiles(w http.ResponseWriter, r *http.Request) {
	allowed, restricted, err := s.templateScope(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "profile.access_failed", "Could not check profile access")
		return
	}
	out, err := s.store.ListPrintProfilesScoped(r.Context(), allowed, restricted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "profile.list_failed", "Could not list print profiles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePrintProfile(w http.ResponseWriter, r *http.Request) {
	var req printProfileRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardProfileTargets(w, r, req) {
		return
	}
	p := principal(r)
	profile, err := s.store.CreatePrintProfile(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeProfileError(w, err, "profile.create_failed", "Could not create print profile")
		return
	}
	writeJSON(w, http.StatusCreated, profile)
}

func (s *Server) handleUpdatePrintProfile(w http.ResponseWriter, r *http.Request) {
	var req printProfileRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardPrintProfile(w, r) || !s.guardProfileTargets(w, r, req) {
		return
	}
	p := principal(r)
	profile, err := s.store.UpdatePrintProfile(r.Context(), r.PathValue("id"), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeProfileError(w, err, "profile.update_failed", "Could not update print profile")
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) handleDeletePrintProfile(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrintProfile(w, r) {
		return
	}
	p := principal(r)
	if err := s.store.DeletePrintProfile(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeProfileError(w, err, "profile.delete_failed", "Could not delete print profile")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetPrintProfile(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrintProfile(w, r) {
		return
	}
	profile, err := s.store.GetPrintProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		writeProfileError(w, err, "profile.read_failed", "Could not read print profile")
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) handlePrintProfile(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrintProfile(w, r) {
		return
	}
	profile, err := s.store.GetPrintProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		writeProfileError(w, err, "profile.read_failed", "Could not read print profile")
		return
	}
	if !profile.Enabled {
		writeError(w, http.StatusConflict, "profile.disabled", "Print profile is disabled")
		return
	}
	if !s.guardPrinter(w, r, profile.PrinterID) || !s.guardSidecarFeature(w, r, profile.PrinterID) {
		return
	}
	var req printProfileRunRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req, 1<<20); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
			return
		}
	}
	p := principal(r)
	copies := req.Copies
	if copies == 0 {
		copies = profile.Copies
	}
	batch, err := s.runPrintProfileBatch(r.Context(), profile, req.Params, copies, "profile", p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "profile.print_failed", err.Error())
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) handlePreviewPrintProfile(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrintProfile(w, r) {
		return
	}
	profile, err := s.store.GetPrintProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		writeProfileError(w, err, "profile.read_failed", "Could not read print profile")
		return
	}
	var req printProfileRunRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req, 1<<20); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
			return
		}
	}
	preview, err := s.runPrintProfilePreview(r.Context(), profile, req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "profile.preview_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) runPrintProfilePreview(ctx context.Context, profile store.PrintProfile, override map[string]string) (*connectorpkg.Preview, error) {
	cfg, savedQuery, err := s.store.ConnectorConfig(ctx, profile.ConnectorID)
	if err != nil {
		return nil, fmt.Errorf("connector not found")
	}
	connector, err := s.store.GetConnector(ctx, profile.ConnectorID)
	if err != nil {
		return nil, fmt.Errorf("connector not found")
	}
	query := strings.TrimSpace(profile.Query)
	if query == "" {
		query = savedQuery
	}
	if query == "" && connectorRequiresQuery(connector.Kind) {
		return nil, fmt.Errorf("profile has no query")
	}
	params := mergeProfileParams(profile.Params, override)
	limit := profile.RowLimit
	if limit <= 0 || limit > 5000 {
		limit = 100
	}
	preview, err := connectorpkg.RunPreviewParams(ctx, cfg, query, limit, params)
	if err != nil {
		return nil, err
	}
	preview.Rows = applyFieldMap(preview.Rows, connector.FieldMap)
	preview.Rows, err = formatdata.Apply(preview.Rows, profile.Formats)
	if err != nil {
		return nil, fmt.Errorf("apply profile formats: %w", err)
	}
	if profile.Mode == "first_row" && len(preview.Rows) > 1 {
		preview.Rows = preview.Rows[:1]
	}
	preview.RowCount = len(preview.Rows)
	return preview, nil
}

func (s *Server) runPrintProfileBatch(ctx context.Context, profile store.PrintProfile, override map[string]string, copies int, source, actorID, ip string) (store.PrintBatch, error) {
	cfg, savedQuery, err := s.store.ConnectorConfig(ctx, profile.ConnectorID)
	if err != nil {
		return store.PrintBatch{}, fmt.Errorf("connector not found")
	}
	connector, err := s.store.GetConnector(ctx, profile.ConnectorID)
	if err != nil {
		return store.PrintBatch{}, fmt.Errorf("connector not found")
	}
	query := strings.TrimSpace(profile.Query)
	if query == "" {
		query = savedQuery
	}
	if query == "" && connectorRequiresQuery(connector.Kind) {
		return store.PrintBatch{}, fmt.Errorf("profile has no query")
	}
	params := mergeProfileParams(profile.Params, override)
	limit := profile.RowLimit
	if limit <= 0 || limit > 5000 {
		limit = 100
	}
	preview, err := connectorpkg.RunPreviewParams(ctx, cfg, query, limit, params)
	if err != nil {
		return store.PrintBatch{}, err
	}
	if len(preview.Rows) == 0 {
		return store.PrintBatch{}, fmt.Errorf("query returned no rows")
	}
	rows := applyFieldMap(preview.Rows, connector.FieldMap)
	rows, err = formatdata.Apply(rows, profile.Formats)
	if err != nil {
		return store.PrintBatch{}, fmt.Errorf("apply profile formats: %w", err)
	}
	if profile.Mode == "first_row" && len(rows) > 1 {
		rows = rows[:1]
	}
	if copies <= 0 {
		copies = profile.Copies
	}
	name := profile.Name + " · " + time.Now().Format("2006-01-02 15:04")
	batch, err := s.store.CreatePrintBatch(ctx, store.CreatePrintBatchInput{
		Name: name, TemplateID: profile.TemplateID, TemplateVersion: profile.TemplateVersion,
		PrinterID: profile.PrinterID, Copies: copies, DatasetName: connector.Name + ".json",
		Rows: rows, Source: source,
	}, actorID, ip)
	if err != nil {
		return store.PrintBatch{}, err
	}
	_, _ = s.recordConnectorDrift(ctx, profile.ConnectorID, preview.Fingerprint, actorID, ip)
	return batch, nil
}

func connectorRequiresQuery(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "postgres", "postgresql", "mysql", "mariadb", "sqlserver", "mssql", "sqlite", "sqlite3":
		return true
	default:
		return false
	}
}

func mergeProfileParams(base, override map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(override))
	for key, value := range base {
		out[key] = value
	}
	for key, value := range override {
		out[key] = value
	}
	return out
}

func (s *Server) guardProfileTargets(w http.ResponseWriter, r *http.Request, req printProfileRequest) bool {
	if ok, err := s.canAccessTemplate(r.Context(), principal(r), req.TemplateID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return false
	}
	if !s.guardPrinter(w, r, req.PrinterID) {
		return false
	}
	return s.guardTemplateFolder(w, r, req.FolderID)
}

func (s *Server) canAccessPrintProfile(ctx context.Context, p *store.Principal, id string) (bool, error) {
	allowed, restricted, err := s.templateScope(ctx, p)
	if err != nil || !restricted {
		return err == nil, err
	}
	profile, err := s.store.GetPrintProfile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return folderInScope(allowed, profile.FolderID), nil
}

func (s *Server) guardPrintProfile(w http.ResponseWriter, r *http.Request) bool {
	ok, err := s.canAccessPrintProfile(r.Context(), principal(r), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "profile.access_failed", "Could not check profile access")
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "profile.not_found", "Print profile not found")
		return false
	}
	return true
}

func writeProfileError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "profile.not_found", "Print profile not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, message)
}
