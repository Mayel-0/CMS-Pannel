// Package ui embarque l'interface React construite par `npm run build` (web/).
package ui

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed all:static
var assets embed.FS

const (
	// Les fichiers de assets/ ont un nom haché par Vite : un nouveau build change le nom.
	assetsCache = "public, max-age=31536000, immutable"
	minGzipSize = 1 << 10 // en dessous, la compression ne fait rien gagner
)

// compressible : texte seulement (les images sont déjà compressées).
var compressible = map[string]bool{".js": true, ".css": true, ".html": true, ".svg": true, ".json": true}

// Handler sert l'interface ; les chemins inconnus renvoient index.html.
// Les fichiers texte sont compressés une seule fois, au démarrage.
func Handler() (http.Handler, error) {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	sub, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	gz, err := precompress(sub)
	if err != nil {
		return nil, err
	}
	files := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" || !exists(sub, name) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, sub, "index.html")
			return
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", assetsCache)
		}
		if data, ok := gz[name]; ok {
			w.Header().Add("Vary", "Accept-Encoding")
			if acceptsGzip(r) && r.Header.Get("Range") == "" {
				w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
				w.Header().Set("Content-Encoding", "gzip")
				w.Write(data)
				return
			}
		}
		files.ServeHTTP(w, r)
	}), nil
}

func exists(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		enc, q, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.TrimSpace(enc) == "gzip" && strings.TrimSpace(q) != "q=0" {
			return true
		}
	}
	return false
}

// precompress renvoie la version gzip des fichiers texte du build (chemin relatif -> octets).
func precompress(fsys fs.FS) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !compressible[path.Ext(name)] || name == "index.html" {
			return err
		}
		raw, err := fs.ReadFile(fsys, name)
		if err != nil || len(raw) < minGzipSize {
			return err
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if _, err := zw.Write(raw); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		out[name] = buf.Bytes()
		return nil
	})
	return out, err
}
