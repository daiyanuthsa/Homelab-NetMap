package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"homelab-netmap/internal/config"
	"homelab-netmap/internal/poller"
	"homelab-netmap/internal/store"
)

func newTestServerWithAuth(t *testing.T) *Server {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("s3cr3t-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt hash: %v", err)
	}
	topo := &config.Topology{
		PollIntervalSeconds: 5,
		Devices: []config.Device{
			{ID: "r1", Name: "Router", Host: "192.168.1.1"},
		},
	}
	return NewServer(ServerDeps{
		Topo:     topo,
		State:    store.NewStateStore(topo),
		Hub:      poller.NewSSEHub(),
		Auth:     NewAuth(AuthConfig{Username: "admin", PasswordHash: string(hash), Secret: "test-secret"}),
		MockMode: true,
	})
}

func TestAuthLoginProtectsEndpointsAndLogout(t *testing.T) {
	srv := newTestServerWithAuth(t)
	h := srv.Handler()

	// Unauthenticated call to /api/logs must return 401.
	req := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", rec.Code)
	}

	// Wrong password must return 401.
	badLogin := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"username":"admin","password":"wrong"}`))
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badLogin)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", badRec.Code)
	}

	// Valid login must set HttpOnly session cookie.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"username":"admin","password":"s3cr3t-pass"}`))
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}

	// Authenticated request must succeed.
	authReq := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	authReq.AddCookie(cookies[0])
	authRec := httptest.NewRecorder()
	h.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d", authRec.Code)
	}

	// Logout clears cookie.
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutRec := httptest.NewRecorder()
	h.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutRec.Code)
	}
	if got := logoutRec.Result().Cookies(); len(got) == 0 || got[0].MaxAge >= 0 {
		t.Fatalf("expected expired cookie on logout, got %+v", got)
	}
}
