// Package gardien : le seul programme qui agit sur le serveur pour le panel. Il tourne à part, en administrateur, sans
// réseau, et ne connaît que quelques gestes sans perte (relancer, sauvegarder, lire un journal). Il n'y a ici ni
// suppression, ni restauration, ni commande libre.
//
// Il ne fait pas confiance au panel : chaque geste porte la signature d'un appareil approuvé dans le terminal du serveur,
// que le gardien vérifie lui-même avec sa propre liste. Un panel piraté peut lire l'état du serveur, rien de plus.
package gardien

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
)

// Gestes possibles.
const (
	Sauvegarder   = "sauvegarder"
	RelancerCMS   = "relancer-cms"
	RelancerNginx = "relancer-nginx"
	Conteneur     = "relancer-conteneur"
	MisesAJour    = "mises-a-jour"
	Redemarrer    = "redemarrer"
	Journal       = "journal"
)

// Config vient de /etc/cms-gardien.json, écrit à l'installation et lisible par root seul.
type Config struct {
	URL         string   `json:"url"`         // adresse du panel : l'appareil signe pour elle, pas pour une autre
	Utilisateur string   `json:"utilisateur"` // seul compte système admis sur la prise (celui du panel)
	Conteneurs  []string `json:"conteneurs"`  // conteneurs que le panel peut relancer
	Services    []string `json:"services"`    // services dont l'état est montré
	Sauvegardes string   `json:"sauvegardes"`
}

// Systeme : ce que le gardien peut demander à la machine. Une interface fermée, remplacée dans les tests.
type Systeme interface {
	Mesurer(c Config) Etat
	Demarrer(ctx context.Context, unite string) error  // systemctl start --no-block
	Relancer(ctx context.Context, unite string) error  // systemctl restart
	Recharger(ctx context.Context, unite string) error // systemctl reload : refuse une configuration cassée
	RelancerConteneur(ctx context.Context, nom string) error
	JournalService(ctx context.Context, unite string) (string, error)
	JournalConteneur(ctx context.Context, nom string) (string, error)
}

// Etat est une photo du serveur.
type Etat struct {
	Date        time.Time     `json:"date"`
	Allume      int64         `json:"allume"` // secondes
	Charge      [3]float64    `json:"charge"`
	Coeurs      int           `json:"coeurs"`
	CPU         float64       `json:"cpu"` // %
	Memoire     Jauge         `json:"memoire"`
	Swap        Jauge         `json:"swap"`
	Disque      Jauge         `json:"disque"`
	Services    []Service     `json:"services"`
	Conteneurs  []ConteneurVu `json:"conteneurs"`
	Docker      bool          `json:"docker"`
	Sauvegardes Sauvegardes   `json:"sauvegardes"`
	Certificats []Certificat  `json:"certificats"`
	Paquets     Paquets       `json:"paquets"`
	Historique  []PointMesure `json:"historique,omitempty"`
}

type (
	// Jauge en octets.
	Jauge struct {
		Pris  uint64 `json:"pris"`
		Total uint64 `json:"total"`
	}
	// Service systemd.
	Service struct {
		Nom     string `json:"nom"`
		Etat    string `json:"etat"` // active, failed…
		Depuis  string `json:"depuis,omitempty"`
		Memoire uint64 `json:"memoire,omitempty"`
		Relance int    `json:"relances"`
	}
	// ConteneurVu : un conteneur Docker.
	ConteneurVu struct {
		Nom      string `json:"nom"`
		Etat     string `json:"etat"`  // running, exited…
		Texte    string `json:"texte"` // « Up 3 days (healthy) »
		Relancer bool   `json:"relancer"`
	}
	// Sauvegardes de la nuit.
	Sauvegardes struct {
		Nombre   int        `json:"nombre"`
		Derniere *time.Time `json:"derniere,omitempty"`
		Taille   int64      `json:"taille"`
	}
	// Certificat HTTPS du serveur (derrière Cloudflare).
	Certificat struct {
		Nom string    `json:"nom"`
		Fin time.Time `json:"fin"`
	}
	// Paquets à mettre à jour.
	Paquets struct {
		Total      int  `json:"total"`
		Securite   int  `json:"securite"`
		Redemarrer bool `json:"redemarrer"`
	}
	// PointMesure : une mesure toutes les 5 minutes, gardée 24 h.
	PointMesure struct {
		T       int64 `json:"t"`
		CPU     int   `json:"cpu"`
		Memoire int   `json:"mem"`
		Disque  int   `json:"disque"`
	}
)

