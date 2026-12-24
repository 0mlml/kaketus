// Package httpapi serves the phone and admin web apps, the player WebSocket
// endpoint and the admin REST API.
package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/hub"
	"github.com/0mlml/kaketus/internal/layout"
	"github.com/0mlml/kaketus/internal/netutil"
	"github.com/0mlml/kaketus/internal/transport/ws"
)

// Options configure a Server.
type Options struct {
	Config   *config.Config
	Hub      *hub.Hub
	Layouts  *layout.Store
	Settings *config.SettingsStore
	Static   fs.FS // built web app (web/dist)
	Log      *slog.Logger
	Version  string
	// DriverName and DriverError describe the gamepad backend for the admin page.
	DriverName, DriverError string
}

// Server is the HTTP front end.
type Server struct {
	opt Options
	log *slog.Logger
	mux *http.ServeMux

	mu       sync.Mutex
	sessions map[string]time.Time // admin session token → expiry
}

// New builds the server and its routes.
func New(opt Options) *Server {
	s := &Server{opt: opt, log: opt.Log, mux: http.NewServeMux(), sessions: map[string]time.Time{}}
	s.routes()
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.opt.Version})
	})
	m.HandleFunc("GET /ws", s.handlePlayerWS)

	m.HandleFunc("GET /api/admin/session", s.handleSession)
	m.HandleFunc("POST /api/admin/login", s.handleLogin)
	m.HandleFunc("POST /api/admin/logout", s.handleLogout)

	a := func(pattern string, h http.HandlerFunc) { m.Handle(pattern, s.admin(h)) }
	a("GET /api/admin/state", s.handleState)
	a("PATCH /api/admin/settings", s.handleSettings)
	a("POST /api/admin/pin/rotate", s.handleRotatePIN)
	a("GET /api/admin/qr.png", s.handleQR)
	a("GET /api/admin/layouts", s.handleListLayouts)
	a("POST /api/admin/layouts", s.handleCreateLayout)
	a("GET /api/admin/layouts/{id}", s.handleGetLayout)
	a("PUT /api/admin/layouts/{id}", s.handlePutLayout)
	a("DELETE /api/admin/layouts/{id}", s.handleDeleteLayout)
	a("GET /api/admin/players", s.handlePlayers)
	a("PATCH /api/admin/players/{id}", s.handlePatchPlayer)
	a("POST /api/admin/players/{id}/kick", s.handleKick)
	a("POST /api/admin/players/kick-all", s.handleKickAll)
	a("POST /api/admin/players/reorder", s.handleReorder)
	a("GET /api/admin/events", s.handleEvents)

	m.Handle("/", s.static())
}

// ---- player endpoint ----

func (s *Server) handlePlayerWS(w http.ResponseWriter, r *http.Request) {
	conn, err := ws.Accept(w, r)
	if err != nil {
		s.log.Debug("player websocket rejected", "err", err)
		return
	}
	s.opt.Hub.Serve(r.Context(), conn)
}

// ---- join URL ----

// listenPort returns the port of the listen address.
func (s *Server) listenPort() string {
	_, port, err := net.SplitHostPort(s.opt.Config.Listen)
	if err != nil {
		return "8080"
	}
	return port
}

func (s *Server) scheme() string {
	if s.opt.Config.TLS() {
		return "https"
	}
	return "http"
}

// JoinURL is the base URL phones should open.
func (s *Server) JoinURL() string {
	if u := s.opt.Config.PublicURL; u != "" {
		return u
	}
	if u := s.opt.Settings.Get().JoinURL; u != "" {
		return strings.TrimRight(u, "/")
	}
	host := ""
	if h, _, err := net.SplitHostPort(s.opt.Config.Listen); err == nil && h != "" && h != "0.0.0.0" && h != "::" {
		host = h
	} else if c := netutil.LANCandidates(); len(c) > 0 {
		host = c[0].IP
	} else {
		host = "localhost"
	}
	port := s.listenPort()
	if (s.scheme() == "http" && port == "80") || (s.scheme() == "https" && port == "443") {
		return s.scheme() + "://" + host
	}
	return s.scheme() + "://" + net.JoinHostPort(host, port)
}

// JoinURLWithPIN is what the QR code encodes.
func (s *Server) JoinURLWithPIN() string {
	return s.JoinURL() + "/?pin=" + url.QueryEscape(s.opt.Settings.Get().PIN)
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

const maxBody = 256 << 10

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "expected application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		}
		return false
	}
	return true
}
