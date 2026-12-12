package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/auth"
	"github.com/withcoresystem/sld-network/internal/server/store"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type meResponse struct {
	User        store.User   `json:"user"`
	Roles       []store.Role `json:"roles"`
	Permissions []string     `json:"permissions"`
	CSRFToken   string       `json:"csrfToken,omitempty"`
	ExpiresAt   string       `json:"expiresAt,omitempty"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid", "Invalid JSON request")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "auth.invalid", "Username and password are required")
		return
	}

	user, hash, err := s.store.GetUserByUsername(r.Context(), req.Username)
	if err != nil || !auth.VerifyPassword(hash, req.Password) {
		_ = s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
			ActorType: "user", Action: "auth.login_failed", ResourceType: "session",
			Outcome: "failure", Severity: "warning", SourceIP: clientIP(r),
			Metadata: map[string]any{"username": req.Username},
		})
		writeError(w, http.StatusUnauthorized, "auth.invalid_credentials", "Invalid username or password")
		return
	}
	if !user.Active {
		_ = s.store.WriteAudit(r.Context(), nil, store.AuditEvent{
			ActorType: "user", ActorID: user.ID, Action: "auth.login_failed",
			ResourceType: "session", Outcome: "denied", Severity: "warning",
			SourceIP: clientIP(r), Metadata: map[string]any{"reason": "inactive"},
		})
		writeError(w, http.StatusForbidden, "auth.inactive", "Account is disabled")
		return
	}

	token, err := store.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth.session_failed", "Could not create session")
		return
	}
	csrf, err := store.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth.session_failed", "Could not create session")
		return
	}
	now := time.Now().UTC()
	idleTTL := s.sessionIdleTTL(r.Context())
	expires := now.Add(idleTTL)
	absoluteTTL := 8 * time.Hour
	if idleTTL > absoluteTTL {
		absoluteTTL = idleTTL
	}
	absoluteExpires := now.Add(absoluteTTL)
	if err := s.store.CreateSession(r.Context(), user.ID, store.HashToken(token), csrf,
		clientIP(r), r.UserAgent(), expires, absoluteExpires); err != nil {
		writeError(w, http.StatusInternalServerError, "auth.session_failed", "Could not create session")
		return
	}
	s.setSessionCookie(w, token, expires)

	principal, err := s.store.LoadPrincipal(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "auth.session_failed", "Could not load account")
		return
	}
	writeJSON(w, http.StatusOK, s.mePayload(principal, csrf, expires))
}

func (s *Server) sessionIdleTTL(ctx context.Context) time.Duration {
	ttl := s.cfg.SessionTTL
	if settings, err := s.store.GetSystemSettings(ctx); err == nil && settings.SessionTimeoutMinutes > 0 {
		ttl = time.Duration(settings.SessionTimeoutMinutes) * time.Minute
	}
	return ttl
}

// handleRefreshSession slides the idle deadline after real user activity. It is
// called by the web client on input events, not by background polling.
func (s *Server) handleRefreshSession(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	sess := session(r)
	cookie, err := r.Cookie("sld_session")
	if p == nil || sess.ID == "" || err != nil {
		writeError(w, http.StatusUnauthorized, "auth.unauthenticated", "Authentication required")
		return
	}
	expires := time.Now().UTC().Add(s.sessionIdleTTL(r.Context()))
	if !sess.AbsoluteExpiresAt.IsZero() && expires.After(sess.AbsoluteExpiresAt) {
		expires = sess.AbsoluteExpiresAt
	}
	if err := s.store.TouchSession(r.Context(), sess.ID, expires); err != nil {
		writeError(w, http.StatusInternalServerError, "auth.session_failed", "Could not extend session")
		return
	}
	s.setSessionCookie(w, cookie.Value, expires)
	writeJSON(w, http.StatusOK, map[string]string{
		"expiresAt": expires.UTC().Format(time.RFC3339Nano),
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	sess := session(r)
	if p == nil {
		writeError(w, http.StatusUnauthorized, "auth.unauthenticated", "Authentication required")
		return
	}
	writeJSON(w, http.StatusOK, s.mePayload(p, sess.CSRF, sess.ExpiresAt))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := session(r)
	if sess.ID != "" {
		_ = s.store.DeleteSession(r.Context(), sess.ID, sess.UserID, clientIP(r))
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mePayload(p *store.Principal, csrf string, expires time.Time) meResponse {
	perms := make([]string, 0, len(p.Permissions))
	for k := range p.Permissions {
		perms = append(perms, k)
	}
	sort.Strings(perms)
	exp := ""
	if !expires.IsZero() {
		exp = expires.UTC().Format(time.RFC3339Nano)
	}
	return meResponse{
		User: p.User, Roles: p.Roles, Permissions: perms,
		CSRFToken: csrf, ExpiresAt: exp,
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sld_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sld_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}
