package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "netmap_session"
	sessionTTL        = 24 * time.Hour
)

type contextKey string

const actorContextKey contextKey = "netmap_actor"

// AuthConfig configures single-admin authentication.
type AuthConfig struct {
	Username     string
	PasswordHash string
	Secret       string
}

// Auth manages single-admin login and stateless HMAC-signed HttpOnly session cookies.
type Auth struct {
	enabled  bool
	username string
	hash     []byte
	secret   []byte
}

// NewAuth initializes Auth. If PasswordHash is empty, auth is disabled.
func NewAuth(cfg AuthConfig) *Auth {
	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		username = "admin"
	}
	hash := strings.TrimSpace(cfg.PasswordHash)
	if hash == "" {
		return &Auth{
			enabled:  false,
			username: username,
		}
	}

	secret := []byte(strings.TrimSpace(cfg.Secret))
	if len(secret) == 0 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}

	return &Auth{
		enabled:  true,
		username: username,
		hash:     []byte(hash),
		secret:   secret,
	}
}

// Enabled reports whether admin login is enforced.
func (a *Auth) Enabled() bool {
	return a != nil && a.enabled
}

func (a *Auth) verifyCredentials(username, password string) bool {
	if !a.Enabled() {
		return true
	}
	if subtle.ConstantTimeCompare([]byte(username), []byte(a.username)) != 1 {
		return false
	}
	return bcrypt.CompareHashAndPassword(a.hash, []byte(password)) == nil
}

func (a *Auth) signToken(username string, exp time.Time) string {
	payload := fmt.Sprintf("%s|%d", username, exp.Unix())
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig
}

func (a *Auth) verifyToken(token string) (string, error) {
	encoded, sigStr, ok := strings.Cut(token, ".")
	if !ok || encoded == "" || sigStr == "" {
		return "", errors.New("malformed token")
	}

	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(encoded))
	expectedSig := mac.Sum(nil)

	actualSig, err := base64.RawURLEncoding.DecodeString(sigStr)
	if err != nil || !hmac.Equal(actualSig, expectedSig) {
		return "", errors.New("invalid signature")
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid payload")
	}

	user, expStr, ok := strings.Cut(string(raw), "|")
	if !ok || user == "" {
		return "", errors.New("invalid payload format")
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return "", errors.New("session expired")
	}
	return user, nil
}

func (a *Auth) sessionUser(r *http.Request) (string, bool) {
	if !a.Enabled() {
		return a.username, true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	user, err := a.verifyToken(c.Value)
	if err != nil {
		return "", false
	}
	return user, true
}

func actorFromRequest(r *http.Request) string {
	if v, ok := r.Context().Value(actorContextKey).(string); ok && v != "" {
		return v
	}
	return "admin"
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := s.auth.sessionUser(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "authentication required",
			})
			return
		}
		ctx := context.WithValue(r.Context(), actorContextKey, user)
		next(w, r.WithContext(ctx))
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.auth.sessionUser(r)
	resp := map[string]any{
		"auth_enabled":  s.auth.Enabled(),
		"authenticated": ok,
	}
	if ok {
		resp["username"] = user
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"auth_enabled":  false,
			"authenticated": true,
			"username":      s.auth.username,
		})
		return
	}

	var req loginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid login payload"})
		return
	}

	if !s.auth.verifyCredentials(strings.TrimSpace(req.Username), req.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid username or password"})
		return
	}

	exp := time.Now().Add(sessionTTL)
	token := s.auth.signToken(s.auth.username, exp)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		Expires:  exp,
		MaxAge:   int(sessionTTL.Seconds()),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"auth_enabled":  true,
		"authenticated": true,
		"username":      s.auth.username,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
