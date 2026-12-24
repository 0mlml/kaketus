package httpapi

import (
	"io/fs"
	"net/http"
	"strings"
)

const notBuilt = `<!doctype html><meta charset="utf-8"><title>kaketus</title>
<body style="font-family:sans-serif;max-width:40em;margin:3em auto">
<h1>Web app not built</h1>
<p>This binary was compiled without the web front end. Build it with
<code>make</code> (which runs <code>bun run build</code> in <code>web/</code> before <code>go build</code>).</p>`

// static serves the built web apps: / is the phone controller and /admin the
// admin page. Hashed assets are cached forever; HTML never.
func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.opt.Static)
	page := func(w http.ResponseWriter, r *http.Request, name string) {
		b, err := fs.ReadFile(s.opt.Static, name)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(notBuilt))
			return
		}
		_, _ = w.Write(b)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		p := r.URL.Path
		switch {
		case p == "/" || p == "/index.html":
			page(w, r, "index.html")
		case p == "/admin" || strings.HasPrefix(p, "/admin/"):
			page(w, r, "admin.html")
		case strings.HasPrefix(p, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
		case p == "/sw.js":
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		default:
			if _, err := fs.Stat(s.opt.Static, strings.TrimPrefix(p, "/")); err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			files.ServeHTTP(w, r)
		}
	})
}
