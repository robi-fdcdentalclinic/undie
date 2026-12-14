//go:build embed_ui

package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/ngamux/ngamux"
)

//go:embed all:dist
var distFS embed.FS

// RegisterSPA mounts the embedded Vue 3 SPA with client-side history fallback.
func RegisterSPA(mux *ngamux.HttpServeMux) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return
	}
	fileServer := http.FileServer(http.FS(sub))

	handler := func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if strings.HasPrefix(p, "api/") || p == "api" || strings.HasPrefix(p, "health") || p == "metrics" {
			http.NotFound(w, r)
			return
		}
		if p != "" {
			if info, statErr := fs.Stat(sub, p); statErr == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		raw, readErr := fs.ReadFile(sub, "index.html")
		if readErr != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(raw)
	}

	mux.Get("/{path...}", handler)
}
