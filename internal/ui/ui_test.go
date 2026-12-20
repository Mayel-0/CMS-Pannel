package ui

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesIndexForUnknownPath(t *testing.T) {
	h, err := Handler()
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/une-page", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="root"`) {
		t.Fatalf("index.html attendu, obtenu %d", rec.Code)
	}
}

// firstAsset renvoie le chemin d'un fichier .js du build (nom haché par Vite).
func firstAsset(t *testing.T, ext string) string {
	t.Helper()
	entries, err := fs.ReadDir(assets, "static/assets")
	if err != nil {
		t.Skip("build absent : lancer npm run build dans web/")
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ext) {
			return "/assets/" + e.Name()
		}
	}
	t.Skipf("aucun fichier %s dans le build", ext)
	return ""
}

func get(t *testing.T, path, encoding string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := Handler()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if encoding != "" {
		req.Header.Set("Accept-Encoding", encoding)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// MAEL-450 : les fichiers hachés sont gardés un an par le navigateur et envoyés compressés.
func TestAssetsAreCachedAndCompressed(t *testing.T) {
	path := firstAsset(t, ".js")
	raw, _ := fs.ReadFile(assets, "static"+path)

	rec := get(t, path, "br, gzip")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("code %d, encodage %q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") || rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Errorf("type %q, vary %q", rec.Header().Get("Content-Type"), rec.Header().Get("Vary"))
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if !bytes.Equal(plain, raw) || rec.Body.Len() >= len(raw) {
		t.Fatalf("contenu décompressé différent ou pas plus léger")
	}

	if rec := get(t, path, ""); rec.Header().Get("Content-Encoding") != "" || rec.Body.Len() != len(raw) {
		t.Errorf("sans gzip accepté : encodage %q, %d octets", rec.Header().Get("Content-Encoding"), rec.Body.Len())
	}
}

func TestIndexIsNeverCachedLong(t *testing.T) {
	rec := get(t, "/", "gzip")
	if rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
}
