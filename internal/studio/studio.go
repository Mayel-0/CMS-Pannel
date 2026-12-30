// Package studio : tout ce qui entoure l'éditeur. Qui voit quel site, création de sites et de pages,
// versions, GitHub, comptes, aperçu et mise en ligne des sites créés depuis le panel.
//
// Règle d'accès unique (Service.Acces) : un client n'a que le site choisi par l'administrateur, un créateur
// que les sites qu'il a créés, l'administrateur tous. Une autre combinaison répond comme si le site n'existait pas.
package studio

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/coffre"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/github"
	"github.com/Mayel-0/CMS-Pannel/internal/sante"
)

// Limites borne ce qu'un compte inscrit seul peut occuper sur le serveur. 0 = sans limite.
type Limites struct {
	Sites      int   `json:"sites"`   // par créateur
	SitesTotal int   `json:"-"`       // tous créateurs confondus
	Images     int64 `json:"images"`  // octets par site
	Contenu    int64 `json:"contenu"` // octets de textes par site
	Versions   int   `json:"versions"`
}

// LimitesCreateur : assez pour essayer, trop peu pour remplir le disque.
var LimitesCreateur = Limites{Sites: 2, SitesTotal: 100, Images: 25 << 20, Contenu: 1 << 20, Versions: 30}

// LimitesAdmin : pas de limite de place, mais les versions restent bornées.
var LimitesAdmin = Limites{Versions: 100}

// Config assemble le service.
type Config struct {
	Comptes  *accounts.Store
	Registre *config.Registry // sites de sites.yaml
	Dossier  string           // sites/, versions/ et corbeille/ y sont rangés
	Coffre   *coffre.Coffre
	Mailer   auth.Mailer
	URL      string // adresse publique du panel, pour le lien d'activation (optionnel)
	// Inscription ouvre la création de comptes « createur ».
	Inscription bool
	// Local : copie lancée sur un PC. Le premier inscrit en est le propriétaire.
	Local bool
	// Confirme dit si la personne a saisi un code il y a peu (auth.Handler.Confirmed). nil = jamais.
	Confirme func(r *http.Request) bool
	// Appareils : preuve de l'appareil de la session (auth.Handler). nil = pas de verrou (tests, version locale).
	Appareils PreuveAppareil
	Sante     *sante.Service // posé par cmd/panel ; nil en local
	GitHubAPI string         // vide = GitHub
	Appareil  *github.Device // nil = pas de bouton « Se connecter avec GitHub »
}

// Service répond aux routes du studio.
type Service struct {
	Config
	locks     sync.Map // identifiant de site -> *sync.Mutex
	creation  sync.Mutex
	tours     sync.Map      // email -> chan struct{} : une opération longue à la fois par compte
	calculs   chan struct{} // aperçus, imports et exports en cours, tous comptes confondus
	appareils appareils
	defis     defis
	// inscriptions borne les inscriptions traitées en arrière-plan.
	inscriptions chan struct{}
	now          func() time.Time
}

// New crée le service.
func New(c Config) *Service {
	return &Service{Config: c, now: time.Now, calculs: make(chan struct{}, 2), inscriptions: make(chan struct{}, 20), appareils: appareils{m: map[string]demandeAppareil{}}, defis: defis{m: map[string]defi{}, vus: map[string]time.Time{}}}
}

// Cible est le site d'une requête, une fois le droit d'accès vérifié.
type Cible struct {
	Compte accounts.Account
	ID     string
	Dir    string
	Static *config.Site   // site de sites.yaml (suivi par Maël)
	Site   *accounts.Site // site créé depuis le panel
	Gerer  bool           // peut changer la structure : pages, versions, réglages
}

// Compte renvoie le compte connecté, relu dans la base.
func (s *Service) Compte(r *http.Request) (accounts.Account, bool) {
	sess, ok := auth.SessionFrom(r)
	if !ok {
		return accounts.Account{}, false
	}
	acc, err := s.Comptes.Get(r.Context(), sess.Identity.Email)
	return acc, err == nil
}

// Acces renvoie le site visé par la requête. Pour un client, `?site=` est ignoré : son site vient du compte.
func (s *Service) Acces(r *http.Request) (Cible, bool) {
	acc, ok := s.Compte(r)
	if !ok {
		return Cible{}, false
	}
	id := r.URL.Query().Get("site")
	if acc.Role == accounts.RoleClient || (id == "" && acc.Role == accounts.RoleAdmin) {
		id = acc.SiteID
	}
	return s.cible(r.Context(), acc, id)
}

