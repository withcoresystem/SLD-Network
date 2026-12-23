package api

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/formatdata"
	connectorpkg "github.com/withcoresystem/sld-network/internal/server/connector"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type connectorRequest struct {
	Name           string            `json:"name"`
	Kind           string            `json:"kind"`
	Host           string            `json:"host"`
	Port           int               `json:"port"`
	Database       string            `json:"database"`
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	ClearSecret    bool              `json:"clearSecret"`
	Path           string            `json:"path"`
	SSLMode        string            `json:"sslMode"`
	Query          string            `json:"query"`
	QueryLimit     int               `json:"queryLimit"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
	Status         string            `json:"status"`
	Options        map[string]any    `json:"options"`
	FieldMap       map[string]string `json:"fieldMap"`
	Params         map[string]string `json:"params"`
}

func (r connectorRequest) input() store.ConnectorInput {
	return store.ConnectorInput{
		Name: r.Name, Kind: r.Kind, Host: r.Host, Port: r.Port, Database: r.Database,
		Username: r.Username, Password: r.Password, ClearSecret: r.ClearSecret,
		Path: r.Path, SSLMode: r.SSLMode, Query: r.Query, QueryLimit: r.QueryLimit,
		TimeoutSeconds: r.TimeoutSeconds, Status: r.Status, Options: r.Options, FieldMap: r.FieldMap,
	}
}

func (r connectorRequest) config() connectorpkg.Config {
	timeout := r.TimeoutSeconds
	if timeout <= 0 || timeout > 60 {
		timeout = 15
	}
	return connectorpkg.Config{
		Kind: r.Kind, Host: r.Host, Port: r.Port, Database: r.Database,
		Username: r.Username, Password: r.Password, Path: r.Path, SSLMode: r.SSLMode,
		Options: r.Options, Timeout: time.Duration(timeout) * time.Second,
	}
}

func (s *Server) resolveConnectorFile(ctx context.Context, cfg connectorpkg.Config) (connectorpkg.Config, error) {
	if !strings.HasPrefix(cfg.Path, "asset:") {
		return cfg, nil
	}
	asset, err := s.store.GetAsset(ctx, strings.TrimPrefix(cfg.Path, "asset:"))
	if err != nil {
		return cfg, err
	}
	cfg.Path = s.store.AssetFilePath(asset)
	return cfg, nil
}

type connectorFileResponse struct {
	AssetID string `json:"assetId"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	MIME    string `json:"mime"`
	Bytes   int    `json:"bytes"`
}

func (s *Server) handleUploadConnectorFile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "connector.file_invalid", "Invalid multipart upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.file_required", "File field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 16<<20+1))
	if err != nil || len(data) == 0 || len(data) > 16<<20 {
		writeError(w, http.StatusBadRequest, "connector.file_too_large", "File must be 16 MB or smaller")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	mime := ""
	switch ext {
	case ".csv":
		mime = "text/csv"
	case ".tsv":
		mime = "text/tab-separated-values"
	case ".json":
		mime = "application/json"
	case ".xlsx":
		mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		mime = "application/vnd.ms-excel"
	case ".mdb", ".accdb":
		mime = "application/x-msaccess"
	case ".db", ".sqlite", ".sqlite3":
		mime = "application/x-sqlite3"
	default:
		writeError(w, http.StatusBadRequest, "connector.file_type", "Only CSV, TSV, JSON, XLSX/XLS, Access (MDB/ACCDB) and SQLite files are supported")
		return
	}
	p := principal(r)
	asset, err := s.store.SaveAsset(r.Context(), "connector_file", mime, data, p.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "connector.file_store_failed", "Could not store connector file")
		return
	}
	writeJSON(w, http.StatusCreated, connectorFileResponse{
		AssetID: asset.ID, Name: header.Filename, Path: "asset:" + asset.ID,
		MIME: mime, Bytes: len(data),
	})
}

func (s *Server) handleGetConnectorFile(w http.ResponseWriter, r *http.Request) {
	asset, err := s.store.GetAsset(r.Context(), r.PathValue("id"))
	if err != nil || asset.Kind != "connector_file" {
		writeError(w, http.StatusNotFound, "connector.file_not_found", "Connector source file not found")
		return
	}
	data, err := os.ReadFile(s.store.AssetFilePath(asset))
	if err != nil {
		writeError(w, http.StatusNotFound, "connector.file_not_found", "Connector source file not found")
		return
	}
	w.Header().Set("Content-Type", asset.MIME)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `inline; filename="connector-source"`)
	_, _ = w.Write(data)
}

