package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/github/faux"
)

// Tests de bout en bout du studio : vrai panel assemblé, vraies clés, vrais codes, faux GitHub.

const jetonTest = "ghp_jeton_de_test_0123456789"

type boite struct {
	mu   sync.Mutex
	msgs map[string][]string
}

func (b *boite) Send(to, _, body string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.msgs[to] = append(b.msgs[to], body)
	return nil
}

func (b *boite) dernier(to string) string {
	for range 400 { // l'email d'inscription part à part
		b.mu.Lock()
		l := b.msgs[to]
		b.mu.Unlock()
		if len(l) > 0 {
			return l[len(l)-1]
		}
		time.Sleep(5 * time.Millisecond)
	}
	return ""
}

func (b *boite) nombre(to string) int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.msgs[to]) }

type banc struct {
	t     *testing.T
	app   *app
	boite *boite
	gh    *faux.GitHub
	data  string
	suivi string // dossier du site de sites.yaml
	// gardien : dossier du gardien d'essai ; decalage : heure avancée, en nanosecondes.
	gardien  string
	decalage *atomic.Int64
}

func (b *banc) avancer(d time.Duration) { b.decalage.Add(int64(d)) }

func nouveauBanc(t *testing.T, local bool) *banc {
	t.Helper()
	return nouveauBancAvec(t, appConfig{local: local})
}

