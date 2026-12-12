package api

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/withcoresystem/sld-network/internal/export"
	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

type mediaRequest struct {
	Content json.RawMessage `json:"content"`
	Data    map[string]any  `json:"data"`
	Index   int             `json:"index"`
	DPI     int             `json:"dpi"`
	Format  string          `json:"format"`
}

type pagePreviewResponse struct {
	DataURL       string  `json:"dataUrl"`
	WidthPx       int     `json:"widthPx"`
	HeightPx      int     `json:"heightPx"`
	DPI           int     `json:"dpi"`
	MediaWidthMM  float64 `json:"mediaWidthMm"`
	MediaHeightMM float64 `json:"mediaHeightMm"`
	Columns       int     `json:"columns"`
	Rows          int     `json:"rows"`
}

func (s *Server) mediaTemplate(r *http.Request, req mediaRequest) (*label.Template, map[string]any, error) {
	raw := req.Content
	var tpl *label.Template
	if len(bytes.TrimSpace(raw)) == 0 {
		d, err := s.store.GetDraft(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, nil, err
		}
		raw = d.Content
	}
	tpl, err := s.documentToLabel(r.Context(), raw)
	if err != nil {
		return nil, nil, err
	}
	if req.Index < 0 {
		req.Index = 0
	}
	return tpl, resolveValidationCode(tpl, req.Data, req.Index), nil
}

func mediaDPI(value int, fallback int) int {
	if fallback <= 0 {
		fallback = 203
	}
	if value <= 0 {
		return fallback
	}
	if value < previewMinDPI {
		return previewMinDPI
	}
	if value > previewMaxDPI {
		return previewMaxDPI
	}
	return value
}

func (s *Server) handlePagePreview(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	var req mediaRequest
	if err := decodeJSON(w, r, &req, 8<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if req.Index < 0 {
		req.Index = 0
	}
	tpl, data, err := s.mediaTemplate(r, req)
	if err != nil {
		writeMediaTemplateError(w, err)
		return
	}
	dpi := mediaDPI(req.DPI, tpl.DPI)
	page, err := render.RenderPagePNG(tpl, render.PageOptions{
		DPI: dpi, Data: []map[string]any{data}, Repeat: true, Guides: true, StartIndex: req.Index,
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "template.render_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pagePreviewResponse{
		DataURL:       "data:image/png;base64," + base64.StdEncoding.EncodeToString(page.PNG),
		WidthPx:       page.WidthPx,
		HeightPx:      page.HeightPx,
		DPI:           page.DPI,
		MediaWidthMM:  page.MediaWidthMM,
		MediaHeightMM: page.MediaHeightMM,
		Columns:       page.Columns,
		Rows:          page.Rows,
	})
}

func (s *Server) handleExportMedia(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	var req mediaRequest
	if err := decodeJSON(w, r, &req, 8<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if req.Index < 0 {
		req.Index = 0
	}
	tpl, data, err := s.mediaTemplate(r, req)
	if err != nil {
		writeMediaTemplateError(w, err)
		return
	}
	dpi := mediaDPI(req.DPI, tpl.DPI)
	raw, ext, err := export.PageBytes(tpl, data, req.Format, req.Index, dpi)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "template.export_failed", err.Error())
		return
	}
	contentType := "application/octet-stream"
	switch ext {
	case "png":
		contentType = "image/png"
	case "jpg":
		contentType = "image/jpeg"
	case "pdf":
		contentType = "application/pdf"
	}
	name := slugFilename(tpl.Name)
	if name == "" {
		name = "label"
	}
	name += fmt.Sprintf("-%d.%s", req.Index+1, ext)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func writeMediaTemplateError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template.not_found", "Template or draft not found")
		return
	}
	writeError(w, http.StatusBadRequest, "template.invalid", err.Error())
}
