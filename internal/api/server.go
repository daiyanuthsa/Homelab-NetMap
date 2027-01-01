package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"homelab-netmap/internal/config"
	"homelab-netmap/internal/drivers"
	"homelab-netmap/internal/poller"
	"homelab-netmap/internal/store"
)

// ServerDeps groups dependencies required by the HTTP API server.
type ServerDeps struct {
	Topo      *config.Topology
	State     *store.StateStore
	Hub       *poller.SSEHub
	Drivers   *drivers.Manager
	Audit     *store.AuditStore
	Auth      *Auth
	WebFS     fs.FS
	OnRefresh func()
	MockMode  bool
}

// Server serves the REST API, SSE stream, and built React static assets.
type Server struct {
	topo      *config.Topology
	state     *store.StateStore
	hub       *poller.SSEHub
	drivers   *drivers.Manager
	audit     *store.AuditStore
	auth      *Auth
	webFS     fs.FS
	onRefresh func()
	mockMode  bool
}

// NewServer constructs an API server instance.
func NewServer(deps ServerDeps) *Server {
	auth := deps.Auth
	if auth == nil {
		auth = NewAuth(AuthConfig{})
	}
	return &Server{
		topo:      deps.Topo,
		state:     deps.State,
		hub:       deps.Hub,
		drivers:   deps.Drivers,
		audit:     deps.Audit,
		auth:      auth,
		webFS:     deps.WebFS,
		onRefresh: deps.OnRefresh,
		mockMode:  deps.MockMode,
	}
}

// Handler returns the configured HTTP mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Auth endpoints
	mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)

	// Read path
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/topology", s.handleTopology)
	mux.HandleFunc("GET /api/events", s.handleEvents)

	// Control path (protected when ADMIN_PASSWORD_HASH is configured)
	mux.HandleFunc("POST /api/devices/{id}/ports/{port}/state", s.requireAuth(s.handleSetPortState))
	mux.HandleFunc("POST /api/devices/{id}/ports/{port}/vlan", s.requireAuth(s.handleSetPortVlan))
	mux.HandleFunc("POST /api/devices/{id}/save", s.requireAuth(s.handleSaveConfig))
	mux.HandleFunc("GET /api/devices/{id}/config", s.requireAuth(s.handleGetConfig))
	mux.HandleFunc("GET /api/logs", s.requireAuth(s.handleGetLogs))

	if s.webFS != nil {
		mux.Handle("/", spaEmbeddedServer(s.webFS))
	} else {
		mux.Handle("/", spaFileServer(filepath.Join("web", "dist")))
	}
	return mux
}

func spaEmbeddedServer(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if info, err := fs.Stat(staticFS, clean); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		index, err := fs.ReadFile(staticFS, "index.html")
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "embedded frontend missing index.html",
			})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
}

func spaFileServer(distDir string) http.Handler {
	fs := http.FileServer(http.Dir(distDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		if info, err := os.Stat(filepath.Join(distDir, "index.html")); err != nil || info.IsDir() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "frontend not built (missing web/dist/index.html)",
			})
			return
		}

		reqPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		target := filepath.Join(distDir, reqPath)
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(distDir, "index.html"))
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"mock_mode": s.mockMode,
	})
}

func (s *Server) handleTopology(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"topology": s.topo.Sanitized(),
		"state":    s.state.Snapshot(),
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	// Disable HTTP write deadline for long-lived SSE stream.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Send initial snapshot immediately upon connection.
	if initial, err := json.Marshal(s.state.Snapshot()); err == nil {
		_, _ = fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", initial)
		flusher.Flush()
	}

	ch, unsubscribe := s.hub.Subscribe()
	defer unsubscribe()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case payload, ok := <-ch:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
