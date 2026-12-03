// Package ui embarque l'interface React construite par `npm run build` (web/).
package ui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:static
var assets embed.FS

// Handler sert l'interface ; les chemins inconnus renvoient index.html.
func Handler() (http.Handler, error) {
	sub, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	files := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if f, err := sub.Open(r.URL.Path[1:]); err == nil {
				f.Close()
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, sub, "index.html")
	}), nil
}
