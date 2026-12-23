package api

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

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
	// Page selects one page for page-preview/single-page callers.
	Page int `json:"page"`
	// Pages selects page indices for a design-report export. Empty selects
	// every page; legacy single-page templates have only page 0.
	Pages []int `json:"pages,omitempty"`
	// Rows exports multiple records. Empty (nil) uses Data for one record.
	Rows []map[string]any `json:"rows,omitempty"`
	// Order is "record" (default) or "page".
	Order          string `json:"order,omitempty"`
	BaseName       string `json:"baseName,omitempty"`
	FilenameSuffix string `json:"filenameSuffix,omitempty"`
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

func (s *Server) mediaRaw(r *http.Request, req mediaRequest) (json.RawMessage, error) {
	raw := req.Content
	if len(bytes.TrimSpace(raw)) == 0 {
		d, err := s.store.GetDraft(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		raw = d.Content
	}
	return raw, nil
}

func (s *Server) mediaTemplate(r *http.Request, req mediaRequest) (*label.Template, map[string]any, error) {
	raw, err := s.mediaRaw(r, req)
	if err != nil {
		return nil, nil, err
	}
	pages, err := s.documentPages(r.Context(), raw)
	if err != nil {
		return nil, nil, err
	}
	if req.Page < 0 || req.Page >= len(pages) {
		return nil, nil, fmt.Errorf("page %d is out of range", req.Page+1)
	}
	tpl := pages[req.Page].Template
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
	if err := decodeJSON(w, r, &req, 16<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if req.Index < 0 {
		req.Index = 0
	}
	raw, err := s.mediaRaw(r, req)
	if err != nil {
		writeMediaTemplateError(w, err)
		return
	}
	pages, err := s.documentPages(r.Context(), raw)
	if err != nil {
		writeMediaTemplateError(w, err)
		return
	}
	pageIndices := req.Pages
	if len(pageIndices) == 0 {
		pageIndices = make([]int, len(pages))
		for i := range pages {
			pageIndices[i] = i
		}
	}
	seenPages := map[int]bool{}
	selectedPages := make([]label.ResolvedPage, 0, len(pageIndices))
	for _, index := range pageIndices {
		if index < 0 || index >= len(pages) {
			writeError(w, http.StatusBadRequest, "template.page_invalid", fmt.Sprintf("Page %d is out of range", index+1))
			return
		}
		if seenPages[index] {
			continue
		}
		seenPages[index] = true
		selectedPages = append(selectedPages, pages[index])
	}

	rows := req.Rows
	if rows == nil {
		rows = []map[string]any{req.Data}
	}
	if len(rows) == 0 {
		writeError(w, http.StatusBadRequest, "template.no_records", "No records to export")
		return
	}
	order := strings.ToLower(strings.TrimSpace(req.Order))
	if order != "page" {
		order = "record"
	}
	type exportJob struct {
		page        label.ResolvedPage
		row         map[string]any
		recordIndex int
	}
	jobs := make([]exportJob, 0, len(rows)*len(selectedPages))
	addRecord := func(rowIndex int, row map[string]any) {
		for _, page := range selectedPages {
			jobs = append(jobs, exportJob{page: page, row: row, recordIndex: req.Index + rowIndex})
		}
	}
	if order == "page" {
		for _, page := range selectedPages {
			for rowIndex, row := range rows {
				jobs = append(jobs, exportJob{page: page, row: row, recordIndex: req.Index + rowIndex})
			}
		}
	} else {
		for rowIndex, row := range rows {
			addRecord(rowIndex, row)
		}
	}
	if len(jobs) == 0 {
		writeError(w, http.StatusBadRequest, "template.no_records", "No pages to export")
		return
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" {
		format = "png"
	}
	baseName := slugFilename(req.BaseName)
	if baseName == "" {
		baseName = slugFilename(pages[0].Template.Name)
	}
	if baseName == "" {
		baseName = "label"
	}
	suffix := strings.TrimSpace(req.FilenameSuffix)
	if suffix != "" {
		// Only keep a safe filename fragment from the caller.
		suffix = slugFilename(suffix)
		if suffix != "" {
			suffix = "-" + suffix
		}
	}

	if len(jobs) == 1 {
		job := jobs[0]
		tpl := job.page.Template
		data := resolveValidationCode(tpl, job.row, job.recordIndex)
		dpi := mediaDPI(req.DPI, tpl.DPI)
		payload, ext, err := export.PageBytes(tpl, data, format, job.recordIndex, dpi)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "template.export_failed", err.Error())
			return
		}
		name := baseName
		if req.BaseName == "" {
			name = baseName + fmt.Sprintf("-%d", job.recordIndex+1)
		} else {
			name = baseName + suffix
		}
		writeMediaDownload(w, payload, ext, name+"."+ext)
		return
	}

	if format == "pdf" {
		pdfPages := make([]export.PDFTemplatePage, 0, len(jobs))
		for _, job := range jobs {
			tpl := job.page.Template
			data := resolveValidationCode(tpl, job.row, job.recordIndex)
			pdfPages = append(pdfPages, export.PDFTemplatePage{Template: tpl, Data: data, Index: job.recordIndex})
		}
		payload, err := export.PDFPages(pdfPages)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "template.export_failed", err.Error())
			return
		}
		writeMediaDownload(w, payload, "pdf", baseName+suffix+".pdf")
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	usedNames := map[string]int{}
	for _, job := range jobs {
		tpl := job.page.Template
		data := resolveValidationCode(tpl, job.row, job.recordIndex)
		dpi := mediaDPI(req.DPI, tpl.DPI)
		payload, ext, err := export.PageBytes(tpl, data, format, job.recordIndex, dpi)
		if err != nil {
			_ = zw.Close()
			writeError(w, http.StatusUnprocessableEntity, "template.export_failed", err.Error())
			return
		}
		pageName := slugFilename(job.page.Name)
		if pageName == "" {
			pageName = fmt.Sprintf("page-%d", job.page.Index+1)
		}
		entry := fmt.Sprintf("%s-%04d-%s.%s", baseName, job.recordIndex+1, pageName, ext)
		if count := usedNames[entry]; count > 0 {
			entry = fmt.Sprintf("%s-%04d-%s-%d.%s", baseName, job.recordIndex+1, pageName, count+1, ext)
		}
		usedNames[entry]++
		entryWriter, err := zw.Create(entry)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "template.export_failed", err.Error())
			return
		}
		if _, err := entryWriter.Write(payload); err != nil {
			writeError(w, http.StatusInternalServerError, "template.export_failed", err.Error())
			return
		}
	}
	if err := zw.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "template.export_failed", err.Error())
		return
	}
	writeMediaDownload(w, buf.Bytes(), "zip", baseName+suffix+".zip")
}

func writeMediaDownload(w http.ResponseWriter, payload []byte, ext, filename string) {
	contentType := "application/octet-stream"
	switch ext {
	case "png":
		contentType = "image/png"
	case "jpg", "jpeg":
		contentType = "image/jpeg"
	case "svg":
		contentType = "image/svg+xml"
	case "pdf":
		contentType = "application/pdf"
	case "zip":
		contentType = "application/zip"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(payload)
}

func writeMediaTemplateError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template.not_found", "Template or draft not found")
		return
	}
	writeError(w, http.StatusBadRequest, "template.invalid", err.Error())
}