func (s *Server) handleListConnectors(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListConnectors(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "connector.list_failed", "Could not list connectors")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreateConnector(w http.ResponseWriter, r *http.Request) {
	var req connectorRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	item, err := s.store.CreateConnector(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleGetConnector(w http.ResponseWriter, r *http.Request) {
	item, err := s.store.GetConnector(r.Context(), r.PathValue("id"))
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleUpdateConnector(w http.ResponseWriter, r *http.Request) {
	var req connectorRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	item, err := s.store.UpdateConnector(r.Context(), r.PathValue("id"), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeConnectorError(w, err, "connector.update_failed", "Could not update connector")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteConnector(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if err := s.store.DeleteConnector(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writeConnectorError(w, err, "connector.delete_failed", "Could not delete connector")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBrowseConnectorConfig(w http.ResponseWriter, r *http.Request) {
	var req connectorRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	cfg, err := s.resolveConnectorFile(r.Context(), req.config())
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.file_missing", err.Error())
		return
	}
	tables, err := connectorpkg.Browse(r.Context(), cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.browse_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tables})
}

func (s *Server) handleBrowseSavedConnector(w http.ResponseWriter, r *http.Request) {
	cfg, _, err := s.store.ConnectorConfig(r.Context(), r.PathValue("id"))
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	tables, err := connectorpkg.Browse(r.Context(), cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.browse_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tables})
}

func (s *Server) handleTestConnectorConfig(w http.ResponseWriter, r *http.Request) {
	var req connectorRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	cfg, err := s.resolveConnectorFile(r.Context(), req.config())
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.file_missing", err.Error())
		return
	}
	start := time.Now()
	if err := connectorpkg.Test(r.Context(), cfg); err != nil {
		writeError(w, http.StatusBadRequest, "connector.test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "elapsedMs": time.Since(start).Milliseconds(),
	})
}

func (s *Server) handlePreviewConnectorConfig(w http.ResponseWriter, r *http.Request) {
	var req connectorRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	cfg, err := s.resolveConnectorFile(r.Context(), req.config())
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.file_missing", err.Error())
		return
	}
	preview, err := connectorpkg.RunPreviewParams(r.Context(), cfg, req.Query, previewLimit(req.QueryLimit), req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.preview_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleTestSavedConnector(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg, _, err := s.store.ConnectorConfig(r.Context(), id)
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	p := principal(r)
	start := time.Now()
	if err := connectorpkg.Test(r.Context(), cfg); err != nil {
		_ = s.store.MarkConnectorTest(r.Context(), id, "failed", err.Error(), p.User.ID, clientIP(r))
		writeError(w, http.StatusBadRequest, "connector.test_failed", err.Error())
		return
	}
	if err := s.store.MarkConnectorTest(r.Context(), id, "ok", "", p.User.ID, clientIP(r)); err != nil {
		writeError(w, http.StatusInternalServerError, "connector.test_save_failed", "Connection works but status was not saved")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "elapsedMs": time.Since(start).Milliseconds(),
	})
}

type connectorPreviewRequest struct {
	Query    string                            `json:"query"`
	Limit    int                               `json:"limit"`
	Params   map[string]string                 `json:"params"`
	Formats  map[string]formatdata.FieldFormat `json:"formats"`
	FieldMap map[string]string                 `json:"fieldMap"`
}

func (s *Server) handlePreviewSavedConnector(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p := principal(r)
	cfg, savedQuery, err := s.store.ConnectorConfig(r.Context(), id)
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	var req connectorPreviewRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &req, 1<<20); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
			return
		}
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		query = savedQuery
	}
	preview, err := connectorpkg.RunPreviewParams(r.Context(), cfg, query, previewLimit(req.Limit), req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.preview_failed", err.Error())
		return
	}
	if len(req.FieldMap) > 0 {
		preview.Rows = applyFieldMap(preview.Rows, req.FieldMap)
		preview.Columns = applyFieldMapColumns(preview.Columns, req.FieldMap)
	}
	if len(req.Formats) > 0 {
		preview.Rows, err = formatdata.Apply(preview.Rows, req.Formats)
		if err != nil {
			writeError(w, http.StatusBadRequest, "connector.format_failed", err.Error())
			return
		}
		names := make([]string, 0, len(preview.Columns))
		for _, column := range preview.Columns {
			names = append(names, column.Name)
		}
		for _, name := range formatdata.DerivedColumns(names, req.Formats) {
			preview.Columns = append(preview.Columns, connectorpkg.Column{Name: name, Type: "string"})
		}
	}
	if drift, err := s.recordConnectorDrift(r.Context(), id, preview.Fingerprint, p.User.ID, clientIP(r)); err == nil {
		preview.SchemaDrift = drift
	}
	writeJSON(w, http.StatusOK, preview)
}

type connectorPrintRequest struct {
	TemplateID string            `json:"templateId"`
	PrinterID  string            `json:"printerId"`
	Copies     int               `json:"copies"`
	Query      string            `json:"query"`
	Limit      int               `json:"limit"`
	Name       string            `json:"name"`
	Params     map[string]string `json:"params"`
}

func (s *Server) handlePrintConnector(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if !p.Has("dataset.preview") {
		writeError(w, http.StatusForbidden, "connector.forbidden", "dataset.preview permission is required")
		return
	}
	id := r.PathValue("id")
	cfg, savedQuery, err := s.store.ConnectorConfig(r.Context(), id)
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	connector, err := s.store.GetConnector(r.Context(), id)
	if err != nil {
		writeConnectorError(w, err, "connector.read_failed", "Could not read connector")
		return
	}
	var req connectorPrintRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if ok, err := s.canAccessTemplate(r.Context(), p, req.TemplateID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return
	}
	if !s.guardPrinter(w, r, req.PrinterID) {
		return
	}
	if req.Copies == 0 {
		req.Copies = 1
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 5000 {
		limit = 5000
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		query = savedQuery
	}
	preview, err := connectorpkg.RunPreviewParams(r.Context(), cfg, query, limit, req.Params)
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.preview_failed", err.Error())
		return
	}
	if len(preview.Rows) == 0 {
		writeError(w, http.StatusBadRequest, "connector.no_rows", "Query returned no rows")
		return
	}
	_, _ = s.recordConnectorDrift(r.Context(), id, preview.Fingerprint, p.User.ID, clientIP(r))
	rows := applyFieldMap(preview.Rows, connector.FieldMap)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = connector.Name + " " + time.Now().Format("2006-01-02 15:04")
	}
	batch, err := s.store.CreatePrintBatch(r.Context(), store.CreatePrintBatchInput{
		Name: name, TemplateID: req.TemplateID, PrinterID: req.PrinterID, Copies: req.Copies,
		DatasetName: connector.Name + ".json", Rows: rows,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "connector.print_failed", err.Error())
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, batch)
}

