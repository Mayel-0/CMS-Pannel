package studio

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

// Verrou d'appareil : dès qu'un compte a un appareil approuvé, sa session n'ouvre rien tant que cet appareil n'a pas
// signé. Une clé volée, une boîte mail piratée ou un cookie copié ne suffisent plus, même ensemble.

const (
	besoinAppareil = "appareil"
	preuveValable  = time.Hour       // au-delà, l'appareil est redemandé
	preuveFraiche  = 5 * time.Minute // comptes, clés, serveur : preuve toute récente
	dureeDefi      = 2 * time.Minute
	dureeAjout     = 10 * time.Minute // le temps de recevoir un code par email entre les deux
	maxDefis       = 200
	routeDefi      = "/api/appareils/defi"
	routeOuvrir    = "/api/appareils/ouvrir"
)

// PreuveAppareil est tenue par auth.Handler, avec les sessions.
type PreuveAppareil interface {
	// ProveDevice change le cookie de session et renvoie le nouveau jeton CSRF.
	ProveDevice(w http.ResponseWriter, r *http.Request) (csrf string, err error)
	DeviceProven(r *http.Request, d time.Duration) bool
}

type defi struct {
	email, jeton, usage string
	expire              time.Time
}

// defis : à usage unique, liés au compte, à la session et à l'usage qui les a demandés.
type defis struct {
	mu  sync.Mutex
	m   map[string]defi
	vus map[string]time.Time
}

// premier est vrai une fois par durée et par clé. Au-delà, un journal ou une boîte mail serait noyé.
func (d *defis) premier(cle string, now time.Time, duree time.Duration) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now.Before(d.vus[cle].Add(duree)) {
		return false
	}
	d.vus[cle] = now
	return true
}

func (d *defis) creer(now time.Time, email, jeton, usage string) (string, error) {
	n, err := appareil.Defi()
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for k, v := range d.m {
		if now.After(v.expire) || (v.jeton == jeton && v.usage == usage) {
			delete(d.m, k)
		}
	}
	if len(d.m) >= maxDefis {
		return "", errOccupe
	}
	duree := dureeDefi
	if usage == "ajouter" {
		duree = dureeAjout
	}
	d.m[n] = defi{email, jeton, usage, now.Add(duree)}
	return n, nil
}

func (d *defis) prendre(now time.Time, n, email, jeton, usage string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[n]
	delete(d.m, n)
	return ok && now.Before(v.expire) && v.email == email && v.jeton == jeton && v.usage == usage
}

func (s *Service) partie() (appareil.Partie, bool) {
	if s.Appareils == nil {
		return appareil.Partie{}, false
	}
	return appareil.PartieDe(s.URL)
}

// verrouille : en cas de doute (base illisible), le compte est tenu pour verrouillé.
func (s *Service) verrouille(ctx context.Context, email string) bool {
	if s.Appareils == nil {
		return false
	}
	oui, err := s.Comptes.Verrouille(ctx, email)
	if err != nil {
		log.Printf("studio : verrou : %v", err)
		return true
	}
	return oui
}

// Verrou est branché sur toutes les routes protégées (auth.Handler.SetGate). Restent ouvertes : savoir qu'on est connecté,
// se déconnecter, prouver son appareil, et les images déjà affichées dans l'aperçu.
func (s *Service) Verrou(r *http.Request, sess auth.Session) string {
	switch p := r.URL.Path; {
	case p == "/api/session" || p == "/api/logout" || p == routeDefi || p == routeOuvrir:
		return ""
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/api/uploads/"):
		return ""
	}
	if !s.verrouille(r.Context(), sess.Identity.Email) || s.Appareils.DeviceProven(r, preuveValable) {
		return ""
	}
	return besoinAppareil
}

type appareilVu struct {
	Nom       string     `json:"nom"`
	Empreinte string     `json:"empreinte"`
	Synchro   bool       `json:"synchro"`
	Cree      time.Time  `json:"cree"`
	Approuve  *time.Time `json:"approuve,omitempty"`
	Vu        *time.Time `json:"vu,omitempty"`
}

func (s *Service) listeAppareils(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	_, possible := s.partie()
	l, err := s.Comptes.Appareils(r.Context(), acc.Email)
	if err != nil {
		echec(w, "appareils", err)
		return
	}
	out := make([]appareilVu, 0, len(l))
	for _, a := range l {
		out = append(out, appareilVu{a.Nom, a.Empreinte, a.Synchro, a.Cree, a.Approuve, a.Vu})
	}
	repondre(w, http.StatusOK, map[string]any{"possible": possible, "verrou": s.verrouille(r.Context(), acc.Email), "appareils": out})
}

