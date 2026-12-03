package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const pilotDir = "../../examples/pilot-site"

type ctxKey struct{}

// isolationEnv : deux sites réels (le pilote copié deux fois), un compte par site.
type isolationEnv struct {
	handler http.Handler
	dirs    map[string]string
}

// newIsolationEnv reproduit le contrat de cmd/panel : le site vient de la session
// (ici le contexte posé par le test), puis du registre sites.yaml, jamais de la requête.
func newIsolationEnv(t *testing.T) isolationEnv {
	t.Helper()
	dirs := map[string]string{"alpha": t.TempDir(), "beta": t.TempDir()}
	var yaml strings.Builder
	yaml.WriteString("sites:\n")
	for id, dir := range dirs {
		copyTree(t, pilotDir, dir)
		yaml.WriteString("  - id: " + id + "\n    dir: " + dir + "\n    domain: " + id + ".test\n")
	}
	// Contenu distinct pour repérer toute fuite d'un site vers l'autre.
	writeFile(t, filepath.Join(dirs["alpha"], "content/accueil.json"), `{"titre":"SITE-ALPHA"}`)
	writeFile(t, filepath.Join(dirs["beta"], "content/accueil.json"), `{"titre":"SITE-BETA"}`)
	writeFile(t, filepath.Join(dirs["beta"], "content/secret.json"), `{"x":"SECRET-BETA"}`)

	cfg := filepath.Join(t.TempDir(), "sites.yaml")
	writeFile(t, cfg, yaml.String())
	reg, err := config.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(r *http.Request) (store.ContentStore, bool) {
		id, ok := r.Context().Value(ctxKey{}).(string)
		if !ok {
			return nil, false
		}
		site, ok := reg.Lookup(id)
		if !ok {
			return nil, false
		}
		st, err := store.NewLocal(site.Dir)
		return st, err == nil
	}
	return isolationEnv{handler: New(resolve), dirs: dirs}
}

// as exécute une requête au nom du compte lié à `siteID` ("" = non connecté).
func (e isolationEnv) as(siteID, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if siteID != "" {
		req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, siteID))
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestEachAccountSeesOnlyItsOwnSite(t *testing.T) {
	env := newIsolationEnv(t)
	for site, want := range map[string]string{"alpha": "SITE-ALPHA", "beta": "SITE-BETA"} {
		rec := env.as(site, "GET", "/api/pages/accueil", "", nil)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%s : code %d, corps %s", site, rec.Code, rec.Body)
		}
		other := "SITE-BETA"
		if site == "beta" {
			other = "SITE-ALPHA"
		}
		if strings.Contains(rec.Body.String(), other) {
			t.Fatalf("%s voit le contenu de l'autre site", site)
		}
	}
}

func TestSiteIdentifierInRequestIsIgnored(t *testing.T) {
	env := newIsolationEnv(t)
	tampered := map[string]string{"X-Site": "beta", "X-Site-Id": "beta", "Host": "beta.test"}
	for _, target := range []string{
		"/api/pages/accueil",
		"/api/pages/accueil?site=beta",
		"/api/pages/accueil?site_id=beta&siteId=beta",
	} {
		rec := env.as("alpha", "GET", target, "", tampered)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SITE-ALPHA") || strings.Contains(rec.Body.String(), "SITE-BETA") {
			t.Fatalf("%s : code %d, corps %s", target, rec.Code, rec.Body)
		}
	}
}

func TestWriteGoesToOwnSiteOnly(t *testing.T) {
	env := newIsolationEnv(t)
	rec := env.as("alpha", "PUT", "/api/pages/accueil?site=beta", `{"titre":"MODIFIE"}`, map[string]string{"X-Site": "beta"})
	if rec.Code != 200 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	if got := readFile(t, filepath.Join(env.dirs["alpha"], "content/accueil.json")); !strings.Contains(got, "MODIFIE") {
		t.Fatalf("alpha n'a pas été modifié : %s", got)
	}
	if got := readFile(t, filepath.Join(env.dirs["beta"], "content/accueil.json")); got != `{"titre":"SITE-BETA"}` {
		t.Fatalf("beta a été modifié : %s", got)
	}
}

