package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/gamepad"
	"github.com/0mlml/kaketus/internal/hub"
	"github.com/0mlml/kaketus/internal/layout"
	"github.com/0mlml/kaketus/internal/netutil"
)

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         s.opt.Version,
		"driver":          s.opt.DriverName,
		"driverError":     s.opt.DriverError,
		"settings":        s.opt.Settings.Get(),
		"pinned":          s.opt.Settings.Pinned(),
		"maxPlayersLimit": config.MaxPlayersLimit,
		"joinUrl":         s.JoinURL(),
		"joinUrlWithPin":  s.JoinURLWithPIN(),
		"candidates":      s.candidateURLs(),
		"secure":          s.opt.Config.TLS(),
		"profiles":        gamepad.ProfileList(),
		"bindings": map[string][]string{
			"button": layout.ButtonBindings(),
			"stick":  layout.StickBindings(),
		},
		"players": s.opt.Hub.Players(),
		"layouts": s.opt.Layouts.List(),
	})
}

// candidateURLs lists join URLs for every LAN address, for the admin to pick
// from when auto-detection picks the wrong network.
func (s *Server) candidateURLs() []map[string]string {
	var out []map[string]string
	for _, c := range netutil.LANCandidates() {
		u := s.scheme() + "://" + c.IP + ":" + s.listenPort()
		out = append(out, map[string]string{"interface": c.Interface, "url": u})
	}
	return out
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ActiveLayout *string `json:"activeLayout"`
		JoinLocked   *bool   `json:"joinLocked"`
		MaxPlayers   *int    `json:"maxPlayers"`
		PIN          *string `json:"pin"`
		JoinURL      *string `json:"joinUrl"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	st, err := s.opt.Settings.Update(func(st *config.Settings) error {
		if body.ActiveLayout != nil {
			if !s.opt.Layouts.Exists(*body.ActiveLayout) {
				return layout.ErrNotFound
			}
			st.ActiveLayout = *body.ActiveLayout
		}
		if body.JoinLocked != nil {
			st.JoinLocked = *body.JoinLocked
		}
		if body.MaxPlayers != nil {
			st.MaxPlayers = *body.MaxPlayers
		}
		if body.PIN != nil {
			st.PIN = strings.TrimSpace(*body.PIN)
		}
		if body.JoinURL != nil {
			u := strings.TrimRight(strings.TrimSpace(*body.JoinURL), "/")
			if u != "" {
				pu, err := url.Parse(u)
				if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
					return errors.New("join URL must look like http://192.168.1.10:8080")
				}
			}
			st.JoinURL = u
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleRotatePIN(w http.ResponseWriter, r *http.Request) {
	st, err := s.opt.Settings.Update(func(st *config.Settings) error {
		st.PIN = config.RandomPIN()
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	if size < 128 || size > 2048 {
		size = 512
	}
	png, err := qrcode.Encode(s.JoinURLWithPIN(), qrcode.Medium, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

// ---- layouts ----

func (s *Server) handleListLayouts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.opt.Layouts.List())
}

func (s *Server) handleGetLayout(w http.ResponseWriter, r *http.Request) {
	l, ok := s.opt.Layouts.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, layout.ErrNotFound.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleCreateLayout(w http.ResponseWriter, r *http.Request) {
	var l layout.Layout
	if !readJSON(w, r, &l) {
		return
	}
	if l.ID == "" {
		l.ID = s.opt.Layouts.NewID(l.Name)
	} else if s.opt.Layouts.Exists(l.ID) {
		writeErr(w, http.StatusConflict, "a layout with this id already exists")
		return
	}
	s.saveLayout(w, &l, http.StatusCreated)
}

func (s *Server) handlePutLayout(w http.ResponseWriter, r *http.Request) {
	var l layout.Layout
	if !readJSON(w, r, &l) {
		return
	}
	l.ID = r.PathValue("id")
	s.saveLayout(w, &l, http.StatusOK)
}

func (s *Server) saveLayout(w http.ResponseWriter, l *layout.Layout, status int) {
	saved, err := s.opt.Layouts.Save(l)
	switch {
	case errors.Is(err, layout.ErrBuiltin):
		writeErr(w, http.StatusForbidden, err.Error())
	case err != nil:
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeJSON(w, status, saved)
	}
}

func (s *Server) handleDeleteLayout(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.opt.Layouts.Delete(id)
	switch {
	case errors.Is(err, layout.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, layout.ErrBuiltin):
		writeErr(w, http.StatusForbidden, err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.opt.Settings.Get().ActiveLayout == id {
		_, _ = s.opt.Settings.Update(func(st *config.Settings) error {
			st.ActiveLayout = layout.DefaultID
			return nil
		})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- players ----

func (s *Server) handlePlayers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.opt.Hub.Players())
}

func (s *Server) handlePatchPlayer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name   *string `json:"name"`
		Layout *string `json:"layout"`
		Slot   *int    `json:"slot"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	var err error
	if body.Name != nil && err == nil {
		err = s.opt.Hub.Rename(id, *body.Name)
	}
	if body.Layout != nil && err == nil {
		err = s.opt.Hub.SetLayout(id, *body.Layout)
	}
	if body.Slot != nil && err == nil {
		err = s.opt.Hub.SetSlot(id, *body.Slot)
	}
	if !s.playerResult(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, s.opt.Hub.Players())
}

func (s *Server) playerResult(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, hub.ErrNoPlayer), errors.Is(err, layout.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
		return false
	case err != nil:
		writeErr(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func (s *Server) handleKick(w http.ResponseWriter, r *http.Request) {
	if s.playerResult(w, s.opt.Hub.Kick(r.PathValue("id"))) {
		writeJSON(w, http.StatusOK, s.opt.Hub.Players())
	}
}

func (s *Server) handleKickAll(w http.ResponseWriter, r *http.Request) {
	s.opt.Hub.KickAll()
	writeJSON(w, http.StatusOK, s.opt.Hub.Players())
}

func (s *Server) handleReorder(w http.ResponseWriter, r *http.Request) {
	s.opt.Hub.Reorder()
	writeJSON(w, http.StatusOK, s.opt.Hub.Players())
}

// handleEvents streams the player list (including live input state) to the
// admin page whenever it changes, at most ~15 times a second.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	ctx := c.CloseRead(r.Context())
	t := time.NewTicker(66 * time.Millisecond)
	defer t.Stop()
	var last []byte
	keepalive := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		b, _ := json.Marshal(map[string]any{"type": "players", "players": s.opt.Hub.Players()})
		if bytes.Equal(b, last) && time.Since(keepalive) < 10*time.Second {
			continue
		}
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.Write(wctx, websocket.MessageText, b)
		cancel()
		if err != nil {
			return
		}
		last, keepalive = b, time.Now()
	}
}
