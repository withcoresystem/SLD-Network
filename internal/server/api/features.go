package api

import "net/http"

func (s *Server) handleGetFeatures(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSystemSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "features.read_failed", "Could not read features")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sidecarPrintEnabled": settings.SidecarPrintEnabled,
	})
}