func (s *Service) cible(ctx context.Context, acc accounts.Account, id string) (Cible, bool) {
	if id == "" {
		return Cible{}, false
	}
	c := Cible{Compte: acc, ID: id}
	if site, ok := s.Registre.Lookup(id); ok {
		if acc.Role != accounts.RoleAdmin && (acc.Role != accounts.RoleClient || acc.SiteID != id) {
			return Cible{}, false
		}
		c.Static, c.Dir = &site, site.Dir
		return c, true
	}
	site, err := s.Comptes.Site(ctx, id)
	if err != nil {
		if !errors.Is(err, accounts.ErrNotFound) {
			log.Printf("studio : lecture du site : %v", err)
		}
		return Cible{}, false
	}
	switch acc.Role {
	case accounts.RoleAdmin:
		c.Gerer = true
	case accounts.RoleCreateur:
		if site.Owner != acc.Email {
			return Cible{}, false
		}
		c.Gerer = true
	case accounts.RoleClient:
		if acc.SiteID != id {
			return Cible{}, false
		}
	default:
		return Cible{}, false
	}
	c.Site, c.Dir = &site, s.dossierSite(id)
	return c, true
}

func (s *Service) dossierSite(id string) string     { return filepath.Join(s.Dossier, "sites", id) }
func (s *Service) dossierVersions(id string) string { return filepath.Join(s.Dossier, "versions", id) }

