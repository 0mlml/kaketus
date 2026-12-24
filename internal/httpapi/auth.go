package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/0mlml/kaketus/internal/netutil"
)

const (
	sessionCookie = "kaketus_admin"
	sessionTTL    = 7 * 24 * time.Hour
)

// adminAccess decides whether r may use the admin API. It returns an HTTP
// status (0 = allowed) and a reason.
func (s *Server) adminAccess(r *http.Request) (int, string) {
	cfg := s.opt.Config
	local := netutil.IsLoopback(r.RemoteAddr)
	if cfg.AdminLocalOnly && !local {
		return http.StatusForbidden, "The admin page is only available on the host machine (KAKETUS_ADMIN_LOCAL_ONLY=true)."
	}
	if !s.hostAllowed(r.Host) {
		return http.StatusForbidden, "Unrecognized Host header."
	}
	if local && cfg.AdminTrustLocalhost {
		return 0, ""
	}
	if cfg.AdminPassword == "" {
		return http.StatusForbidden, "Set KAKETUS_ADMIN_PASSWORD to allow admin access from other devices."
	}
	if s.validSession(r) {
		return 0, ""
	}
	return http.StatusUnauthorized, "Login required."
}

// admin wraps admin handlers with access control and a same-origin check for
// state-changing requests.
func (s *Server) admin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status, reason := s.adminAccess(r); status != 0 {
			writeErr(w, status, reason)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "cross-origin request refused")
			return
		}
		h.ServeHTTP(w, r)
	})
}

// sameOrigin rejects requests whose Origin header names another site.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// hostAllowed defends against DNS rebinding: the admin API answers only to
// IP literals, localhost, mDNS names, this machine's hostname and the
// configured join URL.
func (s *Server) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return true
	}
	if hn, err := os.Hostname(); err == nil && strings.EqualFold(host, hn) {
		return true
	}
	for _, raw := range []string{s.opt.Config.PublicURL, s.opt.Settings.Get().JoinURL} {
		if u, err := url.Parse(raw); err == nil && raw != "" && strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	return false
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[c.Value]
	if !ok || time.Now().After(exp) {
		delete(s.sessions, c.Value)
		return false
	}
	return true
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	status, reason := s.adminAccess(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": status == 0,
		"canLogin":      status == http.StatusUnauthorized,
		"reason":        reason,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin request refused")
		return
	}
	if status, reason := s.adminAccess(r); status == http.StatusForbidden {
		writeErr(w, status, reason)
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	pw := s.opt.Config.AdminPassword
	if pw == "" || subtle.ConstantTimeCompare([]byte(body.Password), []byte(pw)) != 1 {
		time.Sleep(750 * time.Millisecond) // slow down guessing
		writeErr(w, http.StatusUnauthorized, "Wrong password.")
		return
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	s.mu.Lock()
	now := time.Now()
	for k, exp := range s.sessions {
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[token] = now.Add(sessionTTL)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		MaxAge: int(sessionTTL / time.Second), HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: s.opt.Config.TLS(),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
