// Package sante surveille les sites (depuis le panel) et le serveur (par le gardien), et prévient quand ça se dégrade.
package sante

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/gardien"
)

const (
	pasSites     = 5 * time.Minute
	pasServeur   = time.Minute
	attenteSite  = 12 * time.Second
	lent         = 3000 // ms
	maxPage      = 256 << 10
	rappel       = 24 * time.Hour // un problème qui dure est rappelé une fois par jour
	etatPerime   = 5 * time.Minute
	reprise      = 12 * time.Minute // après un démarrage, le temps de revoir chaque site deux fois : rien n'est dit « réglé » avant
	reglageEnvoi = "sante.envois"
	agent        = "Etabli-sante/1.8 (surveillance de ses propres sites)"
)

// Site à surveiller.
type Site struct {
	Nom string `json:"nom"`
	URL string `json:"url"`
	// Ajoute : ajouté à la main sur la page « Santé », donc retirable.
	Ajoute bool `json:"ajoute,omitempty"`
}

// VuSite : dernière réponse et passé d'un site.
type VuSite struct {
	Site
	Vu     *time.Time `json:"vu,omitempty"`
	OK     bool       `json:"ok"`
	Code   int        `json:"code,omitempty"`
	MS     int        `json:"ms"`
	Erreur string     `json:"erreur,omitempty"`
	Certif *time.Time `json:"certificat,omitempty"`
	// Heures : 24 cases, de la plus ancienne à maintenant. -1 = pas mesuré, sinon % de réponses.
	Heures [24]int `json:"heures"`
	// Mois : % de réponses sur 30 jours, -1 si inconnu.
	Mois   float64 `json:"mois"`
	echecs int
}

// Probleme est une phrase et ce qu'on peut y faire.
type Probleme struct {
	Cle    string `json:"cle"`
	Grave  bool   `json:"grave"`
	Titre  string `json:"titre"`
	Quoi   string `json:"quoi"`
	Action string `json:"action,omitempty"` // geste proposé sur la page
	Cible  string `json:"cible,omitempty"`
}

// Etat : tout ce que montre la page.
type Etat struct {
	Problemes []Probleme    `json:"problemes"`
	Sites     []VuSite      `json:"sites"`
	Serveur   *gardien.Etat `json:"serveur,omitempty"`
	Relais    string        `json:"relais"` // ok, absent ou muet
	Alertes   bool          `json:"alertes"`
	Version   string        `json:"version"`
	Demarre   time.Time     `json:"demarre"`
}

// Config assemble le service.
type Config struct {
	Comptes *accounts.Store
	Sites   func(ctx context.Context) []Site
	Envoyer func(sujet, texte string) error // aux administrateurs
	Alertes func(ctx context.Context) bool
	Gardien string // prise du gardien ; vide = pas installé
	Version string
	client  *http.Client // tests
}

// Service garde le dernier état en mémoire.
type Service struct {
	Config
	relais  *http.Client
	demarre time.Time
	now     func() time.Time

	mu      sync.Mutex
	vus     map[string]*VuSite
	serveur *gardien.Etat
	muet    bool
	suivi   map[string]*envoi
}

type envoi struct {
	Titre  string    `json:"titre"`
	Vu     int       `json:"-"` // passages de suite où il est là
	Absent int       `json:"-"` // passages de suite où il n'y est plus
	Envoye time.Time `json:"envoye"`
}

// New prépare la surveillance ; Veiller la lance.
func New(c Config) *Service {
	s := &Service{Config: c, now: time.Now, vus: map[string]*VuSite{}, suivi: map[string]*envoi{}}
	s.demarre = s.now().UTC()
	if s.client == nil {
		s.client = clientPublic()
	}
	if c.Gardien != "" {
		s.relais = &http.Client{Timeout: 50 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", c.Gardien)
		}}}
	}
	if v, ok, _ := c.Comptes.Setting(context.Background(), reglageEnvoi); ok {
		_ = json.Unmarshal([]byte(v), &s.suivi)
	}
	return s
}

