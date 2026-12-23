package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/print"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type createPrintJobRequest struct {
	TemplateID string `json:"templateId"`
	Version    int    `json:"version"`
	PrinterID  string `json:"printerId"`
	Copies     int    `json:"copies"`
}

type previewPrintJobRequest struct {
	TemplateID string `json:"templateId"`
	Version    int    `json:"version"`
	PrinterID  string `json:"printerId"`
	Copies     int    `json:"copies"`
}

func (s *Server) handleListPrintJobs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	printerIDs, restricted, err := s.allowedPrinterIDs(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "print.access_failed", "Could not check printer access")
		return
	}
	out, err := s.store.ListPrintJobs(r.Context(), store.PrintJobFilter{
		Status: r.URL.Query().Get("status"), Limit: limit, Offset: offset,
		Restricted: restricted, PrinterIDs: printerIDs,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "print.list_failed", "Could not list print jobs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePrintJob(w http.ResponseWriter, r *http.Request) {
	var req createPrintJobRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if ok, err := s.canAccessTemplate(r.Context(), principal(r), req.TemplateID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return
	}
	if !s.guardPrinter(w, r, req.PrinterID) || !s.guardSidecarFeature(w, r, req.PrinterID) {
		return
	}
	p := principal(r)
	job, err := s.store.CreatePrintJob(r.Context(), store.CreatePrintJobInput{
		TemplateID: req.TemplateID, Version: req.Version,
		PrinterID: req.PrinterID, Copies: req.Copies,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "print.create_failed", err.Error())
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) handleGetPrintJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetPrintJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writePrintJobError(w, err, "print.read_failed", "Could not read print job")
		return
	}
	if ok, err := s.canAccessPrinter(r.Context(), principal(r), job.PrinterID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "print.not_found", "Print job not found")
		return
	}
	events, err := s.store.ListPrintJobEvents(r.Context(), job.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "print.events_failed", "Could not read job events")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": job, "events": events})
}

func (s *Server) handleReprintPrintJob(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	existing, err := s.store.GetPrintJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writePrintJobError(w, err, "print.read_failed", "Could not read print job")
		return
	}
	if ok, err := s.canAccessPrinter(r.Context(), p, existing.PrinterID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "print.not_found", "Print job not found")
		return
	}
	if !s.guardSidecarFeature(w, r, existing.PrinterID) {
		return
	}
	job, err := s.store.ReprintPrintJob(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusConflict, "print.reprint_failed", err.Error())
		return
	}
	s.notifyPrintWorker()
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) handleCancelPrintJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetPrintJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writePrintJobError(w, err, "print.read_failed", "Could not read print job")
		return
	}
	p := principal(r)
	if ok, err := s.canAccessPrinter(r.Context(), p, job.PrinterID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "print.not_found", "Print job not found")
		return
	}
	if !p.Has("print.manage") && job.RequestedBy != p.User.ID {
		writeError(w, http.StatusForbidden, "print.forbidden", "You can only cancel your own jobs")
		return
	}
	out, err := s.store.CancelPrintJob(r.Context(), job.ID, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusConflict, "print.cancel_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePreviewPrintPayload builds the exact printer payload without queueing
// or sending it. Useful for protocol troubleshooting and automated tests.
func (s *Server) handlePreviewPrintPayload(w http.ResponseWriter, r *http.Request) {
	var req previewPrintJobRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if ok, err := s.canAccessTemplate(r.Context(), principal(r), req.TemplateID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "template.not_found", "Template not found")
		return
	}
	if !s.guardPrinter(w, r, req.PrinterID) {
		return
	}
	printer, err := s.store.GetPrinter(r.Context(), req.PrinterID)
	if err != nil {
		writePrintJobError(w, err, "printer.not_found", "Printer not found")
		return
	}
	payload, err := s.buildPrintPayload(r.Context(), req.TemplateID, req.Version, printer, req.Copies)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "print.payload_failed", err.Error())
		return
	}
	sum := sha256.Sum256(payload)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Payload-Bytes", strconv.Itoa(len(payload)))
	w.Header().Set("X-Payload-SHA256", hex.EncodeToString(sum[:]))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(payload)
}

// handlePrintJobPayload regenerates the exact payload for an existing job so
// operators can inspect or archive what was sent.
func (s *Server) handlePrintJobPayload(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetPrintJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writePrintJobError(w, err, "print.read_failed", "Could not read print job")
		return
	}
	if ok, err := s.canAccessPrinter(r.Context(), principal(r), job.PrinterID); err != nil || !ok {
		writeError(w, http.StatusNotFound, "print.not_found", "Print job not found")
		return
	}
	printer, err := s.store.GetPrinter(r.Context(), job.PrinterID)
	if err != nil {
		writePrintJobError(w, err, "printer.not_found", "Printer not found")
		return
	}
	payload, err := s.buildPrintPayload(r.Context(), job.TemplateID, job.TemplateVersion, printer, job.Copies)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "print.payload_failed", err.Error())
		return
	}
	sum := sha256.Sum256(payload)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Payload-Bytes", strconv.Itoa(len(payload)))
	w.Header().Set("X-Payload-SHA256", hex.EncodeToString(sum[:]))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(payload)
}

