package api

import (
	"net/http"

	"github.com/withcoresystem/sld-network/internal/formatdata"
)

type formatDataRequest struct {
	Rows    []map[string]any                  `json:"rows"`
	Formats map[string]formatdata.FieldFormat `json:"formats"`
}

// handleFormatData applies the whitelisted field-format rules to rows in the
// browser's static dataset. Column format is a designer convenience; it uses
// the same engine as connector previews and print profiles so values match.
func (s *Server) handleFormatData(w http.ResponseWriter, r *http.Request) {
	var req formatDataRequest
	if err := decodeJSON(w, r, &req, 16<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if len(req.Rows) > 5000 {
		writeError(w, http.StatusBadRequest, "format.rows_limit", "At most 5000 rows can be formatted at once")
		return
	}
	if len(req.Formats) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"rows": req.Rows})
		return
	}
	if err := formatdata.Validate(req.Formats); err != nil {
		writeError(w, http.StatusBadRequest, "format.invalid", err.Error())
		return
	}
	rows, err := formatdata.Apply(req.Rows, req.Formats)
	if err != nil {
		writeError(w, http.StatusBadRequest, "format.failed", err.Error())
		return
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}
