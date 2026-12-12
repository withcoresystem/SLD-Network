package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type printerRequest struct {
	Name              string         `json:"name"`
	SiteID            string         `json:"siteId"`
	Protocol          string         `json:"protocol"`
	Mode              string         `json:"mode"`
	Address           string         `json:"address"`
	ProtocolConfig    map[string]any `json:"protocolConfig"`
	DPI               int            `json:"dpi"`
	Darkness          int            `json:"darkness"`
	Speed             int            `json:"speed"`
	GapMM             float64        `json:"gapMm"`
	OffsetXMM         float64        `json:"offsetXMm"`
	OffsetYMM         float64        `json:"offsetYMm"`
	MediaType         string         `json:"mediaType"`
	Enabled           *bool          `json:"enabled"`
	RetryLimit        int            `json:"retryLimit"`
	RetryDelaySeconds int            `json:"retryDelaySeconds"`
	AgentID           string         `json:"agentId"`
	FolderID          string         `json:"folderId"`
	OperatingStart    string         `json:"operatingStart"`
	OperatingEnd      string         `json:"operatingEnd"`
	OperatingDays     []int          `json:"operatingDays"`
	FailureAlerts     *bool          `json:"failureAlerts"`
}

func (r printerRequest) input() store.PrinterInput {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return store.PrinterInput{
		Name: r.Name, SiteID: r.SiteID, Protocol: r.Protocol, Mode: r.Mode,
		Address: r.Address, ProtocolConfig: r.ProtocolConfig,
		DPI: r.DPI, Darkness: r.Darkness, Speed: r.Speed,
		GapMM: r.GapMM, OffsetXMM: r.OffsetXMM, OffsetYMM: r.OffsetYMM,
		MediaType: r.MediaType, Enabled: enabled, RetryLimit: r.RetryLimit,
		RetryDelaySeconds: r.RetryDelaySeconds, AgentID: r.AgentID, FolderID: r.FolderID,
		OperatingStart: r.OperatingStart, OperatingEnd: r.OperatingEnd,
		OperatingDays: r.OperatingDays, FailureAlerts: r.FailureAlerts,
	}
}

func (s *Server) handleListPrinters(w http.ResponseWriter, r *http.Request) {
	allowed, restricted, err := s.templateScope(r.Context(), principal(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "printer.access_failed", "Could not check printer access")
		return
	}
	out, err := s.store.ListPrintersScoped(r.Context(), allowed, restricted)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "printer.list_failed", "Could not list printers")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) handleCreatePrinter(w http.ResponseWriter, r *http.Request) {
	var req printerRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardTemplateFolder(w, r, req.FolderID) {
		return
	}
	p := principal(r)
	printer, err := s.store.CreatePrinter(r.Context(), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "printer.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, printer)
}

func (s *Server) handleUpdatePrinter(w http.ResponseWriter, r *http.Request) {
	var req printerRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if !s.guardPrinter(w, r, r.PathValue("id")) {
		return
	}
	if !s.guardTemplateFolder(w, r, req.FolderID) {
		return
	}
	p := principal(r)
	printer, err := s.store.UpdatePrinter(r.Context(), r.PathValue("id"), req.input(), p.User.ID, clientIP(r))
	if err != nil {
		writePrinterError(w, err, "printer.update_failed", "Could not update printer")
		return
	}
	writeJSON(w, http.StatusOK, printer)
}

func (s *Server) handleDeletePrinter(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrinter(w, r, r.PathValue("id")) {
		return
	}
	p := principal(r)
	if err := s.store.DeletePrinter(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writePrinterError(w, err, "printer.delete_failed", "Could not delete printer")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDisablePrinter(w http.ResponseWriter, r *http.Request) {
	if !s.guardPrinter(w, r, r.PathValue("id")) {
		return
	}
	p := principal(r)
	if err := s.store.DisablePrinter(r.Context(), r.PathValue("id"), p.User.ID, clientIP(r)); err != nil {
		writePrinterError(w, err, "printer.disable_failed", "Could not disable printer")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writePrinterError(w http.ResponseWriter, err error, code, message string) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "printer.not_found", "Printer not found")
		return
	}
	writeError(w, http.StatusBadRequest, code, err.Error())
}