func writePrintJobError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "print.not_found", "Print job not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, message)
}

func (s *Server) buildPrintPayload(ctx context.Context, templateID string, version int, printer store.Printer, copies int) ([]byte, error) {
	raw, _, err := s.loadTemplateContent(ctx, templateID, version, false)
	if err != nil {
		return nil, err
	}
	return s.renderPrintDocument(ctx, raw, nil, 0, printer, copies)
}

// buildPrintPayloadForJob resolves a batch dataset row, then renders the label
// document (all pages in order).
func (s *Server) buildPrintPayloadForJob(ctx context.Context, job store.PrintJob, printer store.Printer) ([]byte, error) {
	raw, _, err := s.loadTemplateContent(ctx, job.TemplateID, job.TemplateVersion, false)
	if err != nil {
		return nil, err
	}
	var row map[string]any
	if job.BatchID != "" {
		rows, err := s.store.LoadPrintBatchRows(ctx, job.BatchID)
		if err != nil {
			return nil, fmt.Errorf("load batch dataset: %w", err)
		}
		if job.RowIndex < 0 || job.RowIndex >= len(rows) {
			return nil, fmt.Errorf("batch row %d is out of range", job.RowIndex)
		}
		row = rows[job.RowIndex]
	}
	return s.renderPrintDocument(ctx, raw, row, job.RowIndex, printer, job.Copies)
}

// renderPrintDocument renders every page of a v2/v3 template document with the
// same record data and numbering context. Single-page templates keep the
// existing printer-level copies handling; multi-page documents repeat the
// concatenated page stream once per copy so page order stays intact.
func (s *Server) renderPrintDocument(ctx context.Context, raw json.RawMessage, row map[string]any, index int, printer store.Printer, copies int) ([]byte, error) {
	pages, err := s.documentPages(ctx, raw)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("template has no pages")
	}
	if printer.Protocol == "sidecar" && len(pages) > 1 {
		return nil, fmt.Errorf("sidecar printers support single-page templates only")
	}
	renderOne := func(page label.ResolvedPage, pageCopies int) ([]byte, error) {
		data := resolveValidationCode(page.Template, row, index)
		tpl := label.ResolveDataAt(page.Template, data, label.ResolveOptions{Index: index})
		return s.renderPrintPayload(ctx, tpl, printer, pageCopies)
	}
	if len(pages) == 1 {
		return renderOne(pages[0], copies)
	}
	if copies < 1 || copies > 99 {
		return nil, errors.New("copies must be between 1 and 99")
	}
	var stream bytes.Buffer
	for _, page := range pages {
		payload, err := renderOne(page, 1)
		if err != nil {
			return nil, err
		}
		stream.Write(payload)
	}
	if copies == 1 {
		return stream.Bytes(), nil
	}
	return bytes.Repeat(stream.Bytes(), copies), nil
}

func (s *Server) renderPrintPayload(ctx context.Context, tpl *label.Template, printer store.Printer, copies int) ([]byte, error) {
	if copies < 1 || copies > 99 {
		return nil, errors.New("copies must be between 1 and 99")
	}
	profile := print.Profile{
		ID: printer.ID, Name: printer.Name, Protocol: printer.Protocol, Mode: printer.Mode,
		Address: printer.Address, DPI: printer.DPI, WidthMM: tpl.Size.WidthMM,
		HeightMM: tpl.Size.HeightMM, Darkness: printer.Darkness, Speed: printer.Speed,
		OffsetXMM: printer.OffsetXMM, OffsetYMM: printer.OffsetYMM, GapMM: printer.GapMM,
		MediaType: printer.MediaType,
	}
	if profile.Protocol == "" {
		profile.Protocol = "zpl"
	}
	if profile.Protocol == "sidecar" {
		settings, err := s.store.GetSystemSettings(ctx)
		if err != nil {
			return nil, err
		}
		if !settings.SidecarPrintEnabled {
			return nil, errors.New("print protocol sidecar is disabled in Settings")
		}
	}
	if profile.DPI <= 0 {
		profile.DPI = 203
	}
	if profile.Mode == "" {
		profile.Mode = "native"
	}
	if profile.Protocol == "sidecar" {
		payload, _, _, err := print.RenderSidecarPayload(tpl, profile, printer.ProtocolConfig)
		return payload, err
	}
	return print.Render(tpl, profile, copies)
}

// guardSidecarFeature blocks new sidecar work when the optional print protocol
// sidecar feature is disabled in Settings.
func (s *Server) guardSidecarFeature(w http.ResponseWriter, r *http.Request, printerID string) bool {
	printer, err := s.store.GetPrinter(r.Context(), printerID)
	if err != nil {
		writeError(w, http.StatusNotFound, "printer.not_found", "Printer not found")
		return false
	}
	if printer.Protocol != "sidecar" {
		return true
	}
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings.read_failed", "Could not read settings")
		return false
	}
	if !settings.SidecarPrintEnabled {
		writeError(w, http.StatusConflict, "sidecar.disabled", "Print protocol sidecar is disabled in Settings")
		return false
	}
	return true
}
