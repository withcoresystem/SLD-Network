package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type brandingResponse struct {
	store.Branding
	LogoURL    string `json:"logoUrl,omitempty"`
	FaviconURL string `json:"faviconUrl,omitempty"`
}

func (s *Server) brandingResponse(b store.Branding) brandingResponse {
	out := brandingResponse{Branding: b}
	if b.LogoAssetID != "" {
		out.LogoURL = "/branding/logo?v=" + b.LogoAssetID
	}
	if b.FaviconAssetID != "" {
		out.FaviconURL = "/branding/favicon?v=" + b.FaviconAssetID
	}
	return out
}

func (s *Server) handleGetBranding(w http.ResponseWriter, r *http.Request) {
	b, err := s.store.GetBranding(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "branding.read_failed", "Could not read branding")
		return
	}
	writeJSON(w, http.StatusOK, s.brandingResponse(b))
}

func (s *Server) handleUpdateBranding(w http.ResponseWriter, r *http.Request) {
	var req store.Branding
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	b, err := s.store.UpdateBranding(r.Context(), req, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "branding.update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.brandingResponse(b))
}

func (s *Server) handleUploadLogo(w http.ResponseWriter, r *http.Request) {
	s.handleUploadBrandingAsset(w, r, "brand_logo")
}

func (s *Server) handleUploadFavicon(w http.ResponseWriter, r *http.Request) {
	s.handleUploadBrandingAsset(w, r, "brand_favicon")
}

func (s *Server) handleUploadBrandingAsset(w http.ResponseWriter, r *http.Request, kind string) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "branding.upload_invalid", "Invalid multipart upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "branding.file_required", "File field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 2<<20+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "branding.upload_invalid", "Could not read upload")
		return
	}
	if len(data) == 0 || len(data) > 2<<20 {
		writeError(w, http.StatusBadRequest, "branding.upload_too_large", "File must be 2 MB or smaller")
		return
	}
	mime, err := validateBrandingImage(data, header.Filename)
	if err != nil {
		writeError(w, http.StatusBadRequest, "branding.upload_invalid", err.Error())
		return
	}
	p := principal(r)
	asset, err := s.store.SaveAsset(r.Context(), kind, mime, data, p.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "branding.upload_failed", "Could not store upload")
		return
	}
	b, err := s.store.SetBrandingAsset(r.Context(), kind, asset.ID, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "branding.upload_failed", "Could not set branding asset")
		return
	}
	writeJSON(w, http.StatusOK, s.brandingResponse(b))
}

func (s *Server) handleBrandingLogo(w http.ResponseWriter, r *http.Request) {
	s.serveBrandingAsset(w, r, "brand_logo")
}

func (s *Server) handleBrandingFavicon(w http.ResponseWriter, r *http.Request) {
	s.serveBrandingAsset(w, r, "brand_favicon")
}

func (s *Server) serveBrandingAsset(w http.ResponseWriter, r *http.Request, kind string) {
	b, err := s.store.GetBranding(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "branding.read_failed", "Could not read branding")
		return
	}
	id := b.LogoAssetID
	if kind == "brand_favicon" {
		id = b.FaviconAssetID
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}
	asset, err := s.store.GetAsset(r.Context(), id)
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
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("ETag", `"`+asset.SHA256+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if match := r.Header.Get("If-None-Match"); match == `"`+asset.SHA256+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}

func validateBrandingImage(data []byte, filename string) (string, error) {
	lower := strings.ToLower(string(data))
	ext := strings.ToLower(filename)
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", nil
	case strings.HasSuffix(ext, ".svg") || strings.Contains(lower[:min(len(lower), 512)], "<svg"):
		for _, bad := range []string{"<script", "javascript:", "onload=", "onerror=", "<iframe", "<object", "<embed", "<foreignobject", "href=\"http", "href='http"} {
			if strings.Contains(lower, bad) {
				return "", fmt.Errorf("SVG contains unsupported active content")
			}
		}
		if !strings.Contains(lower, "<svg") {
			return "", fmt.Errorf("file is not a valid SVG")
		}
		return "image/svg+xml", nil
	default:
		return "", fmt.Errorf("only PNG and SVG images are supported")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
