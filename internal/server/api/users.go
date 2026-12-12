package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/withcoresystem/sld-network/internal/server/auth"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type createUserRequest struct {
	Username    string   `json:"username"`
	DisplayName string   `json:"displayName"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	Roles       []string `json:"roles"`
	PrimaryRole string   `json:"primaryRole"`
}

type updateUserRequest struct {
	DisplayName *string  `json:"displayName"`
	Email       *string  `json:"email"`
	Active      *bool    `json:"active"`
	Roles       []string `json:"roles"`
	PrimaryRole *string  `json:"primaryRole"`
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "user.list_failed", "Could not list users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	if strings.TrimSpace(req.Username) == "" {
		writeError(w, http.StatusBadRequest, "user.username_required", "Username is required")
		return
	}
	if len(req.Roles) == 0 {
		writeError(w, http.StatusBadRequest, "user.roles_required", "At least one role is required")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "user.password_invalid", err.Error())
		return
	}
	p := principal(r)
	user, err := s.store.CreateUser(r.Context(), store.CreateUserInput{
		Username: req.Username, DisplayName: req.DisplayName, Email: req.Email,
		PasswordHash: hash, Roles: req.Roles, PrimaryRole: req.PrimaryRole,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "user.create_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "user.id_required", "User id is required")
		return
	}
	var req updateUserRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	p := principal(r)
	user, err := s.store.UpdateUser(r.Context(), id, store.UpdateUserInput{
		DisplayName: req.DisplayName, Email: req.Email, Active: req.Active,
		Roles: req.Roles, PrimaryRole: req.PrimaryRole,
	}, p.User.ID, clientIP(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, "user.update_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, user)
}

type setPasswordRequest struct {
	Password string `json:"password"`
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "user.id_required", "User id is required")
		return
	}
	p := principal(r)
	if err := s.store.DeleteUser(r.Context(), id, p.User.ID, clientIP(r)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "user.not_found", "User not found")
			return
		}
		writeError(w, http.StatusBadRequest, "user.delete_failed", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetUserPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "user.id_required", "User id is required")
		return
	}
	var req setPasswordRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "user.password_invalid", err.Error())
		return
	}
	p := principal(r)
	if err := s.store.SetUserPassword(r.Context(), id, hash, p.User.ID, clientIP(r)); err != nil {
		writeError(w, http.StatusBadRequest, "user.password_failed", "Could not change password")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.store.ListRoles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "role.list_failed", "Could not list roles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": roles})
}

func (s *Server) handleListPermissions(w http.ResponseWriter, r *http.Request) {
	perms, err := s.store.ListPermissions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "permission.list_failed", "Could not list permissions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": perms})
}
