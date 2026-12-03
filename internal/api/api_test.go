package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const manifest = `{"schemaVersion":1,"pages":[
 {"id":"accueil","label":"Accueil","file":"accueil.json","schema":"schema/accueil.schema.json","url":"/"}]}`

const accueilSchema = `{"type":"object","additionalProperties":false,"required":["titre"],
 "properties":{"titre":{"type":"string","minLength":1,"maxLength":20},
 "photo":{"type":"string","x-widget":"image"}}}`

func setup(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	write := func(p, c string) {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("content/manifest.json", manifest)
	write("content/schema/accueil.schema.json", accueilSchema)
	write("content/accueil.json", `{"titre":"Bonjour"}`)
	write("content/secret.json", `{"x":1}`)
	st, err := store.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	h := New(func(*http.Request) (store.ContentStore, bool) { return st, true })
	return h, root
}

func do(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGetSiteReturnsManifest(t *testing.T) {
	h, _ := setup(t)
	rec := do(h, "GET", "/api/site", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"accueil"`) {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
}

func TestGetPageReturnsContentAndSchema(t *testing.T) {
	h, _ := setup(t)
	rec := do(h, "GET", "/api/pages/accueil", "")
	var out struct {
		Content map[string]any `json:"content"`
		Schema  map[string]any `json:"schema"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	if out.Content["titre"] != "Bonjour" || out.Schema["type"] != "object" {
		t.Fatalf("réponse inattendue : %s", rec.Body)
	}
}

func TestPageNotInManifestIs404(t *testing.T) {
	h, _ := setup(t)
	for _, id := range []string{"secret", "inconnue", "..%2F..%2Fx"} {
		if rec := do(h, "GET", "/api/pages/"+id, ""); rec.Code != 404 {
			t.Errorf("GET %s : code %d", id, rec.Code)
		}
		if rec := do(h, "PUT", "/api/pages/"+id, `{"titre":"a"}`); rec.Code != 404 {
			t.Errorf("PUT %s : code %d", id, rec.Code)
		}
	}
}

func TestPutValidWritesFile(t *testing.T) {
	h, root := setup(t)
	rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Nouveau","photo":"/uploads/a.jpg"}`)
	if rec.Code != 200 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	got, _ := os.ReadFile(filepath.Join(root, "content/accueil.json"))
	if !strings.Contains(string(got), "Nouveau") {
		t.Fatalf("fichier non écrit : %s", got)
	}
}

func TestPutInvalidIsRejectedWithoutWrite(t *testing.T) {
	cases := map[string]string{
		"type faux":     `{"titre":42}`,
		"champ requis":  `{}`,
		"champ inconnu": `{"titre":"a","intrus":1}`,
		"trop long":     `{"titre":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`,
		"json cassé":    `{"titre":`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			h, root := setup(t)
			rec := do(h, "PUT", "/api/pages/accueil", body)
			if rec.Code != 422 && rec.Code != 400 {
				t.Fatalf("code %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "message") {
				t.Fatalf("pas de message : %s", rec.Body)
			}
			got, _ := os.ReadFile(filepath.Join(root, "content/accueil.json"))
			if string(got) != `{"titre":"Bonjour"}` {
				t.Fatalf("fichier modifié : %s", got)
			}
		})
	}
}

func TestNoSiteForRequestIs401(t *testing.T) {
	h := New(func(*http.Request) (store.ContentStore, bool) { return nil, false })
	if rec := do(h, "GET", "/api/site", ""); rec.Code != 401 {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestPutBodyTooLargeIsRejected(t *testing.T) {
	h, _ := setup(t)
	big := `{"titre":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	if rec := do(h, "PUT", "/api/pages/accueil", big); rec.Code != 413 {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestBrokenSiteFilesGive500WithoutTechnicalDetail(t *testing.T) {
	cases := map[string]string{
		"manifeste cassé": "content/manifest.json",
		"schéma cassé":    "content/schema/accueil.schema.json",
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			h, root := setup(t)
			if err := os.WriteFile(filepath.Join(root, file), []byte("{pas du json"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct{ method, target, body string }{
				{"GET", "/api/site", ""},
				{"GET", "/api/pages/accueil", ""},
				{"PUT", "/api/pages/accueil", `{"titre":"a"}`},
			} {
				rec := do(h, tc.method, tc.target, tc.body)
				if file == "content/schema/accueil.schema.json" && tc.target == "/api/site" {
					continue // /api/site ne lit pas les schémas
				}
				if rec.Code != 500 || strings.Contains(rec.Body.String(), "json") {
					t.Errorf("%s %s : code %d, corps %s", tc.method, tc.target, rec.Code, rec.Body)
				}
			}
		})
	}
}
