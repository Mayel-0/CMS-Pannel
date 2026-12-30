package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
	"github.com/Mayel-0/CMS-Pannel/internal/appareil/faux"
	"github.com/Mayel-0/CMS-Pannel/internal/gardien"
)

const urlPanel = "https://edit.exemple.fr"

var partiePanel = appareil.Partie{ID: "edit.exemple.fr", Origine: urlPanel}

// machine : un faux serveur, qui note ce qu'on lui demande.
type machine struct {
	mu    sync.Mutex
	faits []string
	etat  gardien.Etat
}

func (m *machine) faire(s string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.faits = append(m.faits, s)
	return nil
}
func (m *machine) liste() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.faits, ", ")
}
func (m *machine) Mesurer(gardien.Config) gardien.Etat {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.etat
	e.Date = time.Now().UTC()
	return e
}
func (m *machine) Demarrer(_ context.Context, u string) error          { return m.faire("start " + u) }
func (m *machine) Relancer(_ context.Context, u string) error          { return m.faire("restart " + u) }
func (m *machine) Recharger(_ context.Context, u string) error         { return m.faire("reload " + u) }
func (m *machine) RelancerConteneur(_ context.Context, n string) error { return m.faire("docker " + n) }
func (m *machine) JournalService(context.Context, string) (string, error) {
	return "ligne\npassword=motdepasse42 jeton: abcdef123 Authorization: Bearer xyz987654", nil
}
func (m *machine) JournalConteneur(_ context.Context, n string) (string, error) {
	return "journal de " + n, nil
}

var enPanne = gardien.Etat{Allume: 9e5, Coeurs: 2, CPU: 12, Memoire: gardien.Jauge{Pris: 620 << 20, Total: 960 << 20}, Swap: gardien.Jauge{Pris: 300 << 20, Total: 2 << 30}, Disque: gardien.Jauge{Pris: 31 << 30, Total: 45 << 30},
	Services:   []gardien.Service{{Nom: "cms-panel", Etat: "active", Memoire: 40 << 20}, {Nom: "nginx", Etat: "active", Memoire: 9 << 20}, {Nom: "docker", Etat: "active", Memoire: 80 << 20}},
	Conteneurs: []gardien.ConteneurVu{{Nom: "resume-front", Etat: "running", Texte: "depuis 3 jours"}, {Nom: "fastgames-api", Etat: "exited", Texte: "arrêté il y a 2 heures (code 1)"}, {Nom: "resume-db", Etat: "running", Texte: "depuis 3 jours (en forme)"}}, Docker: true,
	Certificats: []gardien.Certificat{{Nom: "edit.exemple.fr", Fin: time.Now().Add(60 * 24 * time.Hour)}}, Paquets: gardien.Paquets{Total: 14, Securite: 3, Redemarrer: true}}

type serveurEssai struct {
	g       *gardien.Gardien
	m       *machine
	dossier string
	prise   string
}

