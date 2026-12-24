package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/gamepad/fake"
	"github.com/0mlml/kaketus/internal/hub"
	"github.com/0mlml/kaketus/internal/layout"
)

func newServer(t *testing.T, mut func(*config.Config)) *Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	cfg := &config.Config{
		Listen: ":8080", DataDir: dir, AdminLocalOnly: true, AdminTrustLocalhost: true,
	}
	if mut != nil {
		mut(cfg)
	}
	st, err := config.OpenSettings(cfg, layout.DefaultID)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := layout.Open(dir+"/layouts", log)
	if err != nil {
		t.Fatal(err)
	}
	h := hub.New(hub.Options{Driver: &fake.Driver{}, Layouts: ls, Settings: st, Log: log})
	t.Cleanup(h.Close)
	static := fstest.MapFS{
		"index.html":    {Data: []byte("pad")},
		"admin.html":    {Data: []byte("admin")},
		"assets/app.js": {Data: []byte("js")},
	}
	return New(Options{Config: cfg, Hub: h, Layouts: ls, Settings: st, Static: static, Log: log})
}

type req struct {
	method, path, remote, host, origin, body string
	cookie                                   *http.Cookie
}

func (s *Server) do(r req) *httptest.ResponseRecorder {
	if r.method == "" {
		r.method = http.MethodGet
	}
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	hr := httptest.NewRequest(r.method, r.path, body)
	hr.RemoteAddr = r.remote
	if hr.RemoteAddr == "" {
		hr.RemoteAddr = "127.0.0.1:5555"
	}
	hr.Host = r.host
	if hr.Host == "" {
		hr.Host = "localhost:8080"
	}
	if r.origin != "" {
		hr.Header.Set("Origin", r.origin)
	}
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	if r.cookie != nil {
		hr.AddCookie(r.cookie)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, hr)
	return w
}

func TestAdminLocalOnly(t *testing.T) {
	s := newServer(t, nil)
	if w := s.do(req{path: "/api/admin/state"}); w.Code != http.StatusOK {
		t.Fatalf("localhost: %d %s", w.Code, w.Body)
	}
	if w := s.do(req{path: "/api/admin/state", remote: "192.168.1.50:1234"}); w.Code != http.StatusForbidden {
		t.Fatalf("LAN: %d", w.Code)
	}
}

func TestAdminHostCheck(t *testing.T) {
	s := newServer(t, nil)
	for host, want := range map[string]int{
		"evil.example.com":   http.StatusForbidden,
		"127.0.0.1:8080":     http.StatusOK,
		"[::1]:8080":         http.StatusOK,
		"192.168.1.10:8080":  http.StatusOK,
		"my-laptop.local":    http.StatusOK,
		"rebind.example.org": http.StatusForbidden,
	} {
		if w := s.do(req{path: "/api/admin/state", host: host}); w.Code != want {
			t.Errorf("Host %s: got %d want %d", host, w.Code, want)
		}
	}
}

func TestAdminCrossOrigin(t *testing.T) {
	s := newServer(t, nil)
	w := s.do(req{method: "POST", path: "/api/admin/pin/rotate", origin: "http://evil.example.com"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST: %d", w.Code)
	}
	w = s.do(req{method: "POST", path: "/api/admin/pin/rotate", origin: "http://localhost:8080"})
	if w.Code != http.StatusOK {
		t.Fatalf("same-origin POST: %d %s", w.Code, w.Body)
	}
}

func TestAdminPasswordLogin(t *testing.T) {
	s := newServer(t, func(c *config.Config) {
		c.AdminLocalOnly = false
		c.AdminPassword = "hunter2"
	})
	lan := "192.168.1.50:1234"
	if w := s.do(req{path: "/api/admin/state", remote: lan}); w.Code != http.StatusUnauthorized {
		t.Fatalf("no session: %d", w.Code)
	}
	if w := s.do(req{method: "POST", path: "/api/admin/login", remote: lan, body: `{"password":"nope"}`}); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", w.Code)
	}
	w := s.do(req{method: "POST", path: "/api/admin/login", remote: lan, body: `{"password":"hunter2"}`})
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie not HttpOnly/SameSite=Strict")
	}
	if w := s.do(req{path: "/api/admin/state", remote: lan, cookie: cookie}); w.Code != http.StatusOK {
		t.Fatalf("with session: %d", w.Code)
	}
}

func TestNoPasswordMeansNoRemoteAdmin(t *testing.T) {
	s := newServer(t, func(c *config.Config) { c.AdminLocalOnly = false })
	if w := s.do(req{path: "/api/admin/state", remote: "192.168.1.50:1234"}); w.Code != http.StatusForbidden {
		t.Fatalf("got %d", w.Code)
	}
}

func TestLayoutCRUD(t *testing.T) {
	s := newServer(t, nil)
	w := s.do(req{method: "POST", path: "/api/admin/layouts", body: `{"name":"My Game","controls":[{"id":"a","type":"button","binding":"a","x":0.5,"y":0.5,"w":0.3,"h":0.3}]}`})
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"id":"my-game"`) {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w := s.do(req{method: "PUT", path: "/api/admin/layouts/full", body: `{"name":"x"}`}); w.Code != http.StatusForbidden {
		t.Fatalf("edit builtin: %d", w.Code)
	}
	if w := s.do(req{method: "PATCH", path: "/api/admin/settings", body: `{"activeLayout":"my-game"}`}); w.Code != http.StatusOK {
		t.Fatalf("activate: %d %s", w.Code, w.Body)
	}
	if w := s.do(req{method: "DELETE", path: "/api/admin/layouts/my-game"}); w.Code != http.StatusOK {
		t.Fatalf("delete: %d", w.Code)
	}
	if got := s.opt.Settings.Get().ActiveLayout; got != layout.DefaultID {
		t.Fatalf("active layout after delete = %q", got)
	}
}

func TestPinnedSettings(t *testing.T) {
	s := newServer(t, func(c *config.Config) { c.PIN = "9999" })
	if w := s.do(req{method: "PATCH", path: "/api/admin/settings", body: `{"pin":"1111"}`}); w.Code != http.StatusBadRequest {
		t.Fatalf("pinned PIN changed: %d", w.Code)
	}
}

func TestStatic(t *testing.T) {
	s := newServer(t, nil)
	for path, want := range map[string]string{"/": "pad", "/admin": "admin", "/admin/x": "admin", "/assets/app.js": "js"} {
		w := s.do(req{path: path})
		if w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("%s: %d %q", path, w.Code, w.Body)
		}
	}
	if w := s.do(req{path: "/nope"}); w.Code != http.StatusNotFound {
		t.Errorf("missing file: %d", w.Code)
	}
	if w := s.do(req{path: "/assets/app.js"}); !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Error("assets not cached immutably")
	}
}

func TestJoinURL(t *testing.T) {
	s := newServer(t, func(c *config.Config) { c.PublicURL = "http://game.local:8080" })
	if got := s.JoinURLWithPIN(); !strings.HasPrefix(got, "http://game.local:8080/?pin=") {
		t.Fatalf("join URL = %q", got)
	}
}
