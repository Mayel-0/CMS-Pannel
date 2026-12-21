package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/history"
	"github.com/Mayel-0/CMS-Pannel/internal/publish"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const manifest = `{"schemaVersion":1,"pages":[
 {"id":"accueil","label":"Accueil","file":"accueil.json","schema":"schema/accueil.schema.json","url":"/"},
 {"id":"produits","label":"Produits","file":"accueil.json","schema":"schema/accueil.schema.json","catalogue":true}]}`

const accueilSchema = `{"type":"object","additionalProperties":false,"required":["titre"],
 "properties":{"titre":{"type":"string","minLength":1,"maxLength":20},
 "photo":{"type":"string","x-widget":"image"}}}`

func setup(t *testing.T, opts ...Option) (http.Handler, string) {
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
	h := New(func(*http.Request) (store.ContentStore, bool) { return st, true }, opts...)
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

func TestGetSiteAddsNameAndContactFromPanelConfig(t *testing.T) {
	_, root := setup(t)
	st, err := store.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	h := New(func(*http.Request) (store.ContentStore, bool) { return st, true },
		WithSiteInfo(func(*http.Request) SiteInfo { return SiteInfo{Name: "Croustill' Pizza", Contact: "m@example.fr"} }))
	var got struct {
		Name, Contact string
		Pages         []page
	}
	rec := do(h, "GET", "/api/site", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "Croustill' Pizza" || got.Contact != "m@example.fr" || len(got.Pages) != 2 {
		t.Errorf("réponse %s", rec.Body)
	}
}

func TestGetSiteWithoutInfoOmitsNameAndContact(t *testing.T) {
	h, _ := setup(t)
	body := do(h, "GET", "/api/site", "").Body.String()
	if strings.Contains(body, "name") || strings.Contains(body, "contact") {
		t.Errorf("corps %s", body)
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

// --- Publication et alerte (MAEL-352) ---

type fakeEnv struct {
	pages  []publish.Page
	err    error
	alerts []string
}

func (f *fakeEnv) option() Option {
	return WithPublishing(
		func(_ *http.Request, pages []publish.Page) (publish.Result, error) {
			f.pages = pages
			return publish.Result{Branch: "client/x", Merged: f.err == nil}, f.err
		},
		func(_ *http.Request, pageID, cause string) { f.alerts = append(f.alerts, pageID+"|"+cause) },
	)
}

func setupPublishing(t *testing.T, f *fakeEnv) (http.Handler, string) {
	t.Helper()
	h, root := setup(t)
	_ = h
	st, _ := store.NewLocal(root)
	return New(func(*http.Request) (store.ContentStore, bool) { return st, true }, f.option()), root
}

func TestPutPublishesPageAndReferencedUpload(t *testing.T) {
	f := &fakeEnv{}
	h, root := setupPublishing(t, f)
	name := strings.Repeat("a", 32) + ".jpg"
	if err := os.MkdirAll(filepath.Join(root, "uploads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "uploads", name), []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Nouveau","photo":"uploads/`+name+`"}`)
	if rec.Code != 200 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	if len(f.pages) != 1 || f.pages[0].ID != "accueil" || len(f.pages[0].Files) != 2 {
		t.Fatalf("pages publiées inattendues : %+v", f.pages)
	}
	if f.pages[0].Files[0].Path != "content/accueil.json" || f.pages[0].Files[1].Path != "uploads/"+name {
		t.Fatalf("chemins : %+v", f.pages[0].Files)
	}
	got, _ := os.ReadFile(filepath.Join(root, "content/accueil.json"))
	if !strings.Contains(string(got), "Nouveau") {
		t.Fatalf("copie servie non mise à jour : %s", got)
	}
	if len(f.alerts) != 0 {
		t.Fatalf("alerte inattendue : %v", f.alerts)
	}
}

func TestPutGuardrailRefusalAlertsAndKeepsServedCopy(t *testing.T) {
	f := &fakeEnv{err: &publish.GuardrailError{Branch: "client/x", Reasons: []string{"content/a.json : JSON invalide"}}}
	h, root := setupPublishing(t, f)
	rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Nouveau"}`)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "transmise à Maël") {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	if len(f.alerts) != 1 || !strings.Contains(f.alerts[0], "JSON invalide") {
		t.Fatalf("alertes : %v", f.alerts)
	}
	got, _ := os.ReadFile(filepath.Join(root, "content/accueil.json"))
	if string(got) != `{"titre":"Bonjour"}` {
		t.Fatalf("copie servie modifiée : %s", got)
	}
}

func TestPutServerErrorAlertsWithoutTechnicalDetail(t *testing.T) {
	f := &fakeEnv{err: errors.New("git push: token ghp_SECRET refused")}
	h, _ := setupPublishing(t, f)
	rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Nouveau"}`)
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "ghp_") || !strings.Contains(rec.Body.String(), "transmise à Maël") {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	if len(f.alerts) != 1 {
		t.Fatalf("alertes : %v", f.alerts)
	}
}

func TestPutNothingToPublishIs200WithoutAlert(t *testing.T) {
	f := &fakeEnv{err: publish.ErrNothingToPublish}
	h, _ := setupPublishing(t, f)
	rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Bonjour"}`)
	if rec.Code != 200 || len(f.alerts) != 0 {
		t.Fatalf("code %d, alertes %v", rec.Code, f.alerts)
	}
}

func TestHistoryReturnsEntriesOfConnectedSite(t *testing.T) {
	_, root := setup(t)
	st, _ := store.NewLocal(root)
	h := New(
		func(*http.Request) (store.ContentStore, bool) { return st, true },
		WithHistory(func(*http.Request) ([]history.Entry, error) {
			return []history.Entry{{Page: "accueil", By: "client@site.fr"}}, nil
		}),
	)
	rec := do(h, "GET", "/api/history", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"page":"accueil"`) || !strings.Contains(rec.Body.String(), `"by":"client@site.fr"`) {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
}

func TestHistoryRequiresLogin(t *testing.T) {
	h := New(func(*http.Request) (store.ContentStore, bool) { return nil, false })
	if rec := do(h, "GET", "/api/history", ""); rec.Code != 401 {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestHistoryErrorLeaksNoDetail(t *testing.T) {
	_, root := setup(t)
	st, _ := store.NewLocal(root)
	h := New(
		func(*http.Request) (store.ContentStore, bool) { return st, true },
		WithHistory(func(*http.Request) ([]history.Entry, error) { return nil, errors.New("/srv/secret/chemin") }),
	)
	rec := do(h, "GET", "/api/history", "")
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
}

func TestNoRollbackRouteIsExposed(t *testing.T) {
	h, _ := setup(t)
	for _, target := range []string{"/api/history/abc", "/api/restore", "/api/rollback", "/api/history/restore"} {
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if rec := do(h, method, target, "{}"); rec.Code != 404 && rec.Code != 405 {
				t.Errorf("%s %s : code %d", method, target, rec.Code)
			}
		}
	}
}

func TestGetSiteKeepsCatalogueFlag(t *testing.T) {
	h, _ := setup(t)
	var got struct {
		Pages []struct {
			ID        string `json:"id"`
			Catalogue bool   `json:"catalogue"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(do(h, "GET", "/api/site", "").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 2 || got.Pages[0].Catalogue || !got.Pages[1].Catalogue {
		t.Fatalf("pages = %+v", got.Pages)
	}
}

func TestAfterSaveRunsOnlyWhenThePageIsSaved(t *testing.T) {
	var calls []string
	h, _ := setup(t, WithAfterSave(func(_ *http.Request, id string) { calls = append(calls, id) }))
	if rec := do(h, "PUT", "/api/pages/accueil", `{"titre":42}`); rec.Code != 422 {
		t.Fatalf("code %d", rec.Code)
	}
	if len(calls) != 0 {
		t.Fatalf("appelée sur un refus : %v", calls)
	}
	if rec := do(h, "PUT", "/api/pages/accueil", `{"titre":"Nouveau"}`); rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
	if len(calls) != 1 || calls[0] != "accueil" {
		t.Fatalf("appels = %v", calls)
	}
}
