package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/auth"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

const (
	sessionCookieName = "lfc_admin_session"
	csrfCookieName    = "lfc_admin_csrf"
	csrfHeaderName    = "X-CSRF-Token"
)

type adminContextKey string

const (
	adminUserKey    adminContextKey = "admin_user"
	adminSessionKey adminContextKey = "admin_session"
	bearerAuthKey   adminContextKey = "admin_bearer_auth"
)

type loginAttempt struct {
	failures int
	resetAt  time.Time
}

type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: map[string]*loginAttempt{}}
}

func (l *loginLimiter) allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if entry, ok := l.attempts[key]; ok {
		if now.After(entry.resetAt) {
			delete(l.attempts, key)
			return true
		}
		return entry.failures < 5
	}
	return true
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	entry, ok := l.attempts[key]
	if !ok || now.After(entry.resetAt) {
		l.attempts[key] = &loginAttempt{failures: 1, resetAt: now.Add(15 * time.Minute)}
		return
	}
	entry.failures++
}

func (l *loginLimiter) success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Server) admin(roles []string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, session, bearerMode, apiErr := s.authenticateAdmin(w, r)
		if apiErr != nil {
			writeError(w, apiErr)
			return
		}
		if len(roles) > 0 {
			allowed := false
			for _, role := range roles {
				if user.Role == role {
					allowed = true
					break
				}
			}
			if !allowed {
				writeError(w, forbidden("You do not have permission to perform this action."))
				return
			}
		}

		mutating := r.Method == http.MethodPost || r.Method == http.MethodPut ||
			r.Method == http.MethodPatch || r.Method == http.MethodDelete
		if mutating && !bearerMode {
			headerToken := r.Header.Get(csrfHeaderName)
			cookie, cookieErr := r.Cookie(csrfCookieName)
			if headerToken == "" || cookieErr != nil || !auth.ConstantTimeEqual(headerToken, cookie.Value) ||
				!auth.ConstantTimeEqual(auth.HashToken(headerToken), session.CSRFTokenHash) {
				writeError(w, &APIError{Status: http.StatusForbidden, Code: "csrf_failed", Message: "Your session could not be verified. Please sign in again."})
				return
			}
		}

		ctx := context.WithValue(r.Context(), adminUserKey, user)
		ctx = context.WithValue(ctx, adminSessionKey, session)
		ctx = context.WithValue(ctx, bearerAuthKey, bearerMode)
		next(w, r.WithContext(ctx))
	})
}

func (s *Server) authenticateAdmin(w http.ResponseWriter, r *http.Request) (*models.AdminUser, *store.AdminSession, bool, *APIError) {
	var token string
	bearerMode := false
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		token = strings.TrimSpace(authHeader[7:])
		bearerMode = true
	} else {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			return nil, nil, false, unauthorized("Authentication required.")
		}
		token = cookie.Value
	}
	session, user, err := s.store.GetSession(r.Context(), auth.HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, bearerMode, unauthorized("Your session has expired. Please sign in again.")
		}
		s.logError(r, err, "session lookup failed")
		return nil, nil, bearerMode, internalError()
	}
	_ = s.store.TouchSession(r.Context(), session.ID)
	return user, session, bearerMode, nil
}

func currentAdmin(r *http.Request) *models.AdminUser {
	user, _ := r.Context().Value(adminUserKey).(*models.AdminUser)
	return user
}

func currentSession(r *http.Request) *store.AdminSession {
	session, _ := r.Context().Value(adminSessionKey).(*store.AdminSession)
	return session
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.loginLimits.allowed(ip) {
		writeError(w, &APIError{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Message: "Too many sign-in attempts. Please try again later."})
		return
	}
	var req loginRequest
	if apiErr := decodeJSON(w, r, &req, 16<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		writeError(w, badRequest("Email and password are required.", nil))
		return
	}
	user, hash, err := s.store.GetAdminUserByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.loginLimits.fail(ip)
			writeError(w, unauthorized("Invalid email or password."))
			return
		}
		s.logError(r, err, "admin lookup failed")
		writeError(w, internalError())
		return
	}
	if !user.IsActive || !auth.CheckPassword(hash, req.Password) {
		s.loginLimits.fail(ip)
		writeError(w, unauthorized("Invalid email or password."))
		return
	}

	sessionToken, err := randomToken()
	if err != nil {
		s.logError(r, err, "session token generation failed")
		writeError(w, internalError())
		return
	}
	csrfToken, err := randomToken()
	if err != nil {
		s.logError(r, err, "csrf token generation failed")
		writeError(w, internalError())
		return
	}
	expiresAt := time.Now().Add(s.cfg.SessionTTL)
	session := &store.AdminSession{
		AdminUserID:   user.ID,
		TokenHash:     auth.HashToken(sessionToken),
		CSRFTokenHash: auth.HashToken(csrfToken),
		ExpiresAt:     expiresAt,
		IPAddress:     ip,
		UserAgent:     truncate(r.UserAgent(), 300),
	}
	if err := s.store.CreateSession(r.Context(), session); err != nil {
		s.logError(r, err, "session creation failed")
		writeError(w, internalError())
		return
	}
	_ = s.store.DeleteExpiredSessions(r.Context())
	s.loginLimits.success(ip)

	maxAge := int(s.cfg.SessionTTL.Seconds())
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SessionSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   maxAge,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false,
		Secure:   s.cfg.SessionSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   maxAge,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       user,
		"csrf_token": csrfToken,
		"expires_at": expiresAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	session := currentSession(r)
	if session != nil {
		if err := s.store.DeleteSession(r.Context(), session.TokenHash); err != nil && !errors.Is(err, store.ErrNotFound) {
			s.logError(r, err, "session deletion failed")
			writeError(w, internalError())
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.cfg.SessionSecure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	http.SetCookie(w, &http.Cookie{Name: csrfCookieName, Value: "", Path: "/", SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := currentAdmin(r)
	response := map[string]any{"user": user}
	if cookie, err := r.Cookie(csrfCookieName); err == nil {
		response["csrf_token"] = cookie.Value
	}
	writeJSON(w, http.StatusOK, response)
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