type acceptSchemaRequest struct {
	Fingerprint string `json:"fingerprint"`
}

func (s *Server) handleAcceptConnectorSchema(w http.ResponseWriter, r *http.Request) {
	var req acceptSchemaRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if strings.TrimSpace(req.Fingerprint) == "" {
		writeError(w, http.StatusBadRequest, "connector.fingerprint_required", "Fingerprint is required")
		return
	}
	p := principal(r)
	if err := s.store.AcceptConnectorSchema(r.Context(), r.PathValue("id"), req.Fingerprint, p.User.ID, clientIP(r)); err != nil {
		writeConnectorError(w, err, "connector.schema_failed", "Could not accept schema")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// applyFieldMapColumns presents connector columns under the token names used by
// templates, so profile format rules target the same keys as the print path.
func applyFieldMapColumns(columns []connectorpkg.Column, mapping map[string]string) []connectorpkg.Column {
	if len(mapping) == 0 {
		return columns
	}
	tokens := make([]string, 0, len(mapping))
	for token := range mapping {
		tokens = append(tokens, token)
	}
	sort.Strings(tokens)
	out := make([]connectorpkg.Column, 0, len(columns)+len(mapping))
	seen := make(map[string]bool, len(columns)+len(mapping))
	for _, column := range columns {
		mapped := false
		for _, token := range tokens {
			if mapping[token] != column.Name {
				continue
			}
			mapped = true
			if !seen[token] {
				out = append(out, connectorpkg.Column{Name: token, Type: column.Type, Nullable: column.Nullable})
				seen[token] = true
			}
		}
		if !mapped && !seen[column.Name] {
			out = append(out, column)
			seen[column.Name] = true
		}
	}
	for _, token := range tokens {
		if !seen[token] {
			out = append(out, connectorpkg.Column{Name: token, Type: "string"})
		}
	}
	return out
}

func applyFieldMap(rows []map[string]any, mapping map[string]string) []map[string]any {
	if len(mapping) == 0 {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		copyRow := make(map[string]any, len(row)+len(mapping))
		for key, value := range row {
			copyRow[key] = value
		}
		for token, column := range mapping {
			if value, ok := row[column]; ok {
				copyRow[token] = value
			}
		}
		out[i] = copyRow
	}
	return out
}

func previewLimit(value int) int {
	if value <= 0 {
		return 100
	}
	if value > 1000 {
		return 1000
	}
	return value
}

func writeConnectorError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "connector.not_found", "Connector not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, err.Error())
}