const (
	pasMesure    = time.Minute
	pasPoint     = 5 * time.Minute
	pointsGardes = 24 * 12
	dureeDefi    = 2 * time.Minute
	maxDefis     = 20
	pauseGestes  = 5 * time.Second // entre deux gestes : un bouton coincé ne relance pas en boucle
	fichierCles  = "appareils.json"
	fichierPts   = "mesures.json"
	maxCorps     = 16 << 10
)

// NomConteneur : ce que Docker accepte comme nom, rien d'autre.
var NomConteneur = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

type attente struct {
	action, cible string
	expire        time.Time
}

// Gardien répond sur une prise locale (/run/cms-gardien.sock).
type Gardien struct {
	conf    Config
	partie  appareil.Partie
	dossier string // /var/lib/cms-gardien, à root seul
	sys     Systeme
	now     func() time.Time

	mu      sync.Mutex
	defis   map[string]attente
	dernier time.Time
	etat    Etat
	points  []PointMesure
}

// Nouveau prépare le gardien.
func Nouveau(conf Config, dossier string, sys Systeme) (*Gardien, error) {
	p, ok := appareil.PartieDe(conf.URL)
	if !ok {
		return nil, fmt.Errorf("url du panel invalide : %q", conf.URL)
	}
	g := &Gardien{conf: conf, partie: p, dossier: dossier, sys: sys, now: time.Now, defis: map[string]attente{}}
	if raw, err := os.ReadFile(filepath.Join(dossier, fichierPts)); err == nil {
		_ = json.Unmarshal(raw, &g.points)
	}
	return g, nil
}

