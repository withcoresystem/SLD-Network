package api

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/withcoresystem/sld-network/internal/render"
)

type customFontResponse struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (s *Server) handleListFonts(w http.ResponseWriter, r *http.Request) {
	custom := render.CustomFonts()
	out := make([]customFontResponse, 0, len(custom))
	for _, name := range custom {
		out = append(out, customFontResponse{Name: name, URL: "/api/v1/fonts/file/" + url.PathEscape(name)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": render.ListFonts(), "custom": out})
}

func (s *Server) handleUploadFont(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "font.upload_invalid", "Invalid multipart upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "font.file_required", "File field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
	if err != nil || len(data) == 0 || len(data) > 8<<20 {
		writeError(w, http.StatusBadRequest, "font.too_large", "Font must be 8 MB or smaller")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".ttf", ".otf", ".ttc", ".otc":
	default:
		writeError(w, http.StatusBadRequest, "font.invalid_type", "Upload a TTF, OTF, TTC or OTC font")
		return
	}
	sum := sha256.Sum256(data)
	dir := filepath.Join(s.cfg.DataDir, "fonts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "font.store_failed", "Could not create font directory")
		return
	}
	path := filepath.Join(dir, hex.EncodeToString(sum[:])+ext)
	created := false
	if _, statErr := os.Stat(path); statErr != nil {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			writeError(w, http.StatusInternalServerError, "font.store_failed", "Could not store font")
			return
		}
		created = true
	}
	name, err := render.RegisterFontFile(path)
	if err != nil {
		if created {
			_ = os.Remove(path)
		}
		writeError(w, http.StatusBadRequest, "font.invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, customFontResponse{Name: name, URL: "/api/v1/fonts/file/" + url.PathEscape(name)})
}

func (s *Server) handleGetFontFile(w http.ResponseWriter, r *http.Request) {
	path := render.CustomFontPath(r.PathValue("name"))
	if path == "" {
		http.NotFound(w, r)
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".ttc":
		w.Header().Set("Content-Type", "font/ttf")
	case ".otf", ".otc":
		w.Header().Set("Content-Type", "font/otf")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, path)
}

func (s *Server) handleDeleteFont(w http.ResponseWriter, r *http.Request) {
	files := render.RemoveCustomFont(r.PathValue("name"))
	if len(files) == 0 {
		http.NotFound(w, r)
		return
	}
	for _, path := range files {
		_ = os.Remove(path)
	}
	w.WriteHeader(http.StatusNoContent)
}