func (s *Service) verrou(id string) func() {
	mu, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

const attenteCalcul = 10 * time.Second

func prendre(ctx context.Context, c chan struct{}) (func(), error) {
	t := time.NewTimer(attenteCalcul)
	defer t.Stop()
	select {
	case c <- struct{}{}:
		return func() { <-c }, nil
	case <-t.C:
	case <-ctx.Done():
	}
	return nil, errOccupe
}

// monTour : une opération longue à la fois par compte. Quelqu'un qui en lance cent n'attend que lui-même.
func (s *Service) monTour(ctx context.Context, email string) (func(), error) {
	c, _ := s.tours.LoadOrStore(email, make(chan struct{}, 1))
	return prendre(ctx, c.(chan struct{}))
}

// calcul réserve en plus l'une des deux places de calcul du serveur (mémoire et processeur).
func (s *Service) calcul(ctx context.Context, email string) (func(), error) {
	mien, err := s.monTour(ctx, email)
	if err != nil {
		return nil, err
	}
	tous, err := prendre(ctx, s.calculs)
	if err != nil {
		mien()
		return nil, err
	}
	return func() { tous(); mien() }, nil
}

func limitesDe(role accounts.Role) Limites {
	if role == accounts.RoleAdmin {
		return LimitesAdmin
	}
	return LimitesCreateur
}

// limitesDuSite : celles du propriétaire, même quand un client ou l'administrateur enregistre.
func (s *Service) limitesDuSite(ctx context.Context, site accounts.Site) Limites {
	owner, err := s.Comptes.Get(ctx, site.Owner)
	if err != nil {
		return LimitesCreateur
	}
	return limitesDe(owner.Role)
}

// Routes monte les routes. protect exige une session (et le jeton CSRF en écriture).
func (s *Service) Routes(mux *http.ServeMux, protect func(http.Handler) http.Handler) {
	priv := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, protect(h)) }
	compte := func(f func(http.ResponseWriter, *http.Request, accounts.Account)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			acc, ok := s.Compte(r)
			if !ok {
				erreur(w, http.StatusUnauthorized, "Vous devez vous connecter.")
				return
			}
			f(w, r, acc)
		}
	}
	// createur : admin et créateurs. Un client reçoit la même réponse qu'une adresse inconnue.
	createur := func(f func(http.ResponseWriter, *http.Request, accounts.Account)) http.HandlerFunc {
		return compte(func(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
			if acc.Role != accounts.RoleAdmin && acc.Role != accounts.RoleCreateur {
				introuvable(w)
				return
			}
			f(w, r, acc)
		})
	}
	admin := func(f func(http.ResponseWriter, *http.Request, accounts.Account)) http.HandlerFunc {
		return compte(func(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
			if acc.Role != accounts.RoleAdmin {
				introuvable(w)
				return
			}
			f(w, r, acc)
		})
	}
	// gerer : site créé depuis le panel, et compte qui le gère. Le site vient de {id} ou de ?site=.
	gerer := func(f func(http.ResponseWriter, *http.Request, Cible)) http.HandlerFunc {
		return createur(func(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
			id := r.PathValue("site")
			if id == "" {
				id = r.URL.Query().Get("site")
			}
			c, ok := s.cible(r.Context(), acc, id)
			if !ok || !c.Gerer || c.Site == nil {
				introuvable(w)
				return
			}
			f(w, r, c)
		})
	}

	mux.HandleFunc("GET /api/options", s.options)
	mux.HandleFunc("POST /api/enrol/demande", s.inscription) // sous /api/enrol : même limite Nginx que la connexion
	mux.HandleFunc("GET /s/{site}/{chemin...}", s.public)

	priv("GET /api/moi", compte(s.moi))
	priv("DELETE /api/moi", createur(s.supprimerCompte))
	priv("POST /api/apercu", http.HandlerFunc(s.apercu))

	priv("POST /api/sites", createur(s.creerSite))
	priv("POST /api/sites/import", createur(s.importerZip))
	priv("PATCH /api/sites/{site}", gerer(s.reglerSite))
	priv("DELETE /api/sites/{site}", gerer(s.supprimerSite))
	priv("GET /api/sites/{site}/export", gerer(s.exporter))
	priv("POST /api/sites/{site}/github", gerer(s.lierGitHub))
	priv("DELETE /api/sites/{site}/github", gerer(s.delierGitHub))
	priv("POST /api/sites/{site}/recuperer", gerer(s.recuperer))

	priv("POST /api/pages", gerer(s.creerPage))
	priv("PATCH /api/pages/{page}", gerer(s.reglerPage))
	priv("DELETE /api/pages/{page}", gerer(s.supprimerPage))
	priv("POST /api/versions/{version}/restaurer", gerer(s.restaurer))

	priv("PUT /api/github", createur(s.connecterGitHub))
	priv("DELETE /api/github", createur(s.oublierGitHub))
	priv("GET /api/github/depots", createur(s.depots))
	priv("POST /api/github/appareil", createur(s.demarrerAppareil))
	priv("POST /api/github/appareil/etat", createur(s.etatAppareil))

	type route = func(http.ResponseWriter, *http.Request, accounts.Account)
	// confirme : en plus du rôle, un code saisi il y a moins de 15 minutes dans cette session.
	confirme := func(f route) route {
		return func(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
			if s.Confirme == nil || !s.Confirme(r) {
				repondre(w, http.StatusForbidden, map[string]string{"message": "Confirmez que c'est bien vous.", "besoin": "confirmation"})
				return
			}
			f(w, r, acc)
		}
	}
	// sensible : le code, et l'appareil prouvé il y a moins de 5 minutes si le compte est verrouillé.
	sensible := func(f route) route {
		return confirme(func(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
			if s.verrouille(r.Context(), acc.Email) && !s.Appareils.DeviceProven(r, preuveFraiche) {
				repondre(w, http.StatusForbidden, map[string]string{"message": "Confirmez avec votre appareil.", "besoin": besoinAppareil})
				return
			}
			f(w, r, acc)
		})
	}
	priv("POST /api/moi/cle", compte(sensible(s.changerMaCle)))
	priv("GET /api/appareils", admin(s.listeAppareils))
	priv("POST /api/appareils", admin(sensible(s.ajouterAppareil)))
	priv("POST "+routeDefi, compte(s.nouveauDefi))
	priv("POST "+routeOuvrir, compte(s.ouvrirAppareil))
	priv("GET /api/comptes", admin(s.comptes))
	priv("POST /api/comptes", admin(sensible(s.creerCompte)))
	priv("POST /api/comptes/code", admin(sensible(s.nouveauCode)))
	priv("POST /api/comptes/couper", admin(sensible(s.couperCompte)))
	priv("POST /api/comptes/deconnecter", admin(sensible(s.deconnecterCompte)))
	priv("POST /api/comptes/regler", admin(sensible(s.reglerCompte)))
	priv("POST /api/comptes/supprimer", admin(sensible(s.supprimerUnCompte)))
	priv("POST /api/moi/sessions/fermer", compte(sensible(s.fermerSessions)))
	if s.Sante != nil {
		priv("GET /api/sante", admin(s.sante))
		priv("POST /api/sante/verifier", admin(s.verifierSante))
		priv("PATCH /api/sante", admin(sensible(s.reglerSante)))
		priv("POST /api/sante/email", admin(sensible(s.essaiEmail)))
		// Le geste porte sa propre signature de l'appareil : la redemander juste avant n'apporterait rien.
		priv("POST /api/sante/defi", admin(confirme(s.defiServeur)))
		priv("POST /api/sante/agir", admin(confirme(s.agirServeur)))
	}
	priv("PATCH /api/reglages", admin(sensible(s.reglages)))
}

// ——— Réponses ———

const (
	msgErreur    = "Une erreur est survenue. Réessayez dans un instant."
	msgInconnu   = "Ce site n'existe pas."
	msgIncomplet = "La demande est incomplète."
	maxCorps     = 1 << 20
	delaiRequete = 25 * time.Second // sous le WriteTimeout du serveur
)

func repondre(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("studio : écriture de la réponse : %v", err)
	}
}

func erreur(w http.ResponseWriter, code int, msg string) {
	repondre(w, code, map[string]string{"message": msg})
}

func introuvable(w http.ResponseWriter) { erreur(w, http.StatusNotFound, msgInconnu) }

// echec répond selon l'erreur : message prévu pour la personne, ou détail au journal et phrase neutre.
func echec(w http.ResponseWriter, quoi string, err error) {
	code, msg := expliquer(err)
	if msg == "" {
		log.Printf("studio : %s : %v", quoi, err)
		code, msg = http.StatusInternalServerError, msgErreur
	}
	erreur(w, code, msg)
}

func lire(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCorps))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		erreur(w, http.StatusBadRequest, msgIncomplet)
		return false
	}
	return true
}