// nouveauDefi donne de quoi appeler navigator.credentials : « ajouter » un appareil, ou « ouvrir » la session.
func (s *Service) nouveauDefi(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in struct {
		Usage string `json:"usage"`
	}
	if !lire(w, r, &in) {
		return
	}
	p, ok := s.partie()
	if !ok || (in.Usage != "ajouter" && in.Usage != "ouvrir") {
		erreur(w, http.StatusConflict, "Le verrou d'appareil n'est pas disponible ici.")
		return
	}
	sess, _ := auth.SessionFrom(r)
	n, err := s.defis.creer(s.now(), acc.Email, sess.Token, in.Usage)
	if err != nil {
		echec(w, "défi", err)
		return
	}
	l, err := s.Comptes.Appareils(r.Context(), acc.Email)
	if err != nil {
		echec(w, "appareils", err)
		return
	}
	ids := []string{}
	for _, a := range l {
		if a.Approuve != nil {
			ids = append(ids, a.ID)
		}
	}
	repondre(w, http.StatusOK, map[string]any{"defi": n, "domaine": p.ID, "ids": ids})
}

type demandePreuve struct {
	Defi   string          `json:"defi"`
	Nom    string          `json:"nom"`
	Preuve appareil.Preuve `json:"preuve"`
}

func (s *Service) ajouterAppareil(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in demandePreuve
	if !lire(w, r, &in) {
		return
	}
	nom, ok := blocs.Label(in.Nom, 40)
	if !ok {
		erreur(w, http.StatusBadRequest, "Donnez un nom à cet appareil, par exemple « MacBook ».")
		return
	}
	sess, _ := auth.SessionFrom(r)
	p, _ := s.partie()
	if !s.defis.prendre(s.now(), in.Defi, acc.Email, sess.Token, "ajouter") {
		erreur(w, http.StatusUnauthorized, "La demande a expiré. Recommencez.")
		return
	}
	c, err := appareil.Nouvelle(p, in.Defi, in.Preuve)
	if err != nil {
		erreur(w, http.StatusBadRequest, "Cet appareil ne convient pas : il faut une empreinte, un visage ou un code, et un navigateur à jour.")
		return
	}
	err = s.Comptes.AjouterAppareil(r.Context(), accounts.Appareil{ID: c.ID, Email: acc.Email, Nom: nom, Cle: c.SPKI, Empreinte: c.Empreinte, Compteur: c.Compteur, Synchro: c.Synchro})
	if errors.Is(err, accounts.ErrTropAppareils) {
		erreur(w, http.StatusConflict, "Ce compte a déjà beaucoup d'appareils. Retirez-en un depuis le terminal du serveur.")
		return
	}
	if err != nil {
		echec(w, "ajout d'un appareil", err)
		return
	}
	s.noter(r.Context(), acc, "Appareil à approuver", nom+" ("+c.Empreinte+")")
	go s.prevenir(acc.Email, "Un appareil demande l'accès à votre panel", "« "+nom+" » demande à être admis sur votre compte administrateur.\n\n"+
		"Il n'ouvre rien tant qu'il n'est pas approuvé dans le terminal du serveur. Si ce n'est pas vous, n'approuvez rien et changez votre clé : quelqu'un a votre clé et votre boîte mail.\n")
	repondre(w, http.StatusCreated, map[string]string{"empreinte": c.Empreinte})
}

func (s *Service) prevenir(a, sujet, texte string) {
	if err := s.Mailer.Send(a, sujet, texte); err != nil {
		log.Printf("studio : email « %s » non envoyé : %v", sujet, err)
	}
}

func (s *Service) ouvrirAppareil(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in demandePreuve
	if !lire(w, r, &in) {
		return
	}
	sess, _ := auth.SessionFrom(r)
	p, _ := s.partie()
	if !s.defis.prendre(s.now(), in.Defi, acc.Email, sess.Token, "ouvrir") {
		erreur(w, http.StatusUnauthorized, "La demande a expiré. Recommencez.")
		return
	}
	l, err := s.Comptes.Appareils(r.Context(), acc.Email)
	if err != nil {
		echec(w, "appareils", err)
		return
	}
	for _, a := range l {
		if a.Approuve == nil || a.ID != in.Preuve.ID {
			continue
		}
		n, err := appareil.Cle{ID: a.ID, SPKI: a.Cle, Compteur: a.Compteur}.Verifier(p, in.Defi, in.Preuve)
		if err != nil {
			break
		}
		if err := s.Comptes.AppareilVu(r.Context(), a.ID, n); err != nil {
			echec(w, "appareil", err)
			return
		}
		csrf, err := s.Appareils.ProveDevice(w, r)
		if err != nil {
			echec(w, "appareil", err)
			return
		}
		repondre(w, http.StatusOK, map[string]string{"message": "Appareil reconnu.", "csrf": csrf})
		return
	}
	log.Printf("studio : appareil refusé pour %s", acc.Email)
	if s.defis.premier("refus "+acc.Email, s.now(), time.Hour) {
		s.noter(r.Context(), acc, "Appareil refusé", acc.Email)
		go s.prevenir(acc.Email, "Quelqu'un a essayé d'entrer sans votre appareil", "Une session de votre compte administrateur a présenté un appareil inconnu. Rien ne s'est ouvert.\n\n"+
			"Si ce n'est pas vous, quelqu'un a votre fichier de clé et votre boîte mail : changez les deux.\n")
	}
	erreur(w, http.StatusUnauthorized, "Cet appareil n'est pas reconnu pour ce compte.")
}