// nouveauBancAvec : le même, avec l'adresse publique, le gardien ou le verrou demandés.
func nouveauBancAvec(t *testing.T, c appConfig) *banc {
	t.Helper()
	gh := faux.New(jetonTest, "testeur/vide")
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)
	data, suivi := t.TempDir(), t.TempDir()
	ecrire(t, suivi, "content/manifest.json", `{"schemaVersion":1,"pages":[{"id":"accueil","label":"Accueil","file":"accueil.json","schema":"schema/a.json"}]}`)
	ecrire(t, suivi, "content/accueil.json", `{"titre":"VRAI CLIENT"}`)
	ecrire(t, suivi, "content/schema/a.json", `{"type":"object","properties":{"titre":{"type":"string"}}}`)
	cfg := filepath.Join(t.TempDir(), "sites.yaml")
	if err := os.WriteFile(cfg, []byte("sites:\n  - id: vrai-client\n    dir: "+suivi+"\n    domain: client.test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := config.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b := &boite{msgs: map[string][]string{}}
	c.reg, c.db, c.data, c.mailer, c.signup, c.githubAPI, c.sansVeille = reg, filepath.Join(data, "accounts.db"), data, b, true, srv.URL, true
	decalage := &atomic.Int64{}
	c.now = func() time.Time { return time.Now().UTC().Add(time.Duration(decalage.Load())) }
	a, err := newApp(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	return &banc{t: t, app: a, boite: b, gh: gh, data: data, suivi: suivi, decalage: decalage}
}

func ecrire(t *testing.T, root, p, data string) {
	t.Helper()
	full := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

type client struct {
	b            *banc
	email        string
	cookie, csrf string
	cle          ed25519.PrivateKey
}

func (c *client) brut(method, path, ctype string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", ctype)
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.b.app.handler.ServeHTTP(rec, req)
	return rec
}

func (c *client) appel(method, path string, in any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(in)
	return c.brut(method, path, "application/json", bytes.NewReader(raw))
}

func (c *client) ok(method, path string, in any) map[string]any {
	c.b.t.Helper()
	rec := c.appel(method, path, in)
	if rec.Code >= 300 {
		c.b.t.Fatalf("%s %s : %d %s", method, path, rec.Code, rec.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (c *client) refuse(code int, method, path string, in any) string {
	c.b.t.Helper()
	rec := c.appel(method, path, in)
	if rec.Code != code {
		c.b.t.Fatalf("%s %s : %d au lieu de %d : %s", method, path, rec.Code, code, rec.Body)
	}
	return rec.Body.String()
}

// activer crée la clé avec le code d'activation, puis passe les deux étapes de connexion.
func (b *banc) activer(email, code string) *client {
	b.t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(pub)
	c := &client{b: b, email: email, cle: priv}
	c.ok("POST", "/api/enrol", map[string]string{"email": email, "token": code, "publicKey": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))})
	c.connecter()
	return c
}

// connecter passe les deux étapes de connexion et garde la session.
func (c *client) connecter() {
	b, email, priv := c.b, c.email, c.cle
	b.t.Helper()
	c.cookie = ""
	nonce := c.ok("POST", "/api/login/challenge", map[string]string{"email": email})["nonce"].(string)
	sig := ed25519.Sign(priv, accounts.SignedMessage(nonce))
	pending := c.ok("POST", "/api/login", map[string]string{"email": email, "nonce": nonce, "signature": base64.StdEncoding.EncodeToString(sig)})["pending"]
	six := b.six(email)
	rec := c.appel("POST", "/api/login/verify", map[string]any{"pending": pending, "code": six})
	if rec.Code != 200 {
		b.t.Fatalf("code refusé : %s", rec.Body)
	}
	var s map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	c.csrf, c.cookie = s["csrf"], strings.SplitN(rec.Header().Get("Set-Cookie"), ";", 2)[0]
}

func (b *banc) six(email string) string {
	b.t.Helper()
	m := regexp.MustCompile(`: (\d{6})`).FindStringSubmatch(b.boite.dernier(email))
	if m == nil {
		b.t.Fatalf("pas de code pour %s", email)
	}
	return m[1]
}

var motifCode = regexp.MustCompile(`activation : (\S+)`)

func (b *banc) inscrire(email string) *client {
	b.t.Helper()
	(&client{b: b}).ok("POST", "/api/enrol/demande", map[string]string{"email": email})
	m := motifCode.FindStringSubmatch(b.boite.dernier(email))
	if m == nil {
		b.t.Fatalf("pas de code d'activation pour %s", email)
	}
	return b.activer(email, m[1])
}

func (b *banc) admin() *client {
	b.t.Helper()
	code, err := b.app.accts.CreateWithRole(b.t.Context(), "mael@test.fr", "", accounts.RoleAdmin)
	if err != nil {
		b.t.Fatal(err)
	}
	return b.activer("mael@test.fr", code)
}

func (c *client) site(nom string) string {
	c.b.t.Helper()
	return c.ok("POST", "/api/sites", map[string]any{"nom": nom, "mode": "fichiers", "theme": "mer",
		"pages": []map[string]string{{"nom": "Contact", "modele": "contact"}, {"nom": "Nos produits", "modele": "produits"}}})["id"].(string)
}

func contenu(titre string) map[string]any {
	return map[string]any{"titre": "", "description": "", "blocs": []any{map[string]any{"id": "b1", "type": "titre", "texte": titre, "niveau": "grand"}}}
}

// ——— Qui voit quoi ———

func TestIsolationEntreComptes(t *testing.T) {
	b := nouveauBanc(t, false)
	admin, alice, bob := b.admin(), b.inscrire("alice@test.fr"), b.inscrire("bob@test.fr")
	siteA := alice.site("Chez Alice")
	siteM := admin.site("Démo de Maël")

	code := admin.ok("POST", "/api/comptes", map[string]string{"email": "client@test.fr", "role": "client", "site": "vrai-client"})["code"].(string)
	cl := b.activer("client@test.fr", code)

	// Aucun créateur n'atteint le site d'un autre, ni un vrai site client, par aucune route.
	for _, cible := range []string{siteA, siteM, "vrai-client", "inconnu", "../sites/" + siteA} {
		for _, x := range [][2]string{{"GET", "/api/site?site="}, {"GET", "/api/pages/accueil?site="}, {"GET", "/api/history?site="}} {
			if rec := bob.appel(x[0], x[1]+cible, nil); rec.Code < 400 {
				t.Errorf("bob %s %s%s : %d", x[0], x[1], cible, rec.Code)
			}
		}
		if rec := bob.appel("PUT", "/api/pages/accueil?site="+cible, contenu("pirate")); rec.Code < 400 {
			t.Errorf("bob écrit dans %s", cible)
		}
		bob.refuse(404, "POST", "/api/pages?site="+cible, map[string]string{"nom": "x", "modele": "vide"})
		bob.refuse(404, "POST", "/api/apercu?site="+cible, map[string]any{"page": "accueil"})
	}
	for _, x := range [][2]string{{"PATCH", ""}, {"DELETE", ""}, {"GET", "/export"}, {"POST", "/github"}, {"DELETE", "/github"}, {"POST", "/recuperer"}} {
		for _, id := range []string{siteA, siteM, "vrai-client"} {
			bob.refuse(404, x[0], "/api/sites/"+id+x[1], map[string]string{})
		}
	}
	// Le client ne voit que son site, même en demandant un autre, et rien du studio.
	if got := cl.appel("GET", "/api/pages/accueil?site="+siteA, nil).Body.String(); !strings.Contains(got, "VRAI CLIENT") {
		t.Errorf("le client doit rester sur son site : %s", got)
	}
	cl.refuse(404, "POST", "/api/sites", map[string]string{"nom": "x", "mode": "fichiers"})
	cl.refuse(404, "POST", "/api/pages", map[string]string{"nom": "x", "modele": "vide"})
	cl.refuse(404, "PUT", "/api/github", map[string]string{"jeton": jetonTest})
	if moi := cl.ok("GET", "/api/moi", nil); moi["sites"] != nil || moi["role"] != "client" {
		t.Errorf("moi du client : %v", moi)
	}
	// Seul l'administrateur gère les comptes.
	for _, c := range []*client{bob, cl} {
		c.refuse(404, "GET", "/api/comptes", nil)
		c.refuse(404, "POST", "/api/comptes", map[string]string{"email": "z@test.fr", "role": "client", "site": siteA})
		c.refuse(404, "POST", "/api/comptes/code", map[string]string{"email": "mael@test.fr"})
		c.refuse(404, "POST", "/api/comptes/couper", map[string]string{"email": "mael@test.fr"})
		c.refuse(404, "POST", "/api/comptes/regler", map[string]string{"email": "bob@test.fr", "role": "admin"})
		c.refuse(404, "POST", "/api/comptes/supprimer", map[string]string{"email": "alice@test.fr"})
		c.refuse(404, "POST", "/api/comptes/deconnecter", map[string]string{"email": "alice@test.fr"})
		c.refuse(404, "PATCH", "/api/reglages", map[string]bool{"inscription": false})
	}
	// L'administrateur voit tout ; Alice ne voit que le sien.
	if n := len(admin.ok("GET", "/api/moi", nil)["sites"].([]any)); n != 3 {
		t.Errorf("l'administrateur voit %d sites", n)
	}
	if n := len(alice.ok("GET", "/api/moi", nil)["sites"].([]any)); n != 1 {
		t.Errorf("alice voit %d sites", n)
	}
	// Sans session, rien.
	anon := &client{b: b}
	for _, p := range []string{"/api/moi", "/api/site?site=" + siteA, "/api/comptes", "/api/github/depots", "/api/sites/" + siteA + "/export"} {
		anon.refuse(401, "GET", p, nil)
	}
	// Un rôle retiré agit tout de suite, sans attendre la fin de session.
	if err := b.app.accts.SetRole(t.Context(), "mael@test.fr", accounts.RoleCreateur); err != nil {
		t.Fatal(err)
	}
	admin.refuse(404, "GET", "/api/comptes", nil)
}

// Le site d'un vrai client (sites.yaml + dépôt Git) garde sa publication d'avant la v1.5, pour lui et pour l'administrateur.
func TestSiteSuiviGardeSaPublicationGit(t *testing.T) {
	b := nouveauBanc(t, false)
	repo := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v : %v %s", args, err, out)
		}
		return string(out)
	}
	if out, err := exec.Command("cp", "-r", filepath.Join(b.suivi, "content"), repo).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "début")
	cfg := filepath.Join(t.TempDir(), "sites.yaml")
	if err := os.WriteFile(cfg, []byte("sites:\n  - id: vrai-client\n    dir: "+b.suivi+"\n    domain: client.test\n    repo: "+repo+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := config.Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b.app.close()
	if b.app, err = newApp(appConfig{reg: reg, db: filepath.Join(b.data, "accounts.db"), data: b.data, mailer: b.boite, signup: true}); err != nil {
		t.Fatal(err)
	}
	admin := b.admin()
	cl := b.activer("client@test.fr", admin.ok("POST", "/api/comptes", map[string]string{"email": "client@test.fr", "role": "client", "site": "vrai-client"})["code"].(string))
	cl.ok("PUT", "/api/pages/accueil", map[string]string{"titre": "par le client"})
	admin.ok("PUT", "/api/pages/accueil?site=vrai-client", map[string]string{"titre": "par Maël"})
	if log := git("log", "--format=%s %b", "-3"); !strings.Contains(log, "Par: client@test.fr") || !strings.Contains(log, "Par: mael@test.fr") {
		t.Errorf("journal : %s", log)
	}
	if raw, _ := os.ReadFile(filepath.Join(b.suivi, "content/accueil.json")); !strings.Contains(string(raw), "par Maël") {
		t.Errorf("fichier servi : %s", raw)
	}
	if n := len(cl.ok("GET", "/api/history", nil)["entries"].([]any)); n != 2 {
		t.Errorf("%d entrées au journal", n)
	}
	// Un site créé dans le panel n'utilise pas ce circuit, même quand un autre site en a un.
	id := admin.site("Autre")
	admin.ok("PUT", "/api/pages/accueil?site="+id, contenu("Autre"))
}

func TestClientSurUnSiteCreeDansLePanel(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	id := admin.site("Boulangerie")
	cl := b.activer("boulanger@test.fr", admin.ok("POST", "/api/comptes", map[string]string{"email": "boulanger@test.fr", "role": "client", "site": id})["code"].(string))
	cl.ok("PUT", "/api/pages/accueil", contenu("Du pain"))
	if got := cl.ok("GET", "/api/site", nil); got["gerer"] != nil {
		t.Errorf("un client ne gère pas la structure : %v", got)
	}
	h := cl.ok("GET", "/api/history", nil)["entries"].([]any)
	if len(h) != 2 || h[0].(map[string]any)["id"] != nil {
		t.Errorf("historique du client sans possibilité de restaurer : %v", h)
	}
	cl.refuse(404, "POST", "/api/versions/x/restaurer?site="+id, nil)
	admin.refuse(409, "DELETE", "/api/sites/"+id, nil) // un client l'utilise
}

// ——— Gestion des comptes depuis le panel ———

func clePublique(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(pub)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), priv
}

func TestGererLesComptes(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	un, deux := admin.site("Un"), admin.site("Deux")
	email := map[string]any{"email": "client@test.fr"}
	r := admin.ok("POST", "/api/comptes", map[string]any{"email": "client@test.fr", "role": "client", "site": un, "envoyer": true})
	if r["envoye"] != true || !strings.Contains(b.boite.dernier("client@test.fr"), r["code"].(string)) {
		t.Errorf("code non envoyé au client : %v", r)
	}
	cl := b.activer("client@test.fr", r["code"].(string))
	site := func() any { return cl.ok("GET", "/api/site", nil)["id"] }
	if site() != un {
		t.Fatal("mauvais site")
	}
	// Autre site : effet immédiat, sans se reconnecter.
	admin.ok("POST", "/api/comptes/regler", map[string]string{"email": "client@test.fr", "role": "client", "site": deux})
	if site() != deux {
		t.Error("le client doit être passé sur l'autre site")
	}
	admin.refuse(404, "POST", "/api/comptes/regler", map[string]string{"email": "client@test.fr", "role": "client", "site": "inconnu"})
	// Déconnecté partout, la clé marche encore.
	admin.ok("POST", "/api/comptes/deconnecter", email)
	cl.refuse(401, "GET", "/api/site", nil)
	cl.connecter()
	// Clé réinitialisée : l'ancienne ne marche plus, le nouveau code en crée une autre.
	code := admin.ok("POST", "/api/comptes/code", email)["code"].(string)
	cl.refuse(401, "GET", "/api/site", nil)
	cl = b.activer("client@test.fr", code)
	// Accès coupé, puis rouvert par un code.
	admin.ok("POST", "/api/comptes/couper", email)
	cl.refuse(401, "GET", "/api/site", nil)
	b.activer("client@test.fr", admin.ok("POST", "/api/comptes/code", email)["code"].(string))
	// Créateur supprimé : son site quitte le panel mais reste à la corbeille.
	alice := b.inscrire("alice@test.fr")
	idA := alice.site("Alice")
	admin.ok("POST", "/api/comptes/supprimer", map[string]string{"email": "alice@test.fr"})
	alice.refuse(401, "GET", "/api/moi", nil)
	if m, _ := filepath.Glob(filepath.Join(b.data, "corbeille", idA+"-*", "site", "content", "manifest.json")); len(m) != 1 {
		t.Error("le site supprimé doit rester récupérable")
	}
	// Personne ne devient ni ne touche un administrateur depuis le panel.
	for _, role := range []string{"admin", "", "ADMIN"} {
		admin.refuse(400, "POST", "/api/comptes", map[string]string{"email": "x@test.fr", "role": role, "site": un})
		admin.refuse(400, "POST", "/api/comptes/regler", map[string]string{"email": "client@test.fr", "role": role, "site": un})
	}
	for _, a := range []string{"code", "couper", "deconnecter", "supprimer", "regler"} {
		admin.refuse(409, "POST", "/api/comptes/"+a, map[string]string{"email": "Mael@test.fr", "role": "createur"})
		admin.refuse(404, "POST", "/api/comptes/"+a, map[string]string{"email": "personne@test.fr", "role": "createur"})
	}
	// Inscriptions fermées puis rouvertes depuis le panel.
	anon := &client{b: b}
	admin.ok("PATCH", "/api/reglages", map[string]bool{"inscription": false})
	anon.refuse(403, "POST", "/api/enrol/demande", map[string]string{"email": "tard@test.fr"})
	admin.ok("PATCH", "/api/reglages", map[string]bool{"inscription": true})
	anon.ok("POST", "/api/enrol/demande", map[string]string{"email": "tard@test.fr"})
	// Tout est au journal, sans aucun code.
	raw := admin.appel("GET", "/api/comptes", nil).Body.String()
	for _, a := range []string{"Compte créé", "Rôle ou site changé", "Déconnecté partout", "Clé réinitialisée", "Accès coupé", "Compte supprimé", "Inscriptions fermées"} {
		if !strings.Contains(raw, a) {
			t.Errorf("%q absent du journal", a)
		}
	}
	if strings.Contains(raw, code) {
		t.Error("un code d'activation apparaît dans le journal")
	}
}

// Un poste laissé ouvert ne suffit pas pour toucher aux comptes : au-delà de 15 minutes, il faut un nouveau code.
func TestConfirmationAvantActionSensible(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	id := admin.site("Un")
	b.app.close() // un redémarrage oublie les confirmations, pas les sessions
	var err error
	if b.app, err = newApp(appConfig{reg: config.Empty(), db: filepath.Join(b.data, "accounts.db"), data: b.data, mailer: b.boite, signup: true}); err != nil {
		t.Fatal(err)
	}
	nouveau := map[string]string{"email": "x@test.fr", "role": "client", "site": id}
	if body := admin.refuse(403, "POST", "/api/comptes", nouveau); !strings.Contains(body, `"besoin":"confirmation"`) {
		t.Errorf("réponse : %s", body)
	}
	admin.ok("GET", "/api/comptes", nil) // lire reste possible
	bob := b.inscrire("bob@test.fr")
	pending := admin.ok("POST", "/api/login/confirmer", nil)["pending"]
	admin.refuse(429, "POST", "/api/login/confirmer", nil)
	six := b.six("mael@test.fr")
	bob.refuse(401, "POST", "/api/login/confirmer/code", map[string]any{"pending": pending, "code": six})
	(&client{b: b}).refuse(401, "POST", "/api/login/verify", map[string]any{"pending": pending, "code": six}) // ne sert pas à se connecter
	admin.refuse(401, "POST", "/api/login/confirmer/code", map[string]any{"pending": pending, "code": "000000x"})
	admin.ok("POST", "/api/login/confirmer/code", map[string]any{"pending": pending, "code": six})
	admin.refuse(401, "POST", "/api/login/confirmer/code", map[string]any{"pending": pending, "code": six}) // usage unique
	admin.ok("POST", "/api/comptes", nouveau)
}

func TestChangerSaCle(t *testing.T) {
	b := nouveauBanc(t, false)
	admin, bob := b.admin(), b.inscrire("bob@test.fr")
	pubNeuve, privNeuve := clePublique(t)
	demander := func(signe ed25519.PrivateKey) map[string]string {
		nonce := admin.ok("POST", "/api/login/challenge", map[string]string{"email": admin.email})["nonce"].(string)
		return map[string]string{"nonce": nonce, "publicKey": pubNeuve,
			"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(signe, accounts.SignedMessage(nonce)))}
	}
	admin.refuse(401, "POST", "/api/moi/cle", demander(bob.cle)) // sans l'ancienne clé, rien
	bonne := demander(admin.cle)
	bob.refuse(401, "POST", "/api/moi/cle", bonne)   // ni depuis un autre compte
	admin.refuse(401, "POST", "/api/moi/cle", bonne) // défi déjà consommé
	admin.ok("POST", "/api/moi/cle", demander(admin.cle))
	admin.refuse(401, "GET", "/api/moi", nil) // toutes les sessions sont fermées
	ancienne := *admin
	ancienne.cookie = ""
	nonce := ancienne.ok("POST", "/api/login/challenge", map[string]string{"email": admin.email})["nonce"].(string)
	ancienne.refuse(401, "POST", "/api/login", map[string]string{"email": admin.email, "nonce": nonce,
		"signature": base64.StdEncoding.EncodeToString(ed25519.Sign(admin.cle, accounts.SignedMessage(nonce)))})
	admin.cle = privNeuve
	admin.connecter()
	if admin.ok("GET", "/api/moi", nil)["role"] != "admin" {
		t.Error("le rôle doit survivre au changement de clé")
	}
}

// ——— Inscription ———

func TestInscription(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	anon := &client{b: b}
	avant := b.boite.nombre("mael@test.fr")
	reponse := anon.ok("POST", "/api/enrol/demande", map[string]string{"email": "neuf@test.fr"})["message"]
	// Adresse déjà prise : même réponse, aucun email, la clé existante n'est pas touchée.
	if got := anon.ok("POST", "/api/enrol/demande", map[string]string{"email": "Mael@test.fr"})["message"]; got != reponse {
		t.Errorf("la réponse révèle un compte : %v", got)
	}
	time.Sleep(400 * time.Millisecond)
	if b.boite.nombre("mael@test.fr") != avant {
		t.Error("un compte actif ne doit pas recevoir de code d'activation")
	}
	admin.ok("GET", "/api/comptes", nil)
	// Même adresse deux fois de suite : un seul email.
	b.boite.dernier("neuf@test.fr")
	anon.ok("POST", "/api/enrol/demande", map[string]string{"email": "neuf@test.fr"})
	time.Sleep(400 * time.Millisecond)
	if n := b.boite.nombre("neuf@test.fr"); n != 1 {
		t.Errorf("%d emails envoyés à la même adresse", n)
	}
	// Un inscrit n'est jamais administrateur en ligne.
	if c := b.inscrire("curieux@test.fr"); c.ok("GET", "/api/moi", nil)["role"] != "createur" {
		t.Error("un inscrit doit être créateur")
	}
	b.app.studio.Inscription = false
	anon.refuse(403, "POST", "/api/enrol/demande", map[string]string{"email": "tard@test.fr"})
}

func TestSupprimerSonCompte(t *testing.T) {
	b := nouveauBanc(t, false)
	admin, alice := b.admin(), b.inscrire("alice@test.fr")
	alice.ok("PUT", "/api/github", map[string]string{"jeton": jetonTest})
	id := alice.site("Chez Alice")
	admin.refuse(409, "DELETE", "/api/moi", nil)
	alice.ok("DELETE", "/api/moi", nil)
	alice.refuse(401, "GET", "/api/moi", nil)
	if _, _, err := b.app.accts.GitHub(t.Context(), "alice@test.fr"); err == nil {
		t.Error("jeton GitHub gardé après la suppression du compte")
	}
	for _, d := range []string{"sites", "versions"} {
		if _, err := os.Stat(filepath.Join(b.data, d, id)); !os.IsNotExist(err) {
			t.Errorf("%s/%s encore là", d, id)
		}
	}
}

func TestInscriptionsLimiteesParJour(t *testing.T) {
	b := nouveauBanc(t, false)
	anon := &client{b: b}
	for i := range 90 {
		anon.appel("POST", "/api/enrol/demande", map[string]string{"email": string(rune('a'+i%26)) + string(rune('a'+i/26)) + "@test.fr"})
		time.Sleep(12 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)
	b.boite.mu.Lock()
	envoyes := len(b.boite.msgs)
	b.boite.mu.Unlock()
	if envoyes > 40 || envoyes < 30 {
		t.Errorf("%d emails partis en un jour, 40 au plus", envoyes)
	}
	anon.refuse(429, "POST", "/api/enrol/demande", map[string]string{"email": "encore@test.fr"})
}

func TestVersionLocale(t *testing.T) {
	b := nouveauBanc(t, true)
	if c := b.inscrire("moi@pc.fr"); c.ok("GET", "/api/moi", nil)["role"] != "admin" {
		t.Error("le premier inscrit d'une copie locale en est le propriétaire")
	}
	if c := b.inscrire("deuxieme@pc.fr"); c.ok("GET", "/api/moi", nil)["role"] != "createur" {
		t.Error("le deuxième est un créateur ordinaire")
	}
	h := localOnly(b.app.handler)
	for host, want := range map[string]int{"localhost:8080": 200, "127.0.0.1:8080": 200, "pirate.example": 403, "localhost.pirate.example:8080": 403} {
		req := httptest.NewRequest("GET", "/api/options", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s : %d", host, rec.Code)
		}
	}
}

// ——— Fichiers et versions ———

func TestSiteEnFichiers(t *testing.T) {
	b := nouveauBanc(t, false)
	c := b.inscrire("alice@test.fr")
	id := c.site("L'Étape d'Alice")
	q := "?site=" + id
	if !strings.HasPrefix(id, "l-etape-d-alice-") {
		t.Errorf("identifiant : %s", id)
	}
	c.ok("PUT", "/api/pages/accueil"+q, contenu("Version une"))
	c.ok("PUT", "/api/pages/accueil"+q, contenu("Version deux"))
	if m := c.ok("PUT", "/api/pages/accueil"+q, contenu("Version deux"))["message"]; m != "Aucune modification à enregistrer." {
		t.Errorf("message : %v", m)
	}
	page := c.ok("POST", "/api/pages"+q, map[string]string{"nom": "Contact", "modele": "vide"})["id"]
	if page != "contact-2" {
		t.Errorf("nom de page déjà pris : %v", page)
	}
	c.ok("PATCH", "/api/pages/contact-2"+q, map[string]any{"nom": "Plan d'accès", "place": 0})
	pages := c.ok("GET", "/api/site"+q, nil)["pages"].([]any)
	var ordre []string
	for _, p := range pages {
		ordre = append(ordre, p.(map[string]any)["id"].(string))
	}
	if strings.Join(ordre, " ") != "accueil contact-2 contact nos-produits global design--site" {
		t.Errorf("ordre des pages : %v", ordre)
	}
	c.ok("DELETE", "/api/pages/contact-2"+q, nil)
	c.refuse(409, "DELETE", "/api/pages/accueil"+q, nil)
	c.refuse(409, "DELETE", "/api/pages/global"+q, nil)

	h := c.ok("GET", "/api/history"+q, nil)["entries"].([]any)
	if len(h) != 6 { // création, 2 textes, page ajoutée, réglée, supprimée
		t.Fatalf("%d versions", len(h))
	}
	une := h[4].(map[string]any)["id"].(string)
	c.ok("POST", "/api/versions/"+une+"/restaurer"+q, nil)
	if got := c.appel("GET", "/api/pages/accueil"+q, nil).Body.String(); !strings.Contains(got, "Version une") {
		t.Errorf("restauration : %s", got)
	}
	if n := len(c.ok("GET", "/api/history"+q, nil)["entries"].([]any)); n != 7 {
		t.Errorf("restaurer ajoute une version, n'en retire pas : %d", n)
	}
	c.refuse(404, "POST", "/api/versions/..%2f..%2faccounts/restaurer"+q, nil)

	// Contenu refusé : bloc inconnu, lien dangereux, champ en trop.
	for _, bloc := range []map[string]any{
		{"id": "b1", "type": "script", "texte": "x"},
		{"id": "b1", "type": "bouton", "libelle": "x", "lien": "javascript:alert(1)"},
		{"id": "b1", "type": "titre", "texte": "x", "onclick": "x"},
		{"id": "b1", "type": "image", "photo": "https://ailleurs.test/x.png"},
	} {
		c.refuse(422, "PUT", "/api/pages/accueil"+q, map[string]any{"blocs": []any{bloc}})
	}
	// Limite de sites, puis suppression.
	c.site("Deuxième")
	c.refuse(409, "POST", "/api/sites", map[string]string{"nom": "Troisième", "mode": "fichiers"})
	c.ok("DELETE", "/api/sites/"+id, nil)
	c.refuse(401, "GET", "/api/site"+q, nil)
	if _, err := os.Stat(filepath.Join(b.data, "sites", id)); !os.IsNotExist(err) {
		t.Error("les fichiers d'un compte d'essai doivent être effacés")
	}
}

func TestMiseEnLigneDecideeParLAdministrateur(t *testing.T) {
	b := nouveauBanc(t, false)
	admin, alice := b.admin(), b.inscrire("alice@test.fr")
	id := alice.site("Chez Alice")
	anon := &client{b: b}
	alice.ok("PUT", "/api/pages/accueil?site="+id, contenu("<script>alert(1)</script>"))
	anon.refuse(404, "GET", "/s/"+id+"/", nil)
	alice.refuse(403, "PATCH", "/api/sites/"+id, map[string]bool{"public": true})
	admin.ok("PATCH", "/api/sites/"+id, map[string]bool{"public": true})
	rec := anon.appel("GET", "/s/"+id+"/", nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "<script") || !strings.Contains(rec.Body.String(), "&lt;script&gt;") {
		t.Errorf("page publique : %d %s", rec.Code, rec.Body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP : %s", csp)
	}
	for _, p := range []string{"contact/", "style.css", "polices/bricolage-grotesque.woff2"} {
		if rec := anon.appel("GET", "/s/"+id+"/"+p, nil); rec.Code != 200 {
			t.Errorf("%s : %d", p, rec.Code)
		}
	}
	for _, p := range []string{"content/accueil.json", "global/", "polices/OFL-bricolage-grotesque.txt", "uploads/..%2fcontent/global.json"} {
		if rec := anon.appel("GET", "/s/"+id+"/"+p, nil); rec.Code != 404 {
			t.Errorf("%s ne doit pas être servi : %d", p, rec.Code)
		}
	}
}

// ——— GitHub ———

func TestSiteSurGitHub(t *testing.T) {
	b := nouveauBanc(t, false)
	c := b.inscrire("alice@test.fr")
	demande := map[string]any{"nom": "Mon site", "mode": "github", "depot": "testeur/vide", "pages": []any{}}
	c.refuse(409, "POST", "/api/sites", demande) // pas encore connectée à GitHub
	c.refuse(409, "PUT", "/api/github", map[string]string{"jeton": "ghp_un_mauvais_jeton_000000"})
	if got := c.appel("PUT", "/api/github", map[string]string{"jeton": jetonTest}); strings.Contains(got.Body.String(), jetonTest) {
		t.Error("le jeton ne doit jamais revenir")
	}
	base, _ := os.ReadFile(filepath.Join(b.data, "accounts.db"))
	if bytes.Contains(base, []byte(jetonTest)) {
		t.Error("jeton en clair dans la base")
	}
	id := c.ok("POST", "/api/sites", demande)["id"].(string)
	q := "?site=" + id
	if _, ok := b.gh.Lire("testeur/vide", "content/manifest.json"); !ok {
		t.Fatal("le site doit être dans le dépôt")
	}
	b.gh.Ecrire("testeur/vide", "src/App.tsx", "code du site")
	c.ok("PUT", "/api/pages/accueil"+q, contenu("Bonjour"))
	if got, _ := b.gh.Lire("testeur/vide", "content/accueil.json"); !strings.Contains(got, "Bonjour") {
		t.Errorf("commit : %s", got)
	}
	if got, _ := b.gh.Lire("testeur/vide", "src/App.tsx"); got != "code du site" {
		t.Error("les autres fichiers du dépôt ne doivent pas bouger")
	}
	if m := b.gh.Messages("testeur/vide")[0]; m != "contenu: page accueil\n\nPar: alice@test.fr" {
		t.Errorf("message de commit : %q", m)
	}
	// Quelqu'un modifie le même texte sur GitHub : rien n'est écrasé, ni là-bas ni ici.
	ailleurs := strings.ReplaceAll(func() string { s, _ := b.gh.Lire("testeur/vide", "content/accueil.json"); return s }(), "Bonjour", "Écrit sur GitHub")
	b.gh.Ecrire("testeur/vide", "content/accueil.json", ailleurs)
	c.refuse(409, "PUT", "/api/pages/accueil"+q, contenu("Écrit ici"))
	if got := c.appel("GET", "/api/pages/accueil"+q, nil).Body.String(); !strings.Contains(got, "Bonjour") {
		t.Error("un refus ne doit rien changer ici")
	}
	c.ok("POST", "/api/sites/"+id+"/recuperer", nil)
	if got := c.appel("GET", "/api/pages/accueil"+q, nil).Body.String(); !strings.Contains(got, "Écrit sur GitHub") {
		t.Errorf("récupération : %s", got)
	}
	c.ok("PUT", "/api/pages/accueil"+q, contenu("Écrit ici"))
	// Retour à une version : un commit de plus, jamais de réécriture.
	n := len(b.gh.Messages("testeur/vide"))
	h := c.ok("GET", "/api/history"+q, nil)["entries"].([]any)
	c.ok("POST", "/api/versions/"+h[1].(map[string]any)["id"].(string)+"/restaurer"+q, nil)
	if got, _ := b.gh.Lire("testeur/vide", "content/accueil.json"); !strings.Contains(got, "Écrit sur GitHub") || len(b.gh.Messages("testeur/vide")) != n+1 {
		t.Error("la restauration doit être un nouveau commit")
	}
	// Page supprimée : supprimée aussi dans le dépôt.
	c.ok("POST", "/api/pages"+q, map[string]string{"nom": "Essai", "modele": "vide"})
	c.ok("DELETE", "/api/pages/essai"+q, nil)
	if _, ok := b.gh.Lire("testeur/vide", "content/essai.json"); ok {
		t.Error("page supprimée encore dans le dépôt")
	}
	// Un contenu cassé sur GitHub n'entre pas.
	b.gh.Ecrire("testeur/vide", "content/accueil.json", `{"blocs":[{"type":"inconnu"}]}`)
	c.refuse(422, "POST", "/api/sites/"+id+"/recuperer", nil)
	// Délier garde le site ; jeton oublié : message clair.
	c.ok("DELETE", "/api/sites/"+id+"/github", nil)
	c.ok("PUT", "/api/pages/accueil"+q, contenu("En fichiers"))
	c.ok("DELETE", "/api/github", nil)
	c.refuse(409, "GET", "/api/github/depots", nil)
}

func TestReprendreUnDepotOuEnCreerUn(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	admin.ok("PUT", "/api/github", map[string]string{"jeton": jetonTest})
	admin.ok("POST", "/api/sites", map[string]any{"nom": "Un", "mode": "github", "nouveau": "site-un"})
	pris := map[string]any{"nom": "Deux", "mode": "github", "depot": "testeur/site-un"}
	admin.refuse(409, "POST", "/api/sites", pris) // jamais d'écrasement silencieux
	pris["recuperer"] = true
	id := admin.ok("POST", "/api/sites", pris)["id"].(string)
	if n := len(admin.ok("GET", "/api/site?site="+id, nil)["pages"].([]any)); n != 3 {
		t.Errorf("%d pages reprises", n)
	}
	admin.refuse(409, "POST", "/api/sites", map[string]any{"nom": "Trois", "mode": "github", "depot": "testeur/vide", "recuperer": true})
	if n := len(admin.ok("GET", "/api/moi", nil)["sites"].([]any)); n != 3 {
		t.Errorf("un échec ne doit laisser aucun site : %d", n)
	}
}

// ——— Archives ———

func (c *client) envoyerZip(nom string, files map[string]string) *httptest.ResponseRecorder {
	var z, body bytes.Buffer
	zw := zip.NewWriter(&z)
	for p, data := range files {
		f, _ := zw.Create(p)
		_, _ = f.Write([]byte(data))
	}
	zw.Close()
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("nom", nom)
	f, _ := mw.CreateFormFile("file", "site.zip")
	_, _ = f.Write(z.Bytes())
	mw.Close()
	return c.brut("POST", "/api/sites/import", mw.FormDataContentType(), &body)
}

func TestExporterPuisImporter(t *testing.T) {
	b := nouveauBanc(t, false)
	admin := b.admin()
	id := admin.site("Original")
	rec := admin.appel("GET", "/api/sites/"+id+"/export", nil)
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		files["mon-dossier/"+f.Name] = string(data)
	}
	for _, p := range []string{"index.html", "contact/index.html", "style.css", "content/manifest.json", "polices/bricolage-grotesque.woff2"} {
		if files["mon-dossier/"+p] == "" {
			t.Errorf("%s absent de l'export", p)
		}
	}
	if !strings.Contains(files["mon-dossier/contact/index.html"], `href="../style.css"`) {
		t.Error("l'export doit marcher sans serveur (adresses relatives)")
	}
	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	files["mon-dossier/uploads/photo.png"] = img.String()
	files["mon-dossier/../../evasion.json"] = "{}"
	files["mon-dossier/content/../../evasion.json"] = "{}"
	rec = admin.envoyerZip("Copie", files)
	if rec.Code != 201 {
		t.Fatalf("import : %d %s", rec.Code, rec.Body)
	}
	if m, _ := filepath.Glob(filepath.Join(b.data, "evasion.json")); m != nil {
		t.Error("fichier écrit hors du site")
	}
}

func TestImportsRefuses(t *testing.T) {
	b := nouveauBanc(t, false)
	c := b.inscrire("alice@test.fr")
	secret := filepath.Join(b.data, "coffre.key")
	m := `{"schemaVersion":1,"pages":[{"id":"accueil","label":"A","file":"accueil.json","schema":"schema/a.json"}]}`
	bon := map[string]string{"content/manifest.json": m, "content/accueil.json": `{"t":"x"}`, "content/schema/a.json": `{"type":"object"}`}
	avec := func(k, v string) map[string]string {
		out := map[string]string{}
		for a, b := range bon {
			out[a] = b
		}
		out[k] = v
		return out
	}
	for nom, files := range map[string]map[string]string{
		"sans manifeste":           {"index.html": "x"},
		"json cassé":               avec("content/accueil.json", "{"),
		"chemin remontant":         avec("content/manifest.json", strings.Replace(m, "accueil.json", "../../accounts.json", 1)),
		"schéma qui lit le disque": avec("content/schema/a.json", `{"$ref":"file://`+secret+`"}`),
		"schéma vers internet":     avec("content/schema/a.json", `{"$ref":"http://169.254.169.254/opc/v2/instance/"}`),
		"contenu hors schéma":      avec("content/schema/a.json", `{"type":"array"}`),
		"fausse image":             avec("uploads/x.png", "<svg onload=alert(1)>"),
		"bombe":                    avec("content/gros.json", strings.Repeat(" ", 3<<20)),
	} {
		if rec := c.envoyerZip("x", files); rec.Code < 400 || rec.Code == 500 {
			t.Errorf("%s : %d %s", nom, rec.Code, rec.Body)
		}
	}
	if rec := c.envoyerZip("x", bon); rec.Code != 201 {
		t.Errorf("site React suivi par la méthode JSON : %d %s", rec.Code, rec.Body)
	}
}

// TestServeurDemo sert le vrai panel local avec un faux GitHub, pour les essais dans un navigateur :
// CMS_DEMO=8123 go test ./cmd/panel -run TestServeurDemo -timeout 0
func TestServeurDemo(t *testing.T) {
	port := os.Getenv("CMS_DEMO")
	if port == "" {
		t.Skip("CMS_DEMO absent")
	}
	b := bancDemo(t, port)
	mux := http.NewServeMux()
	mux.Handle("/", localOnly(b.app.handler))
	mux.HandleFunc("GET /essai/email", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(b.boite.dernier(r.URL.Query().Get("a"))))
	})
	mux.HandleFunc("GET /essai/admin", func(w http.ResponseWriter, r *http.Request) {
		_ = b.app.accts.SetRole(r.Context(), r.URL.Query().Get("a"), accounts.RoleAdmin)
	})
	mux.HandleFunc("GET /essai/approuver", func(w http.ResponseWriter, r *http.Request) { // ce que fait « cms-appareil » sur le serveur
		if err := b.approuver(r.URL.Query().Get("e")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	})
	t.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}
