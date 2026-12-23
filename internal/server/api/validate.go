package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/validate"
)

type validateTemplateRequest struct {
	Content json.RawMessage `json:"content"`
	Data    map[string]any  `json:"data"`
	Index   int             `json:"index"`
}

// handleValidateTemplate reports missing fields, text overflow and invalid
// barcodes for the current designer document and optional data row. Validation
// is intentionally read-only: it never creates or mutates a draft.
func (s *Server) handleValidateTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.guardTemplate(w, r) {
		return
	}
	var req validateTemplateRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &req, 8<<20); err != nil {
			writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
			return
		}
	}
	raw := req.Content
	if len(bytes.TrimSpace(raw)) == 0 {
		d, err := s.store.GetDraft(r.Context(), r.PathValue("id"))
		if err != nil {
			writeTemplateError(w, err, "template.draft_failed", "Could not read draft")
			return
		}
		raw = d.Content
	}
	var pages []label.ResolvedPage
	parsed, resolved, err := label.ResolveDocumentJSON(raw)
	_ = parsed
	if err != nil {
		writeError(w, http.StatusBadRequest, "template.invalid_json", err.Error())
		return
	}
	pages = resolved
	if req.Index < 0 {
		req.Index = 0
	}
	issues := []validate.Issue{}
	multi := len(pages) > 1
	for _, page := range pages {
		tpl := page.Template
		pageIssues := validate.Template(tpl, resolveValidationCode(tpl, req.Data, req.Index), req.Index)
		for _, issue := range pageIssues {
			if multi {
				issue.PageIndex = page.Index
				issue.PageName = page.Name
			}
			issues = append(issues, issue)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

// resolveValidationCode mirrors the designer preview: dynamic {{code}} values
// are resolved from the configured code rule without consuming a real
// sequence number.
func resolveValidationCode(tpl *label.Template, data map[string]any, index int) map[string]any {
	if tpl == nil || tpl.Code == nil || strings.TrimSpace(tpl.Code.Pattern) == "" {
		return data
	}
	start, step := tpl.Code.Start, tpl.Code.Step
	if start == 0 {
		start = 1
	}
	if step == 0 {
		step = 1
	}
	out := map[string]any{}
	for k, v := range data {
		out[k] = v
	}
	out["code"] = label.ResolveCode(*tpl.Code, data, start+index*step, time.Now())
	return out
}
