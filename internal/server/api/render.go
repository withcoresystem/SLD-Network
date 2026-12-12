package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
	"github.com/withcoresystem/sld-network/internal/server/thumbnail"
)

const (
	previewMinDPI = 72
	previewMaxDPI = 600
)

var errNoPublishedVersion = errors.New("template has no published version")

// loadTemplateContent resolves either a published version or the current draft.
// version < 1 selects the latest published version.
func (s *Server) loadTemplateContent(ctx context.Context, templateID string, version int, draft bool) (json.RawMessage, int, error) {
	if draft {
		d, err := s.store.GetDraft(ctx, templateID)
		if err != nil {
			return nil, 0, err
		}
		return d.Content, 0, nil
	}
	if version < 1 {
		tpl, err := s.store.GetTemplate(ctx, templateID, "")
		if err != nil {
			return nil, 0, err
		}
		if tpl.LatestVersion < 1 {
			return nil, 0, errNoPublishedVersion
		}
		version = tpl.LatestVersion
	}
	v, err := s.store.GetTemplateVersion(ctx, templateID, version)
	if err != nil {
		return nil, 0, err
	}
	return v.Content, v.Version, nil
}

func assetIDFromURL(src string) (string, bool) {
	const prefix = "/api/v1/assets/"
	if strings.HasPrefix(src, prefix) {
		id := strings.TrimPrefix(src, prefix)
		id = strings.SplitN(id, "?", 2)[0]
		if id != "" {
			return id, true
		}
	}
	return "", false
}

// documentToLabel converts stored template JSON into the shared label model and
// inlines asset URLs as data URLs so the render package stays filesystem-pure.
func (s *Server) documentToLabel(ctx context.Context, raw json.RawMessage) (*label.Template, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("template content is empty")
	}
	var tpl label.Template
	if err := json.Unmarshal(raw, &tpl); err != nil {
		return nil, err
	}
	if tpl.Size.WidthMM <= 0 || tpl.Size.HeightMM <= 0 {
		return nil, errors.New("template size must be positive")
	}
	for i := range tpl.Elements {
		src := strings.TrimSpace(tpl.Elements[i].Src)
		id, ok := assetIDFromURL(src)
		if !ok {
			continue
		}
		asset, err := s.store.GetAsset(ctx, id)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(s.store.AssetFilePath(asset))
		if err != nil {
			return nil, err
		}
		tpl.Elements[i].Src = "data:" + asset.MIME + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	return &tpl, nil
}

func (s *Server) canonicalRender(ctx context.Context, raw json.RawMessage, dpi int) (*render.Result, error) {
	tpl, err := s.documentToLabel(ctx, raw)
	if err != nil {
		return nil, err
	}
	return render.RenderPNG(tpl, render.Options{DPI: dpi})
}

func previewDPI(r *http.Request) int {
	value := r.URL.Query().Get("dpi")
	if value == "" {
		return 150
	}
	dpi, err := strconv.Atoi(value)
	if err != nil {
		return 150
	}
	if dpi < previewMinDPI {
		return previewMinDPI
	}
	if dpi > previewMaxDPI {
		return previewMaxDPI
	}
	return dpi
}

// handleRenderTemplatePreview renders canonical PNG from a published version or
// the current draft. The browser editor stays a preview; this output is the
// authoritative raster used for export, print and thumbnails.
func (s *Server) handleRenderTemplatePreview(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	id := r.PathValue("id")
	draft := r.URL.Query().Get("draft") == "1"
	version := 0
	if !draft {
		value := r.URL.Query().Get("version")
		if value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				writeError(w, http.StatusBadRequest, "template.version_invalid", "Invalid version")
				return
			}
			version = parsed
		}
	}
	raw, _, err := s.loadTemplateContent(r.Context(), id, version, draft)
	if err != nil {
		writeTemplateContentError(w, err)
		return
	}

	result, err := s.canonicalRender(r.Context(), raw, previewDPI(r))
	if err != nil {
		s.logger.Warn("canonical render failed", "template", id, "error", err)
		writeError(w, http.StatusUnprocessableEntity, "template.render_failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if draft {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=300")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(result.PNG)))
	_, _ = w.Write(result.PNG)
}

// generateCanonicalThumbnail renders a freshly published version and stores the
// server-authoritative thumbnail. Failures are logged and never block publish.
func (s *Server) generateCanonicalThumbnail(ctx context.Context, templateID string, raw json.RawMessage, actorID string) {
	result, err := s.canonicalRender(ctx, raw, 150)
	if err != nil {
		s.logger.Warn("canonical thumbnail render failed", "template", templateID, "error", err)
		return
	}
	shot, err := thumbnail.Generate(result.PNG)
	if err != nil {
		s.logger.Warn("canonical thumbnail resize failed", "template", templateID, "error", err)
		return
	}
	asset, err := s.store.SaveAsset(ctx, "template_thumbnail", shot.MIME, shot.Data, actorID)
	if err != nil {
		s.logger.Warn("canonical thumbnail store failed", "template", templateID, "error", err)
		return
	}
	if err := s.store.SetTemplateThumbnail(ctx, templateID, asset.ID, actorID, ""); err != nil {
		s.logger.Warn("canonical thumbnail attach failed", "template", templateID, "error", err)
	}
}

func writeTemplateContentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoPublishedVersion):
		writeError(w, http.StatusNotFound, "template.no_version", "Template has no published version")
	case errors.Is(err, sql.ErrNoRows):
		writeTemplateError(w, err, "template.not_found", "Template, version or draft not found")
	default:
		writeTemplateError(w, err, "template.read_failed", "Could not read template content")
	}
}
