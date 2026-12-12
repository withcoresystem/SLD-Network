package api

import (
	"database/sql"
	"errors"
	"net/http"
)

func (s *Server) handleGetRolePermissions(w http.ResponseWriter, r *http.Request) {
	matrix, err := s.store.GetRolePermissionMatrix(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "rbac.read_failed", "Could not read role permissions")
		return
	}
	writeJSON(w, http.StatusOK, matrix)
}

type rolePermissionsRequest struct {
	Permissions []string `json:"permissions"`
}

func (s *Server) handleUpdateRolePermissions(w http.ResponseWriter, r *http.Request) {
	var req rolePermissionsRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	if err := s.store.UpdateRolePermissions(r.Context(), r.PathValue("id"), req.Permissions, p.User.ID, clientIP(r)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "role.not_found", "Role not found")
			return
		}
		writeError(w, http.StatusBadRequest, "rbac.update_failed", err.Error())
		return
	}
	matrix, err := s.store.GetRolePermissionMatrix(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "rbac.read_failed", "Permissions saved but could not reload")
		return
	}
	writeJSON(w, http.StatusOK, matrix)
}
