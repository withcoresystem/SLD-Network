package api

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/store"
)

type ctxKey string

const (
	ctxRequestID ctxKey = "request_id"
	ctxPrincipal ctxKey = "principal"
	ctxSession   ctxKey = "session"
	ctxAgent     ctxKey = "agent"
)

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := store.NewID("req")
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxRequestID, id)))
	})
}

func (s *Server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("panic", "error", rec, "request_id", requestID(r), "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal.error", "Internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestID(r),
			"ip", clientIP(r),
		}
		if status >= 500 {
			s.logger.Error("http request", attrs...)
		} else {
			s.logger.Info("http request", attrs...)
		}
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("sld_session")
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			writeError(w, http.StatusUnauthorized, "auth.unauthenticated", "Authentication required")
			return
		}
		sess, err := s.store.GetSession(r.Context(), store.HashToken(cookie.Value))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "auth.unauthenticated", "Session expired or invalid")
			return
		}
		principal, err := s.store.LoadPrincipal(r.Context(), sess.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "auth.unauthenticated", "Account is not active")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			csrf := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(sess.CSRF)) != 1 {
				writeError(w, http.StatusForbidden, "auth.csrf_invalid", "Invalid CSRF token")
				return
			}
		}
		ctx := context.WithValue(r.Context(), ctxPrincipal, principal)
		ctx = context.WithValue(ctx, ctxSession, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requirePermission(permission string, next http.Handler) http.Handler {
	return s.requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil || !p.Has(permission) {
			writeError(w, http.StatusForbidden, "auth.forbidden", "Permission denied")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func principal(r *http.Request) *store.Principal {
	v, _ := r.Context().Value(ctxPrincipal).(*store.Principal)
	return v
}

func session(r *http.Request) store.Session {
	v, _ := r.Context().Value(ctxSession).(store.Session)
	return v
}

func requestID(r *http.Request) string {
	v, _ := r.Context().Value(ctxRequestID).(string)
	return v
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	host = strings.Trim(host, "[]")
	// The app is bound to loopback behind Caddy. Only trust forwarding headers
	// when the immediate peer is local so a remote client cannot spoof audit IPs.
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if forwarded := firstForwardedIP(r.Header.Get("X-Forwarded-For")); forwarded != "" {
			return forwarded
		}
		if real := strings.Trim(strings.TrimSpace(r.Header.Get("X-Real-IP")), "[]"); net.ParseIP(real) != nil {
			return real
		}
	}
	return host
}

func firstForwardedIP(value string) string {
	for _, part := range strings.Split(value, ",") {
		candidate := strings.Trim(strings.TrimSpace(part), "[]")
		if ip := net.ParseIP(candidate); ip != nil {
			return ip.String()
		}
	}
	return ""
}