// Veiller mesure la machine toutes les minutes, jusqu'à la fin de ctx.
func (g *Gardien) Veiller(ctx context.Context) {
	t := time.NewTicker(pasMesure)
	defer t.Stop()
	for {
		g.mesurer()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func pour100(j Jauge) int {
	if j.Total == 0 {
		return 0
	}
	return int(j.Pris * 100 / j.Total)
}

func (g *Gardien) mesurer() {
	e := g.sys.Mesurer(g.conf)
	for i, c := range e.Conteneurs {
		e.Conteneurs[i].Relancer = slices.Contains(g.conf.Conteneurs, c.Nom)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.etat = e
	if n := len(g.points); n > 0 && e.Date.Unix()-g.points[n-1].T < int64(pasPoint/time.Second)-5 {
		return
	}
	g.points = append(g.points, PointMesure{e.Date.Unix(), int(e.CPU), pour100(e.Memoire), pour100(e.Disque)})
	limite := e.Date.Add(-pointsGardes * pasPoint).Unix()
	for len(g.points) > 0 && (g.points[0].T < limite || len(g.points) > pointsGardes) {
		g.points = g.points[1:]
	}
	raw, _ := json.Marshal(g.points)
	if err := ecrire(filepath.Join(g.dossier, fichierPts), raw); err != nil {
		log.Printf("gardien : mesures : %v", err)
	}
}

func ecrire(p string, raw []byte) error {
	if err := os.WriteFile(p+".neuf", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".neuf", p)
}

// ——— Appareils approuvés : la liste du gardien, écrite seulement par « cms-appareil » (root) ———

func lireCles(dossier string) ([]appareil.Cle, error) {
	raw, err := os.ReadFile(filepath.Join(dossier, fichierCles))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var l []appareil.Cle
	return l, json.Unmarshal(raw, &l)
}

// Approuver ajoute une clé, si elle correspond bien à l'empreinte tapée dans le terminal.
func Approuver(dossier string, c appareil.Cle, empreinte string) error {
	if appareil.Empreinte(c.SPKI) != empreinte || c.ID == "" {
		return errors.New("la clé ne correspond pas à cette empreinte")
	}
	l, err := lireCles(dossier)
	if err != nil {
		return err
	}
	c.Empreinte, c.Compteur = empreinte, 0
	l = append(slices.DeleteFunc(l, func(x appareil.Cle) bool { return x.ID == c.ID || x.Empreinte == empreinte }), c)
	return ecrireCles(dossier, l)
}

// Retirer oublie une clé.
func Retirer(dossier, empreinte string) error {
	l, err := lireCles(dossier)
	if err != nil {
		return err
	}
	return ecrireCles(dossier, slices.DeleteFunc(l, func(x appareil.Cle) bool { return x.Empreinte == empreinte }))
}

func ecrireCles(dossier string, l []appareil.Cle) error {
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return ecrire(filepath.Join(dossier, fichierCles), raw)
}

// ——— Demandes du panel ———

// Demande : le défi reçu, et la signature de l'appareil.
type Demande struct {
	Defi   string          `json:"defi"`
	Preuve appareil.Preuve `json:"preuve"`
}

type refus struct {
	code int
	msg  string
}

func (r refus) Error() string { return r.msg }

func (g *Gardien) permis(action, cible string) bool {
	switch action {
	case Sauvegarder, RelancerCMS, RelancerNginx, MisesAJour, Redemarrer:
		return cible == ""
	case Conteneur:
		return NomConteneur.MatchString(cible) && slices.Contains(g.conf.Conteneurs, cible)
	case Journal:
		return cible == "cms" || cible == "nginx" || cible == "gardien" || cible == "sauvegarde" || (NomConteneur.MatchString(cible) && slices.Contains(g.conf.Conteneurs, cible))
	}
	return false
}

// defi lie un nombre neuf au geste demandé : la signature ne vaut que pour lui, une fois.
func (g *Gardien) defi(action, cible string) (string, error) {
	if !g.permis(action, cible) {
		return "", refus{http.StatusForbidden, "Ce geste n'est pas permis depuis le panel."}
	}
	n, err := appareil.Defi()
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for k, v := range g.defis {
		if now.After(v.expire) {
			delete(g.defis, k)
		}
	}
	if len(g.defis) >= maxDefis {
		return "", refus{http.StatusTooManyRequests, "Trop de demandes en attente. Réessayez dans deux minutes."}
	}
	g.defis[n] = attente{action, cible, now.Add(dureeDefi)}
	return n, nil
}

// verifier contrôle la signature avec la liste du gardien, et consomme le défi quoi qu'il arrive.
func (g *Gardien) verifier(d Demande) (attente, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a, ok := g.defis[d.Defi]
	delete(g.defis, d.Defi)
	if !ok || g.now().After(a.expire) {
		return attente{}, refus{http.StatusUnauthorized, "La demande a expiré. Recommencez."}
	}
	l, err := lireCles(g.dossier)
	if err != nil {
		return attente{}, err
	}
	for i, c := range l {
		if c.ID != d.Preuve.ID {
			continue
		}
		n, err := c.Verifier(g.partie, d.Defi, d.Preuve)
		if err != nil {
			break
		}
		if l[i].Compteur != n {
			l[i].Compteur = n
			if err := ecrireCles(g.dossier, l); err != nil {
				return attente{}, err
			}
		}
		if a.action != Journal {
			if g.now().Sub(g.dernier) < pauseGestes {
				return attente{}, refus{http.StatusTooManyRequests, "Une action vient de partir. Attendez quelques secondes."}
			}
			g.dernier = g.now()
		}
		return a, nil
	}
	return attente{}, refus{http.StatusUnauthorized, "Le serveur ne reconnaît pas cet appareil. Approuvez-le avec « cms-appareil » dans le terminal."}
}

// apres laisse partir la réponse avant d'arrêter celui qui la porte (le panel, ou toute la machine).
func (g *Gardien) apres(f func(context.Context) error) {
	go func() {
		time.Sleep(time.Second)
		if err := f(context.Background()); err != nil {
			log.Printf("gardien : %v", err)
		}
	}()
}

var journaux = map[string]string{"cms": "cms-panel.service", "nginx": "nginx.service", "gardien": "cms-gardien.service", "sauvegarde": "cms-sauvegarde.service"}

func (g *Gardien) agir(ctx context.Context, a attente) (message, texte string, err error) {
	switch a.action {
	case Sauvegarder:
		return "Sauvegarde lancée. Elle apparaît ici dans une minute.", "", g.sys.Demarrer(ctx, "cms-sauvegarde.service")
	case RelancerCMS:
		g.apres(func(ctx context.Context) error { return g.sys.Relancer(ctx, "cms-panel.service") })
		return "Le CMS redémarre. Il revient dans quelques secondes.", "", nil
	case RelancerNginx:
		if err := g.sys.Recharger(ctx, "nginx.service"); err != nil {
			log.Printf("gardien : %v", err)
			return "", "", refus{http.StatusConflict, "Nginx refuse sa nouvelle configuration et garde l'ancienne : rien n'est coupé. Dans le terminal : sudo nginx -t"}
		}
		return "Nginx a relu sa configuration.", "", nil
	case Conteneur:
		return "« " + a.cible + " » est relancé.", "", g.sys.RelancerConteneur(ctx, a.cible)
	case MisesAJour:
		return "Les mises à jour de sécurité s'installent en arrière-plan.", "", g.sys.Demarrer(ctx, "apt-daily-upgrade.service")
	case Redemarrer:
		g.apres(func(ctx context.Context) error { return g.sys.Demarrer(ctx, "reboot.target") })
		return "Le serveur redémarre. Comptez deux à trois minutes.", "", nil
	case Journal:
		if u, ok := journaux[a.cible]; ok {
			texte, err = g.sys.JournalService(ctx, u)
		} else {
			texte, err = g.sys.JournalConteneur(ctx, a.cible)
		}
		return "", Masquer(texte), err
	}
	return "", "", refus{http.StatusForbidden, "Geste inconnu."}
}

var (
	secret  = regexp.MustCompile(`(?i)((?:pass(?:word|wd|phrase)?|pwd|mot[ _-]?de[ _-]?passe|secret|token|jeton|key|authorization|bearer|code(?: de)?(?: connexion| confirmation| d'activation)?)[\w-]*["']?\s*[:= ]\s*["']?(?:bearer |basic )?)[^\s"',;]{4,}`)
	cookies = regexp.MustCompile(`(?im)((?:set-)?cookie["']?\s*[:=]).*$`)
	prefixe = regexp.MustCompile(`\b(?:gh[pousr]_|github_pat_|sk-|xox[abpr]-|AKIA|eyJ)[\w.-]{8,}`)
	dansURL = regexp.MustCompile(`(://[^/\s:@]*:)\S*@`)
)

// Masquer cache ce qui ressemble à un secret dans un journal.
func Masquer(s string) string {
	s = cookies.ReplaceAllString(dansURL.ReplaceAllString(s, "${1}[masqué]@"), "${1} [masqué]")
	return secret.ReplaceAllString(prefixe.ReplaceAllString(s, "[masqué]"), "${1}[masqué]")
}

// Routes : trois, et c'est tout.
func (g *Gardien) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /etat", func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		e := g.etat
		e.Historique = slices.Clone(g.points)
		g.mu.Unlock()
		repondre(w, http.StatusOK, e)
	})
	mux.HandleFunc("POST /defi", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Action, Cible string }
		if !lire(w, r, &in) {
			return
		}
		n, err := g.defi(in.Action, in.Cible)
		if err != nil {
			echec(w, err)
			return
		}
		repondre(w, http.StatusOK, map[string]string{"defi": n, "domaine": g.partie.ID})
	})
	mux.HandleFunc("POST /agir", func(w http.ResponseWriter, r *http.Request) {
		var in Demande
		if !lire(w, r, &in) {
			return
		}
		a, err := g.verifier(in)
		if err != nil {
			log.Printf("gardien : refus : %v", err)
			echec(w, err)
			return
		}
		log.Printf("gardien : %s %s", a.action, a.cible)
		msg, texte, err := g.agir(r.Context(), a)
		if err != nil {
			echec(w, err)
			return
		}
		repondre(w, http.StatusOK, map[string]string{"action": a.action, "cible": a.cible, "message": msg, "texte": texte})
	})
	return mux
}

func lire(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCorps))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil {
		repondre(w, http.StatusBadRequest, map[string]string{"message": "Demande illisible."})
		return false
	}
	return true
}

func echec(w http.ResponseWriter, err error) {
	var r refus
	if errors.As(err, &r) {
		repondre(w, r.code, map[string]string{"message": r.msg})
		return
	}
	log.Printf("gardien : %v", err)
	repondre(w, http.StatusInternalServerError, map[string]string{"message": "Le serveur n'a pas pu le faire. Le détail est dans le journal du gardien."})
}

func repondre(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
