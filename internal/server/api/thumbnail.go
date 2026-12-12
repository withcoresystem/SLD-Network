package api

import (
	"io"
	"net/http"
	"os"

	"github.com/withcoresystem/sld-network/internal/server/thumbnail"
)

type thumbnailResponse struct {
	AssetID string `json:"assetId"`
	URL     string `json:"url"`
	MIME    string `json:"mime"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Bytes   int    `json:"bytes"`
}

func (s *Server) handleUploadTemplateThumbnail(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "template.thumbnail_invalid", "Invalid multipart upload")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.thumbnail_file_required", "File field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
	if err != nil || len(data) == 0 || len(data) > 8<<20 {
		writeError(w, http.StatusBadRequest, "template.thumbnail_too_large", "Image must be 8 MB or smaller")
		return
	}
	res, err := thumbnail.Generate(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.thumbnail_invalid", err.Error())
		return
	}
	p := principal(r)
	asset, err := s.store.SaveAsset(r.Context(), "template_thumbnail", res.MIME, res.Data, p.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "template.thumbnail_store_failed", "Could not store thumbnail")
		return
	}
	if err := s.store.SetTemplateThumbnail(r.Context(), id, asset.ID, p.User.ID, clientIP(r)); err != nil {
		writeTemplateError(w, err, "template.thumbnail_failed", "Could not set thumbnail")
		return
	}
	writeJSON(w, http.StatusOK, thumbnailResponse{
		AssetID: asset.ID, URL: "/api/v1/templates/" + id + "/thumbnail",
		MIME: res.MIME, Width: res.Width, Height: res.Height, Bytes: len(res.Data),
	})
}

func (s *Server) handleGetTemplateThumbnail(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	t, err := s.store.GetTemplate(r.Context(), r.PathValue("id"), "")
	if err != nil {
		writeTemplateError(w, err, "template.thumbnail_read_failed", "Could not read thumbnail")
		return
	}
	if t.ThumbnailAssetID == "" {
		http.NotFound(w, r)
		return
	}
	asset, err := s.store.GetAsset(r.Context(), t.ThumbnailAssetID)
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
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("ETag", `"`+asset.SHA256+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if match := r.Header.Get("If-None-Match"); match == `"`+asset.SHA256+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}
