package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/labelcode"
)

type printerCodeImportRequest struct {
	Code        string   `json:"code"`
	Format      string   `json:"format"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	FolderID    string   `json:"folderId"`
	SiteID      string   `json:"siteId"`
	Tags        []string `json:"tags"`
}

type printerCodeImportResult struct {
	Template any      `json:"template"`
	Content  any      `json:"content"`
	Format   string   `json:"format"`
	Warnings []string `json:"warnings"`
}

// handleImportPrinterCode parses a ZPL, EPL or TSPL program and creates a new
// template draft from the result. Unsupported commands are returned as warnings
// rather than failing the whole import.
func (s *Server) handleImportPrinterCode(w http.ResponseWriter, r *http.Request) {
	var req printerCodeImportRequest
	if err := decodeJSON(w, r, &req, 4<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if strings.TrimSpace(req.Code) == "" {
		writeError(w, http.StatusBadRequest, "template.code_empty", "Printer code is empty")
		return
	}
	tpl, format, warnings, err := parsePrinterCode(req.Code, req.Format)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "template.code_parse_failed", err.Error())
		return
	}
	if req.Name != "" {
		tpl.Name = strings.TrimSpace(req.Name)
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.code_encode_failed", "Could not encode imported template")
		return
	}
	tags := append([]string(nil), req.Tags...)
	hasImported := false
	for _, tag := range tags {
		if strings.EqualFold(strings.TrimSpace(tag), "imported") {
			hasImported = true
			break
		}
	}
	if !hasImported {
		tags = append(tags, "imported")
	}
	p := principal(r)
	summary, err := s.store.CreateTemplate(r.Context(), tpl.Name, req.Description, req.FolderID, req.SiteID, tags, raw, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.code_create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, printerCodeImportResult{
		Template: summary,
		Content:  tpl,
		Format:   format,
		Warnings: warnings,
	})
}

func parsePrinterCode(code, format string) (*label.Template, string, []string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	var tpl *label.Template
	var warnings []string
	var err error
	if f == "" || f == "auto" {
		tpl, warnings, f, err = labelcode.ParseBest(code)
	} else {
		tpl, warnings, err = labelcode.Parse(f, code)
		if err == nil && (tpl == nil || len(tpl.Elements) == 0) {
			if bestTpl, bestWarnings, bestFormat, bestErr := labelcode.ParseBest(code); bestErr == nil {
				tpl, warnings, f = bestTpl, bestWarnings, bestFormat
				warnings = append(warnings, "auto-detected "+strings.ToUpper(bestFormat)+" input")
			}
		}
	}
	if err != nil || tpl == nil {
		if bestTpl, bestWarnings, bestFormat, bestErr := labelcode.ParseBest(code); bestErr == nil {
			tpl, warnings, f, err = bestTpl, bestWarnings, bestFormat, nil
		}
	}
	if err != nil {
		return nil, "", nil, err
	}
	if tpl == nil {
		return nil, "", nil, fmt.Errorf("could not parse printer code")
	}
	if len(tpl.Elements) == 0 {
		return nil, "", nil, fmt.Errorf("no printable elements found in %s input", strings.ToUpper(f))
	}
	if strings.TrimSpace(tpl.Name) == "" || tpl.Name == "label" {
		tpl.Name = "Imported " + strings.ToUpper(f)
	}
	if tpl.ID == "" {
		tpl.ID = label.NewTemplateID()
	}
	if tpl.SchemaVersion == 0 {
		tpl.SchemaVersion = 1
	}
	if tpl.Version < 1 {
		tpl.Version = 1
	}
	label.EnsureLayout(tpl)
	return tpl, f, warnings, nil
}