func nouveauServeur(t *testing.T, url string) serveurEssai {
	t.Helper()
	dir, err := os.MkdirTemp("", "g") // chemin court : une prise Unix est limitée à 108 caractères
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	m := &machine{etat: enPanne}
	var points []gardien.PointMesure // une journée de courbes, pour les essais à l'écran
	for i := range 280 {
		points = append(points, gardien.PointMesure{T: time.Now().Unix() - int64(280-i)*300, CPU: 8 + (i*37)%11 + 40*((i%96)/90), Memoire: 58 + i/40 + (i*13)%4, Disque: 68 + i/200})
	}
	raw, _ := json.Marshal(points)
	if err := os.WriteFile(filepath.Join(dir, "mesures.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	hier := time.Now().Add(-9 * time.Hour)
	m.etat.Sauvegardes = gardien.Sauvegardes{Nombre: 3, Derniere: &hier, Taille: 4 << 20}
	g, err := gardien.Nouveau(gardien.Config{URL: url, Conteneurs: []string{"resume-front", "fastgames-api"}}, dir, m)
	if err != nil {
		t.Fatal(err)
	}
	s := serveurEssai{g, m, dir, filepath.Join(dir, "s")}
	l, err := net.Listen("unix", s.prise)
	if err != nil {
		t.Fatal(err)
	}
	ctx, fin := context.WithCancel(t.Context())
	go g.Veiller(ctx)
	srv := &http.Server{Handler: g.Routes(), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { fin(); srv.Close() })
	return s
}

// approuver refait ce que fait « cms-appareil approuver » : le gardien d'abord, puis la base du panel.
func (b *banc) approuver(empreinte string) error {
	a, err := b.app.accts.AppareilParEmpreinte(context.Background(), empreinte)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(a)
	var c appareil.Cle
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if b.gardien != "" {
		if err := gardien.Approuver(b.gardien, c, empreinte); err != nil {
			return err
		}
	}
	return b.app.accts.ApprouverAppareil(context.Background(), a)
}

func bancVerrou(t *testing.T) (*banc, serveurEssai) {
	t.Helper()
	s := nouveauServeur(t, urlPanel)
	b := nouveauBancAvec(t, appConfig{url: urlPanel, gardien: s.prise})
	b.gardien = s.dossier
	return b, s
}

func (c *client) ajouter(a *faux.Appareil, nom string) string {
	c.b.t.Helper()
	d := c.ok("POST", "/api/appareils/defi", map[string]string{"usage": "ajouter"})["defi"].(string)
	return c.ok("POST", "/api/appareils", map[string]any{"defi": d, "nom": nom, "preuve": a.Enregistrer(d)})["empreinte"].(string)
}

func (c *client) ouvrir(a *faux.Appareil) *httptest.ResponseRecorder {
	c.b.t.Helper()
	d := c.ok("POST", "/api/appareils/defi", map[string]string{"usage": "ouvrir"})["defi"].(string)
	rec := c.appel("POST", "/api/appareils/ouvrir", map[string]any{"defi": d, "preuve": a.Signer(d)})
	if rec.Code == 200 { // la preuve change le cookie et le jeton CSRF, comme dans un navigateur
		var out struct{ CSRF string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		c.csrf, c.cookie = out.CSRF, strings.SplitN(rec.Header().Get("Set-Cookie"), ";", 2)[0]
	}
	return rec
}

// Un cookie copié s'éteint dès que le vrai propriétaire repose son doigt ; il ne profite pas de sa preuve.
func TestCookieVoleSEteint(t *testing.T) {
	b, _ := bancVerrou(t)
	admin, mac := b.verrouiller()
	copie := *admin
	copie.ok("GET", "/api/moi", nil) // pendant l'heure en cours, une copie parfaite du navigateur passe
	b.avancer(61 * time.Minute)
	copie.refuse(403, "GET", "/api/moi", nil)
	if rec := admin.ouvrir(mac); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	copie.refuse(401, "GET", "/api/moi", nil)
	copie.refuse(401, "GET", "/api/session", nil)
	admin.ok("GET", "/api/moi", nil)
	admin.site("Après") // le nouveau jeton CSRF marche
	b.avancer(8 * time.Hour)
	admin.refuse(401, "GET", "/api/session", nil) // la durée totale n'est pas prolongée
}

// verrouiller donne un administrateur dont le Mac est approuvé, et dont la session vient de le prouver.
func (b *banc) verrouiller() (*client, *faux.Appareil) {
	b.t.Helper()
	admin, mac := b.admin(), faux.Nouveau(partiePanel)
	if err := b.approuver(admin.ajouter(mac, "MacBook")); err != nil {
		b.t.Fatal(err)
	}
	admin.refuse(401, "GET", "/api/moi", nil) // l'approbation ferme les anciennes sessions
	admin.connecter()
	if rec := admin.ouvrir(mac); rec.Code != 200 {
		b.t.Fatalf("appareil refusé : %s", rec.Body)
	}
	return admin, mac
}

// Avec la clé, la boîte mail et le code, mais sans le Mac : aucune route ne répond, y compris celles ajoutées plus tard.
func TestSansAppareilRienNeSOuvre(t *testing.T) {
	b, _ := bancVerrou(t)
	admin, mac := b.verrouiller()
	site := admin.site("Démo")
	voleur := &client{b: b, email: admin.email, cle: admin.cle}
	voleur.connecter()

	var routes []string
	motif := regexp.MustCompile(`(?:priv|mux\.Handle(?:Func)?)\("((?:GET|POST|PUT|PATCH|DELETE) /api/[^"]+)"`)
	for _, f := range []string{"../../internal/studio/studio.go", "../../internal/api/api.go", "../../internal/auth/http.go"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range motif.FindAllStringSubmatch(string(raw), -1) {
			routes = append(routes, m[1])
		}
	}
	if len(routes) < 45 {
		t.Fatalf("%d routes lues", len(routes))
	}
	ouvertes := map[string]bool{"POST /api/login": true, "POST /api/login/challenge": true, "POST /api/login/verify": true, "POST /api/logout": true, "GET /api/session": true,
		"GET /api/options": true, "POST /api/enrol/demande": true, "GET /api/uploads/{name}": true}
	for _, r := range routes {
		if ouvertes[r] {
			continue
		}
		methode, chemin, _ := strings.Cut(r, " ")
		chemin = regexp.MustCompile(`\{[a-z]+\}`).ReplaceAllString(chemin, site)
		if rec := voleur.appel(methode, chemin+"?site="+site, map[string]any{}); rec.Code != 403 || !strings.Contains(rec.Body.String(), `"besoin":"appareil"`) {
			t.Errorf("%s ouverte sans appareil : %d %s", r, rec.Code, rec.Body)
		}
	}

	// Il essaie avec son propre appareil, puis avec une preuve du Mac volée.
	if rec := voleur.ouvrir(faux.Nouveau(partiePanel)); rec.Code != 401 {
		t.Errorf("appareil inconnu : %d", rec.Code)
	}
	for range 50 { // l'email part en arrière-plan
		if strings.Contains(b.boite.dernier(admin.email), "changez les deux") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(b.boite.dernier(admin.email), "changez les deux") {
		t.Error("l'administrateur doit être prévenu")
	}
	d := admin.ok("POST", "/api/appareils/defi", map[string]string{"usage": "ouvrir"})["defi"].(string)
	preuve := map[string]any{"defi": d, "preuve": mac.Signer(d)}
	voleur.refuse(401, "POST", "/api/appareils/ouvrir", preuve)
	admin.refuse(401, "POST", "/api/appareils/ouvrir", preuve) // consommé par l'essai du voleur
	voleur.refuse(403, "GET", "/api/moi", nil)
	admin.ok("GET", "/api/moi", nil)

	// Un défi pour ajouter ne sert pas à ouvrir.
	d = admin.ok("POST", "/api/appareils/defi", map[string]string{"usage": "ajouter"})["defi"].(string)
	admin.refuse(401, "POST", "/api/appareils/ouvrir", map[string]any{"defi": d, "preuve": mac.Signer(d)})
}

// Ajouter un appareil depuis le panel ne suffit pas : il attend le terminal du serveur.
func TestAppareilApprouveSeulementAuTerminal(t *testing.T) {
	b, _ := bancVerrou(t)
	admin, _ := b.verrouiller()
	autre := faux.Nouveau(partiePanel)
	e := admin.ajouter(autre, "Téléphone")
	if rec := admin.ouvrir(autre); rec.Code != 401 {
		t.Errorf("appareil en attente accepté : %d", rec.Code)
	}
	var liste struct {
		Verrou    bool
		Appareils []struct{ Nom, Empreinte, Approuve string }
	}
	_ = json.Unmarshal(admin.appel("GET", "/api/appareils", nil).Body.Bytes(), &liste)
	if !liste.Verrou || len(liste.Appareils) != 2 || liste.Appareils[1].Approuve != "" || liste.Appareils[1].Empreinte != e {
		t.Errorf("%+v", liste)
	}
	if err := b.approuver("AAAA-AAAA-AAAA-AAAA-AAAA"); err == nil {
		t.Error("empreinte inconnue approuvée")
	}
	// Un client ou un créateur n'a rien à y faire, et n'est pas concerné par le verrou.
	createur := b.inscrire("autre@test.fr")
	createur.refuse(404, "GET", "/api/appareils", nil)
	createur.ok("GET", "/api/moi", nil)
}

// La preuve se redemande : au bout d'une heure pour tout, de cinq minutes pour les comptes et le serveur.
func TestPreuveLimiteeDansLeTemps(t *testing.T) {
	b, _ := bancVerrou(t)
	admin, mac := b.verrouiller()
	if !strings.Contains(admin.refuse(404, "POST", "/api/comptes/couper", map[string]string{"email": "x@test.fr"}), "existe pas") {
		t.Error("preuve fraîche : l'action doit passer")
	}
	b.avancer(6 * time.Minute)
	if msg := admin.refuse(403, "POST", "/api/comptes/couper", map[string]string{"email": "x@test.fr"}); !strings.Contains(msg, `"appareil"`) {
		t.Errorf("%s", msg)
	}
	admin.ok("GET", "/api/moi", nil)
	b.avancer(time.Hour)
	admin.refuse(403, "GET", "/api/moi", nil)
	if rec := admin.ouvrir(mac); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	admin.ok("GET", "/api/moi", nil)
}

func (c *client) geste(a *faux.Appareil, action, cible string) *httptest.ResponseRecorder {
	c.b.t.Helper()
	rec := c.appel("POST", "/api/sante/defi", map[string]string{"action": action, "cible": cible})
	if rec.Code != 200 {
		return rec
	}
	var d struct{ Defi string }
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	return c.appel("POST", "/api/sante/agir", map[string]any{"defi": d.Defi, "preuve": a.Signer(d.Defi)})
}

func TestGestesDuServeur(t *testing.T) {
	b, s := bancVerrou(t)
	admin, mac := b.verrouiller()
	rec := admin.geste(mac, gardien.Conteneur, "fastgames-api")
	if rec.Code != 200 || s.m.liste() != "docker fastgames-api" {
		t.Fatalf("%d %s %s", rec.Code, rec.Body, s.m.liste())
	}
	if rec := admin.geste(mac, gardien.Sauvegarder, ""); rec.Code != 429 {
		t.Errorf("deux gestes d'affilée : %d", rec.Code)
	}
	if rec := admin.geste(mac, gardien.Journal, "cms"); rec.Code != 200 || strings.Contains(rec.Body.String(), "motdepasse42") || strings.Contains(rec.Body.String(), "abcdef123") || strings.Contains(rec.Body.String(), "xyz987654") || !strings.Contains(rec.Body.String(), "ligne") {
		t.Errorf("journal : %d %s", rec.Code, rec.Body)
	}
	for _, x := range [][2]string{{"rm", ""}, {gardien.Conteneur, "resume-db"}, {gardien.Conteneur, "../../x"}, {gardien.Conteneur, "resume-front/../../images/x"}, {gardien.Redemarrer, "x"}, {gardien.Journal, "/etc/shadow"}, {gardien.Journal, "ssh"}, {"", ""}} {
		if rec := admin.geste(mac, x[0], x[1]); rec.Code != 403 {
			t.Errorf("%v permis : %d %s", x, rec.Code, rec.Body)
		}
	}
	if s.m.liste() != "docker fastgames-api" {
		t.Errorf("gestes : %s", s.m.liste())
	}
}

// Panel entièrement piraté : il parle au gardien autant qu'il veut, change sa propre base, mais n'a pas le Mac.
func TestPanelPirateNeCommandePasLeServeur(t *testing.T) {
	b, s := bancVerrou(t)
	_, mac := b.verrouiller()
	h := s.g.Routes()
	appel := func(chemin string, in any) (int, map[string]string) {
		raw, _ := json.Marshal(in)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", chemin, strings.NewReader(string(raw))))
		var out map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	defi := func() string {
		_, o := appel("/defi", map[string]string{"action": gardien.Redemarrer})
		return o["defi"]
	}

	pirate := faux.Nouveau(partiePanel)
	d := defi()
	if code, _ := appel("/agir", gardien.Demande{Defi: d, Preuve: pirate.Signer(d)}); code != 401 {
		t.Errorf("appareil du pirate : %d", code)
	}
	// Même approuvé dans la base du panel, il n'est pas dans la liste du gardien.
	c, _ := appareil.Nouvelle(partiePanel, d, pirate.Enregistrer(d))
	if err := gardien.Approuver(s.dossier, c, "AAAA-AAAA-AAAA-AAAA-AAAA"); err == nil {
		t.Error("empreinte qui ne correspond pas")
	}
	// Une signature du Mac pour la connexion ne sert à aucun geste, et une signature de geste ne sert qu'une fois.
	autre, _ := appareil.Defi()
	d = defi()
	if code, _ := appel("/agir", gardien.Demande{Defi: d, Preuve: mac.Signer(autre)}); code != 401 {
		t.Errorf("signature d'autre chose : %d", code)
	}
	if code, _ := appel("/agir", gardien.Demande{Defi: autre, Preuve: mac.Signer(autre)}); code != 401 {
		t.Errorf("défi inventé : %d", code)
	}
	d = defi()
	bonne := gardien.Demande{Defi: d, Preuve: mac.Signer(d)}
	code, _ := appel("/agir", bonne)
	time.Sleep(1200 * time.Millisecond) // le geste part une seconde après la réponse
	if code != 200 || s.m.liste() != "start reboot.target" {
		t.Errorf("le vrai geste : %d %s", code, s.m.liste())
	}
	if code, _ := appel("/agir", bonne); code != 401 {
		t.Errorf("rejoué : %d", code)
	}
	if code, _ := appel("/defi", map[string]any{"action": gardien.Conteneur, "cible": "resume-front", "commande": "sh"}); code != 400 {
		t.Errorf("champ inconnu : %d", code)
	}
}

func TestSanteEtAlertes(t *testing.T) {
	b, _ := bancVerrou(t)
	admin, _ := b.verrouiller()
	createur := b.inscrire("autre@test.fr")
	createur.refuse(404, "GET", "/api/sante", nil)
	admin.ok("PATCH", "/api/sante", map[string]any{"ajouter": map[string]string{"nom": "Portfolio", "url": "https://portfolio.test/"}})
	for _, u := range []string{"http://x.test/", "https://127.0.0.1/", "https://x.test:8080/", "https://a:b@x.test/", "file:///etc/passwd", "https://localhost/", ""} {
		admin.refuse(400, "PATCH", "/api/sante", map[string]any{"ajouter": map[string]string{"nom": "x", "url": u}})
	}
	b.app.studio.Sante.Voir(t.Context()) // *.test ne mène nulle part : deux échecs de suite = panne
	b.app.studio.Sante.Voir(t.Context())
	var e struct {
		Problemes []struct {
			Titre string
			Grave bool
		}
		Sites []struct {
			Nom  string
			OK   bool
			Mois float64
		}
		Serveur gardien.Etat
		Relais  string
		Alertes bool
	}
	rec := admin.appel("GET", "/api/sante", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if e.Relais != "ok" || !e.Alertes || len(e.Sites) != 2 || e.Sites[1].OK || e.Sites[1].Mois != 0 || len(e.Serveur.Conteneurs) != 3 {
		t.Errorf("%s", rec.Body)
	}
	titres := ""
	for _, p := range e.Problemes {
		titres += p.Titre + "\n"
	}
	for _, x := range []string{"« Portfolio » est en panne", "« fastgames-api » ne tourne pas bien", "3 mises à jour de sécurité", "Un redémarrage est attendu"} {
		if !strings.Contains(titres, x) {
			t.Errorf("%q absent de\n%s", x, titres)
		}
	}
	if strings.Contains(titres, "resume-db") || !e.Problemes[0].Grave {
		t.Errorf("ordre ou contenu : %s", titres)
	}
	admin.ok("PATCH", "/api/sante", map[string]any{"alertes": false})
	admin.ok("PATCH", "/api/sante", map[string]any{"retirer": "https://portfolio.test/"})
	admin.ok("POST", "/api/sante/email", map[string]any{})
	admin.refuse(429, "POST", "/api/sante/email", map[string]any{})
	admin.ok("POST", "/api/moi/sessions/fermer", map[string]any{})
	admin.refuse(401, "GET", "/api/moi", nil)
}

func TestCommandesAppareils(t *testing.T) {
	b, _ := bancVerrou(t)
	admin := b.admin()
	e := admin.ajouter(faux.Nouveau(partiePanel), "MacBook")
	db := filepath.Join(b.data, "accounts.db")
	var out strings.Builder
	for _, a := range [][]string{{"appareils", "-db", db}, {"appareil-montrer", "-db", db, "-empreinte", strings.ToLower(e)}, {"appareil-approuver", "-db", db, "-empreinte", e}} {
		if err := runAccount(a, &out); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(out.String(), "EN ATTENTE") || !strings.Contains(out.String(), "est admis pour \"mael@test.fr\"") {
		t.Error(out.String())
	}
	admin.connecter()
	admin.refuse(403, "GET", "/api/moi", nil)
	if err := runAccount([]string{"appareil-retirer", "-db", db, "-empreinte", e}, &out); err != nil {
		t.Fatal(err)
	}
	admin.connecter()
	admin.ok("GET", "/api/moi", nil) // Mac perdu : le terminal du serveur rouvre la porte
	if err := runAccount([]string{"appareil-approuver", "-db", db, "-empreinte", e}, &out); err == nil {
		t.Error("empreinte retirée encore connue")
	}

}

// bancDemo : le panel d'essai pour un vrai navigateur, avec verrou et faux serveur si CMS_DEMO_VERROU est là.
func bancDemo(t *testing.T, port string) *banc {
	if os.Getenv("CMS_DEMO_VERROU") == "" {
		return nouveauBanc(t, true)
	}
	url := "http://localhost:" + port
	s := nouveauServeur(t, url)
	b := nouveauBancAvec(t, appConfig{local: true, verrouLocal: true, url: url, gardien: s.prise})
	b.gardien = s.dossier
	go b.app.studio.Sante.Veiller(t.Context())
	return b
}