// ErrPrive : adresse interne, jamais jointe (le panel ne sert pas à explorer le réseau du serveur).
var ErrPrive = errors.New("adresse interne")

func publique(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a) && !netip.MustParsePrefix("169.254.0.0/16").Contains(a)
}

// clientPublic ne joint que des adresses publiques : le contrôle porte sur l'adresse réellement appelée, redirections comprises.
func clientPublic() *http.Client {
	d := &net.Dialer{Timeout: 6 * time.Second, Control: func(_, adresse string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(adresse)
		if err != nil || !publique(ap.Addr()) {
			return ErrPrive
		}
		return nil
	}}
	return &http.Client{Timeout: attenteSite, Transport: &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true, TLSHandshakeTimeout: 6 * time.Second},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 || r.URL.Scheme != "https" {
				return errors.New("redirection refusée")
			}
			return nil
		}}
}

// AdresseValide n'accepte que https://domaine/chemin.
func AdresseValide(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !strings.Contains(u.Hostname(), ".") || len(s) > 200 || u.Fragment != "" {
		return "", false
	}
	if _, err := netip.ParseAddr(u.Hostname()); err == nil {
		return "", false
	}
	return u.String(), true
}

// Veiller tourne jusqu'à la fin de ctx.
func (s *Service) Veiller(ctx context.Context) {
	t := time.NewTicker(pasServeur)
	defer t.Stop()
	var sites time.Time
	for {
		s.voirServeur(ctx)
		if s.now().Sub(sites) >= pasSites-time.Second {
			sites = s.now()
			s.voirSites(ctx)
		}
		s.prevenir(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) voirServeur(ctx context.Context) {
	if s.relais == nil {
		return
	}
	var e gardien.Etat
	err := s.appeler(ctx, http.MethodGet, "/etat", nil, &e)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.muet = err != nil; err == nil && !e.Date.IsZero() {
		s.serveur = &e
	}
}

// ErrRelais porte le message du gardien.
type ErrRelais struct {
	Code    int
	Message string
}

func (e ErrRelais) Error() string { return e.Message }

func (s *Service) appeler(ctx context.Context, methode, chemin string, corps, reponse any) error {
	if s.relais == nil {
		return ErrRelais{http.StatusConflict, "Le gardien du serveur n'est pas installé."}
	}
	raw, err := json.Marshal(corps)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, methode, "http://gardien"+chemin, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	res, err := s.relais.Do(req)
	if err != nil {
		log.Printf("santé : gardien : %v", err)
		return ErrRelais{http.StatusBadGateway, "Le gardien du serveur ne répond pas."}
	}
	defer res.Body.Close()
	dec := json.NewDecoder(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		var m struct{ Message string }
		_ = dec.Decode(&m)
		return ErrRelais{res.StatusCode, m.Message}
	}
	return dec.Decode(reponse)
}

// Defi demande au gardien de quoi signer un geste.
func (s *Service) Defi(ctx context.Context, action, cible string) (out struct{ Defi, Domaine string }, err error) {
	err = s.appeler(ctx, http.MethodPost, "/defi", map[string]string{"action": action, "cible": cible}, &out)
	return out, err
}

// Resultat d'un geste.
type Resultat struct {
	Action  string `json:"action"`
	Cible   string `json:"cible"`
	Message string `json:"message"`
	Texte   string `json:"texte"`
}

// Agir transmet la signature. C'est le gardien qui la vérifie, pas le panel.
func (s *Service) Agir(ctx context.Context, d gardien.Demande) (out Resultat, err error) {
	err = s.appeler(ctx, http.MethodPost, "/agir", d, &out)
	return out, err
}

// ——— Sites ———

func (s *Service) voirSites(ctx context.Context) {
	liste := s.Sites(ctx)
	place := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, site := range liste {
		wg.Add(1)
		place <- struct{}{}
		go func() {
			defer func() { <-place; wg.Done() }()
			s.voir(ctx, site)
		}()
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	for u := range s.vus {
		if !slices.ContainsFunc(liste, func(x Site) bool { return x.URL == u }) {
			delete(s.vus, u)
		}
	}
}

// Voir vérifie un site tout de suite (bouton « Vérifier maintenant »).
func (s *Service) Voir(ctx context.Context) { s.voirSites(ctx); s.voirServeur(ctx) }

func (s *Service) voir(ctx context.Context, site Site) {
	v := VuSite{Site: site}
	debut := s.now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site.URL, nil)
	if err == nil {
		req.Header.Set("User-Agent", agent)
		var res *http.Response
		if res, err = s.client.Do(req); err == nil {
			_, err = io.Copy(io.Discard, io.LimitReader(res.Body, maxPage))
			res.Body.Close()
			v.Code = res.StatusCode
			if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
				t := res.TLS.PeerCertificates[0].NotAfter.UTC()
				v.Certif = &t
			}
		}
	}
	if ctx.Err() != nil {
		return // vérification abandonnée (page quittée, panel qui s'arrête) : le site n'y est pour rien
	}
	fin := s.now().UTC()
	v.Vu, v.MS = &fin, int(fin.Sub(debut).Milliseconds())
	v.OK = err == nil && v.Code < 400
	switch {
	case err != nil:
		v.Erreur = expliquer(err)
	case !v.OK:
		v.Erreur = fmt.Sprintf("Il répond par une erreur (%d).", v.Code)
	}
	s.mu.Lock()
	if avant := s.vus[site.URL]; avant != nil && !v.OK {
		v.echecs = avant.echecs + 1
	} else if !v.OK {
		v.echecs = 1
	}
	s.vus[site.URL] = &v
	s.mu.Unlock()
	if err := s.Comptes.Mesurer(ctx, site.URL, v.OK, v.MS); err != nil {
		log.Printf("santé : mesure : %v", err)
	}
}

func expliquer(err error) string {
	var dns *net.DNSError
	var ue *url.Error
	switch {
	case errors.Is(err, ErrPrive):
		return "Cette adresse mène à un réseau interne : elle n'est pas vérifiée."
	case errors.As(err, &dns):
		return "Son nom de domaine ne mène nulle part."
	case errors.As(err, &ue) && ue.Timeout():
		return "Il ne répond pas à temps."
	case strings.Contains(err.Error(), "certificate") || strings.Contains(err.Error(), "tls:"):
		return "Son certificat HTTPS pose problème."
	}
	return "Il ne répond pas."
}

// ——— État complet ———

// Lire assemble la page.
func (s *Service) Lire(ctx context.Context) (Etat, error) {
	mesures, err := s.Comptes.Mesures(ctx)
	if err != nil {
		return Etat{}, err
	}
	liste := s.Sites(ctx)
	e := Etat{Sites: []VuSite{}, Relais: "absent", Alertes: s.Alertes(ctx), Version: s.Version, Demarre: s.demarre}
	s.mu.Lock()
	defer s.mu.Unlock()
	debut := s.now().UTC().Truncate(time.Hour).Add(-23 * time.Hour)
	for _, site := range liste {
		v := VuSite{Site: site, Mois: -1}
		if vu := s.vus[site.URL]; vu != nil {
			v = *vu
			v.Site, v.Mois = site, -1
		}
		for i := range v.Heures {
			v.Heures[i] = -1
		}
		ok, total := 0, 0
		for _, m := range mesures {
			if m.URL != site.URL || m.Total == 0 {
				continue
			}
			ok, total = ok+m.OK, total+m.Total
			if t, err := time.Parse("2006-01-02T15", m.Heure); err == nil && !t.Before(debut) {
				if i := int(t.Sub(debut) / time.Hour); i < 24 {
					v.Heures[i] = m.OK * 100 / m.Total
				}
			}
		}
		if total > 0 {
			v.Mois = math.Floor(float64(ok)*1000/float64(total)) / 10
		}
		e.Sites = append(e.Sites, v)
	}
	if s.relais != nil {
		e.Relais, e.Serveur = "ok", s.serveur
		if s.muet || s.serveur == nil || s.now().Sub(s.serveur.Date) > etatPerime {
			e.Relais = "muet"
		}
	}
	e.Problemes = s.problemes()
	return e, nil
}

func jours(t time.Time, now time.Time) int { return int(t.Sub(now).Hours() / 24) }

// problemes : seulement ce qui demande de faire quelque chose. Le verrou doit être pris.
func (s *Service) problemes() []Probleme {
	out, now := []Probleme{}, s.now()
	urls := make([]string, 0, len(s.vus))
	for u := range s.vus {
		urls = append(urls, u)
	}
	slices.Sort(urls)
	for _, u := range urls {
		switch v := s.vus[u]; {
		case v.echecs >= 2:
			out = append(out, Probleme{Cle: "site " + u, Grave: true, Titre: "« " + v.Nom + " » est en panne", Quoi: v.Erreur + " Regardez d'abord s'il tourne, plus bas, puis relancez-le."})
		case v.OK && v.MS > lent:
			out = append(out, Probleme{Cle: "lent " + u, Titre: "« " + v.Nom + " » est lent", Quoi: fmt.Sprintf("%.1f secondes pour répondre.", float64(v.MS)/1000)})
		}
		if v := s.vus[u]; v.Certif != nil && jours(*v.Certif, now) < 7 {
			out = append(out, Probleme{Cle: "https " + u, Grave: true, Titre: "Le HTTPS de « " + v.Nom + " » expire bientôt", Quoi: fmt.Sprintf("Il reste %d jours.", jours(*v.Certif, now))})
		}
	}
	if s.relais == nil {
		return out
	}
	if s.muet || s.serveur == nil || now.Sub(s.serveur.Date) > etatPerime {
		return append(out, Probleme{Cle: "gardien", Grave: true, Titre: "Le gardien du serveur ne répond pas", Quoi: "L'état du serveur n'est plus à jour. Dans le terminal : sudo systemctl status cms-gardien"})
	}
	e := s.serveur
	part := func(j gardien.Jauge) uint64 {
		if j.Total == 0 {
			return 0
		}
		return j.Pris * 100 / j.Total
	}
	if p := part(e.Disque); p >= 80 {
		out = append(out, Probleme{Cle: "disque", Grave: p >= 90, Titre: fmt.Sprintf("Le disque est plein à %d %%", p), Quoi: "À faire dans le terminal : supprimer de vieilles images Docker ou de vieux fichiers. Le panel ne supprime rien."})
	}
	if p := part(e.Memoire); p >= 92 {
		out = append(out, Probleme{Cle: "memoire", Grave: p >= 96, Titre: fmt.Sprintf("La mémoire est pleine à %d %%", p), Quoi: "Relancer le conteneur le plus gourmand la libère."})
	}
	for _, x := range e.Services {
		if x.Etat != "active" && x.Etat != "absent" && x.Etat != "inconnu" && x.Etat != "activating" && x.Etat != "reloading" {
			p := Probleme{Cle: "service " + x.Nom, Grave: true, Titre: "Le service « " + strings.TrimSuffix(x.Nom, ".service") + " » est arrêté", Quoi: "Regardez son journal."}
			out = append(out, p)
		}
	}
	for _, c := range e.Conteneurs {
		if c.Relancer && (c.Etat != "running" || strings.Contains(c.Texte, "ne répond pas")) {
			out = append(out, Probleme{Cle: "conteneur " + c.Nom, Grave: true, Titre: "« " + c.Nom + " » ne tourne pas bien", Quoi: "Il est " + c.Texte + ".", Action: gardien.Conteneur, Cible: c.Nom})
		}
	}
	if d := e.Sauvegardes.Derniere; d == nil || now.Sub(*d) > 50*time.Hour {
		out = append(out, Probleme{Cle: "sauvegarde", Grave: true, Titre: "Pas de sauvegarde récente", Quoi: "La dernière devrait dater de la nuit.", Action: gardien.Sauvegarder})
	}
	for _, c := range e.Certificats {
		if n := jours(c.Fin, now); n < 14 {
			out = append(out, Probleme{Cle: "certificat " + c.Nom, Grave: n < 5, Titre: "Le certificat « " + c.Nom + " » expire bientôt", Quoi: fmt.Sprintf("Il reste %d jours. Dans le terminal : sudo certbot renew", max(n, 0))})
		}
	}
	if e.Paquets.Securite > 0 {
		out = append(out, Probleme{Cle: "securite", Titre: fmt.Sprintf("%d mises à jour de sécurité à installer", e.Paquets.Securite), Quoi: "Ubuntu les installe d'habitude tout seul la nuit.", Action: gardien.MisesAJour})
	}
	if e.Paquets.Redemarrer {
		out = append(out, Probleme{Cle: "redemarrage", Titre: "Un redémarrage est attendu", Quoi: "Une mise à jour ne prendra effet qu'après. Tous les sites sont coupés deux à trois minutes.", Action: gardien.Redemarrer})
	}
	slices.SortStableFunc(out, func(a, b Probleme) int {
		if a.Grave == b.Grave {
			return 0
		}
		if a.Grave {
			return -1
		}
		return 1
	})
	return out
}

// duSite : problème vu par le panel lui-même. Les autres viennent du gardien, et ne bougent plus tant qu'il se tait.
func duSite(cle string) bool {
	return cle == "gardien" || strings.HasPrefix(cle, "site ") || strings.HasPrefix(cle, "lent ") || strings.HasPrefix(cle, "https ")
}

// prevenir envoie un email par problème grave confirmé (deux passages de suite), un rappel par jour, et la fin. Rien n'est
// tenu pour envoyé avant de l'être : si l'email ne part pas, il repart au passage suivant.
func (s *Service) prevenir(ctx context.Context) {
	if !s.Alertes(ctx) {
		return
	}
	var neufs, finis []string // clés
	textes := map[string]string{}
	s.mu.Lock()
	now, vus, muet := s.now().UTC(), map[string]bool{}, false
	for _, p := range s.problemes() {
		if !p.Grave {
			continue
		}
		vus[p.Cle], muet = true, muet || p.Cle == "gardien"
		x := s.suivi[p.Cle]
		if x == nil {
			x = &envoi{}
			s.suivi[p.Cle] = x
		}
		x.Titre, x.Vu, x.Absent = p.Titre, x.Vu+1, 0
		if x.Vu >= 2 && now.Sub(x.Envoye) > rappel {
			neufs, textes[p.Cle] = append(neufs, p.Cle), p.Titre+"\n"+p.Quoi
		}
	}
	for k, x := range s.suivi {
		if vus[k] || (muet && !duSite(k)) {
			continue
		}
		x.Vu, x.Absent = 0, x.Absent+1
		switch {
		case x.Envoye.IsZero():
			delete(s.suivi, k)
		case x.Absent >= 2 && now.Sub(s.demarre) > reprise:
			finis, textes[k] = append(finis, k), x.Titre
		}
	}
	s.mu.Unlock()
	if len(neufs) == 0 && len(finis) == 0 {
		return
	}
	slices.Sort(finis)
	sujet, texte := "", ""
	if len(neufs) > 0 {
		premier, _, _ := strings.Cut(textes[neufs[0]], "\n")
		sujet = "À regarder : " + premier
		for _, k := range neufs {
			texte += textes[k] + "\n\n"
		}
	} else {
		sujet = "Réglé : " + textes[finis[0]]
	}
	if len(finis) > 0 {
		texte += "C'est réglé :\n"
		for _, k := range finis {
			texte += "- " + textes[k] + "\n"
		}
		texte += "\n"
	}
	if err := s.Envoyer(sujet, texte+"Le détail est sur la page « Santé » du panel. Les alertes s'y coupent aussi.\n"); err != nil {
		log.Printf("santé : alerte non envoyée, nouvel essai dans une minute : %v", err)
		return
	}
	s.mu.Lock()
	for _, k := range neufs {
		if x := s.suivi[k]; x != nil {
			x.Envoye = now
		}
	}
	for _, k := range finis {
		delete(s.suivi, k)
	}
	raw, _ := json.Marshal(s.suivi)
	s.mu.Unlock()
	if err := s.Comptes.SetSetting(ctx, reglageEnvoi, string(raw)); err != nil {
		log.Printf("santé : %v", err)
	}
}
