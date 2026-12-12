package api

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

func (s *Server) handleListPrintBatches(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	printerIDs, restricted, err := s.allowedPrinterIDs(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "batch.access_failed", "Could not check printer access")
		return
	}
	out, err := s.store.ListPrintBatchesScoped(r.Context(), limit, printerIDs, restricted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "batch.list_failed", "Could not list batches")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePrintBatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "batch.upload_invalid", "Invalid multipart upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "batch.file_required", "Dataset file is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 16<<20+1))
	if err != nil || len(data) == 0 || len(data) > 16<<20 {
		writeError(w, http.StatusBadRequest, "batch.file_too_large", "Dataset must be 16 MB or smaller")
		return
	}
	rows, err := parseBatchDataset(header.Filename, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "batch.dataset_invalid", err.Error())
		return
	}
	copies, _ := strconv.Atoi(r.FormValue("copies"))
	if copies == 0 {
		copies = 1
	}
	version, _ := strconv.Atoi(r.FormValue("templateVersion"))
	p := principal(r)
	if ok, err := s.canAccessTemplate(r.Context(), p, r.FormValue("templateId")); err != nil || !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return
	}
	if !s.guardPrinter(w, r, r.FormValue("printerId")) || !s.guardSidecarFeature(w, r, r.FormValue("printerId")) {
		return
	}
	batch, err := s.store.CreatePrintBatch(r.Context(), store.CreatePrintBatchInput{
		Name: strings.TrimSpace(r.FormValue("name")), TemplateID: r.FormValue("templateId"),
		TemplateVersion: version, PrinterID: r.FormValue("printerId"), Copies: copies,
		DatasetName: header.Filename, Rows: rows,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "batch.create_failed", err.Error())
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) handleGetPrintBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.store.GetPrintBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeBatchError(w, err, "batch.read_failed", "Could not read batch")
		return
	}
	jobs, err := s.store.ListPrintJobs(r.Context(), store.PrintJobFilter{
		BatchID: batch.ID, Limit: 200,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "batch.jobs_failed", "Could not read batch jobs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": batch, "jobs": jobs})
}

func (s *Server) handleListPrintBatchJobs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	printerIDs, restricted, err := s.allowedPrinterIDs(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "batch.access_failed", "Could not check printer access")
		return
	}
	jobs, err := s.store.ListPrintJobs(r.Context(), store.PrintJobFilter{
		BatchID: r.PathValue("id"), Status: r.URL.Query().Get("status"),
		Limit: limit, Offset: offset, Restricted: restricted, PrinterIDs: printerIDs,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "batch.jobs_failed", "Could not read batch jobs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": jobs})
}

func (s *Server) handleCancelPrintBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := s.store.GetPrintBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeBatchError(w, err, "batch.read_failed", "Could not read batch")
		return
	}
	if !s.guardPrinter(w, r, batch.PrinterID) {
		return
	}
	p := principal(r)
	if !p.Has("print.manage") && batch.CreatedBy != p.User.ID {
		writeError(w, http.StatusForbidden, "batch.forbidden", "You can only cancel your own batches")
		return
	}
	out, err := s.store.CancelPrintBatch(r.Context(), batch.ID, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusConflict, "batch.cancel_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func writeBatchError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "batch.not_found", "Batch not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, message)
}

// parseBatchDataset accepts CSV (comma or semicolon) and JSON array/object rows.
func parseBatchDataset(filename string, data []byte) ([]map[string]any, error) {
	name := strings.ToLower(filename)
	if strings.HasSuffix(name, ".json") || bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) ||
		bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return parseJSONDataset(data)
	}
	return parseCSVDataset(data)
}

func parseJSONDataset(data []byte) ([]map[string]any, error) {
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		var wrapped struct {
			Rows []map[string]any `json:"rows"`
		}
		if err := json.Unmarshal(data, &wrapped); err != nil {
			return nil, fmt.Errorf("JSON dataset must be an array of objects or {rows:[...]}")
		}
		rows = wrapped.Rows
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("dataset has no rows")
	}
	if len(rows) > 5000 {
		return nil, fmt.Errorf("dataset has %d rows; limit is 5000", len(rows))
	}
	return rows, nil
}

func parseCSVDataset(data []byte) ([]map[string]any, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("dataset is empty")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	firstLine := text
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		reader.Comma = ';'
	}
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read CSV header: %w", err)
	}
	columns := make([]string, len(header))
	seen := map[string]bool{}
	for i, item := range header {
		item = strings.TrimSpace(strings.TrimPrefix(item, "\ufeff"))
		if item == "" {
			return nil, fmt.Errorf("CSV column %d has an empty name", i+1)
		}
		if seen[strings.ToLower(item)] {
			return nil, fmt.Errorf("duplicate CSV column %q", item)
		}
		seen[strings.ToLower(item)] = true
		columns[i] = item
	}
	rows := []map[string]any{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read CSV row %d: %w", len(rows)+2, err)
		}
		empty := true
		for _, value := range record {
			if strings.TrimSpace(value) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		if len(rows) >= 5000 {
			return nil, fmt.Errorf("dataset has more than 5000 rows")
		}
		row := make(map[string]any, len(columns))
		for i, column := range columns {
			if i < len(record) {
				row[column] = record[i]
			} else {
				row[column] = ""
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("dataset has no data rows")
	}
	return rows, nil
}