func TestPageOfAnotherSiteIsNotReachable(t *testing.T) {
	env := newIsolationEnv(t)
	// "secret" existe sur beta, mais n'est listé dans aucun manifeste : 404 pour tous.
	for _, site := range []string{"alpha", "beta"} {
		if rec := env.as(site, "GET", "/api/pages/secret", "", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s : page non listée, code %d", site, rec.Code)
		}
	}
	for _, id := range []string{"..%2Fbeta%2Fcontent%2Faccueil", "..%2F..%2Fsecret", "%2Fetc%2Fpasswd", "accueil%00"} {
		rec := env.as("alpha", "GET", "/api/pages/"+id, "", nil)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "BETA") {
			t.Fatalf("%s : code %d, corps %s", id, rec.Code, rec.Body)
		}
		rec = env.as("alpha", "PUT", "/api/pages/"+id, `{"titre":"x"}`, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("PUT %s : code %d", id, rec.Code)
		}
	}
}

func TestUnknownOrMissingAccountIsRejected(t *testing.T) {
	env := newIsolationEnv(t)
	for _, site := range []string{"", "gamma", "../beta", "ALPHA", "alpha "} {
		for _, call := range [][2]string{{"GET", "/api/site"}, {"GET", "/api/pages/accueil"}, {"PUT", "/api/pages/accueil"}, {"GET", "/api/history"}} {
			rec := env.as(site, call[0], call[1], `{"titre":"x"}`, map[string]string{"X-Site": "alpha"})
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("site %q %s %s : code %d", site, call[0], call[1], rec.Code)
			}
		}
	}
	if got := readFile(t, filepath.Join(env.dirs["alpha"], "content/accueil.json")); got != `{"titre":"SITE-ALPHA"}` {
		t.Fatalf("contenu modifié sans compte valide : %s", got)
	}
}

func TestUploadsAreIsolatedBetweenSites(t *testing.T) {
	env := newIsolationEnv(t)
	name := strings.Repeat("a", 32) + ".jpg"
	writeFile(t, filepath.Join(env.dirs["beta"], "uploads", name), "IMAGE-BETA")
	if rec := env.as("alpha", "GET", "/api/uploads/"+name, "", nil); rec.Code == 200 || strings.Contains(rec.Body.String(), "IMAGE-BETA") {
		t.Fatalf("alpha lit l'image de beta : code %d", rec.Code)
	}
	if rec := env.as("alpha", "GET", "/api/uploads/..%2F..%2F"+filepath.Base(env.dirs["beta"])+"%2Fuploads%2F"+name, "", nil); rec.Code == 200 {
		t.Fatalf("traversée vers beta : code %d", rec.Code)
	}
}

func TestPilotSiteIsConsistent(t *testing.T) {
	env := newIsolationEnv(t)
	rec := env.as("alpha", "GET", "/api/site", "", nil)
	if rec.Code != 200 {
		t.Fatalf("code %d, corps %s", rec.Code, rec.Body)
	}
	for _, id := range []string{"accueil", "services", "contact"} {
		if !strings.Contains(rec.Body.String(), `"`+id+`"`) {
			t.Fatalf("page %s absente du manifeste", id)
		}
		// Le contenu fourni doit passer sa propre validation (PUT du fichier tel quel).
		body := readFile(t, filepath.Join(pilotDir, "content", id+".json"))
		if put := env.as("alpha", "PUT", "/api/pages/"+id, body, nil); put.Code != 200 {
			t.Fatalf("PUT %s : code %d, corps %s", id, put.Code, put.Body)
		}
	}
}

func TestPilotNginxRevalidatesIndexAndContent(t *testing.T) {
	conf := readFile(t, filepath.Join(pilotDir, "nginx-site.conf.example"))
	for _, loc := range []string{"location = /index.html {", "location /content/ {"} {
		i := strings.Index(conf, loc)
		if i < 0 {
			t.Fatalf("bloc %q absent", loc)
		}
		block := conf[i : i+strings.Index(conf[i:], "}")]
		if !strings.Contains(block, `Cache-Control "no-cache"`) {
			t.Fatalf("%s sans revérification : %s", loc, block)
		}
	}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if strings.HasSuffix(p, ".conf.example") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
