package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type assetResponse struct {
	AssetID string `json:"assetId"`
	URL     string `json:"url"`
	MIME    string `json:"mime"`
	Bytes   int    `json:"bytes"`
}

func (s *Server) handleUploadTemplateAsset(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "asset.upload_invalid", "Invalid multipart upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "asset.file_required", "File field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
	if err != nil || len(data) == 0 || len(data) > 8<<20 {
		writeError(w, http.StatusBadRequest, "asset.too_large", "Image must be 8 MB or smaller")
		return
	}
	mime, err := validateTemplateImage(data, header.Filename)
	if err != nil {
		writeError(w, http.StatusBadRequest, "asset.invalid", err.Error())
		return
	}
	p := principal(r)
	asset, err := s.store.SaveAsset(r.Context(), "template_image", mime, data, p.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "asset.store_failed", "Could not store asset")
		return
	}
	if err := s.store.AttachTemplateAsset(r.Context(), id, asset.ID, "image", p.User.ID, clientIP(r)); err != nil {
		writeTemplateError(w, err, "asset.attach_failed", "Could not attach asset")
		return
	}
	writeJSON(w, http.StatusCreated, assetResponse{
		AssetID: asset.ID, URL: "/api/v1/assets/" + asset.ID, MIME: mime, Bytes: len(data),
	})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	ok, err := s.canAccessAsset(r.Context(), principal(r), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "asset.access_failed", "Could not check asset access")
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	asset, err := s.store.GetAsset(r.Context(), r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(s.store.AssetFilePath(asset))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", asset.MIME)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("ETag", `"`+asset.SHA256+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if match := r.Header.Get("If-None-Match"); match == `"`+asset.SHA256+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}

func validateTemplateImage(data []byte, filename string) (string, error) {
	lower := strings.ToLower(string(data))
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", nil
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg", nil
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif", nil
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", nil
	case strings.HasSuffix(strings.ToLower(filename), ".svg") || strings.Contains(lower[:min(len(lower), 512)], "<svg"):
		for _, bad := range []string{"<script", "javascript:", "onload=", "onerror=", "<iframe", "<object", "<embed", "<foreignobject"} {
			if strings.Contains(lower, bad) {
				return "", fmt.Errorf("SVG contains unsupported active content")
			}
		}
		if !strings.Contains(lower, "<svg") {
			return "", fmt.Errorf("file is not a valid SVG")
		}
		return "image/svg+xml", nil
	default:
		return "", fmt.Errorf("unsupported image format")
	}
}
