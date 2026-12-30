package studio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
	"github.com/Mayel-0/CMS-Pannel/internal/gardien"
	"github.com/Mayel-0/CMS-Pannel/internal/sante"
)

// Page « Santé » (administrateur). Lire demande le compte et l'appareil ; agir demande en plus un code récent, et une
// signature de l'appareil pour ce geste précis, vérifiée par le gardien.

const (
	reglageAlertes = "sante.alertes"
	reglageSites   = "sante.sites"
	maxSitesSuivis = 30
)

func (s *Service) sitesAjoutes(ctx context.Context) []sante.Site {
	var l []sante.Site
	if v, ok, _ := s.Comptes.Setting(ctx, reglageSites); ok {
		_ = json.Unmarshal([]byte(v), &l)
	}
	return l
}

// SitesSuivis : les sites des clients, ceux mis en ligne par le panel, et ceux ajoutés à la main.
func (s *Service) SitesSuivis(ctx context.Context) []sante.Site {
	out := []sante.Site{}
	for _, st := range s.Registre.Sites() {
		if u, ok := sante.AdresseValide("https://" + st.Domain + "/"); ok {
			nom := st.Name
			if nom == "" {
				nom = st.Domain
			}
			out = append(out, sante.Site{Nom: nom, URL: u})
		}
	}
	if l, err := s.Comptes.SitesOf(ctx, ""); err == nil {
		for _, st := range l {
			if u, ok := sante.AdresseValide(s.URL + "/s/" + st.ID + "/"); ok && st.Public {
				out = append(out, sante.Site{Nom: st.Name, URL: u})
			}
		}
	}
	for _, x := range s.sitesAjoutes(ctx) {
		if !slices.ContainsFunc(out, func(y sante.Site) bool { return y.URL == x.URL }) {
			x.Ajoute = true
			out = append(out, x)
		}
	}
	return out[:min(len(out), maxSitesSuivis+20)]
}

// AlertesActives : oui, sauf si l'administrateur les a coupées.
func (s *Service) AlertesActives(ctx context.Context) bool {
	v, ok, err := s.Comptes.Setting(ctx, reglageAlertes)
	return err == nil && (!ok || v == "1")
}

// PrevenirAdmins écrit à chaque administrateur actif.
func (s *Service) PrevenirAdmins(sujet, texte string) error {
	l, err := s.Comptes.List(context.Background())
	if err != nil {
		return err
	}
	for _, i := range l {
		if i.Role == accounts.RoleAdmin && i.Active && !i.Revoked {
			err = errors.Join(err, s.Mailer.Send(i.Email, sujet, texte))
		}
	}
	return err
}

func (s *Service) sante(w http.ResponseWriter, r *http.Request, _ accounts.Account) {
	e, err := s.Sante.Lire(r.Context())
	if err != nil {
		echec(w, "santé", err)
		return
	}
	repondre(w, http.StatusOK, e)
}

func (s *Service) verifierSante(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	fini, err := s.monTour(r.Context(), acc.Email)
	if err != nil {
		echec(w, "santé", err)
		return
	}
	defer fini()
	ctx, fin := context.WithTimeout(r.Context(), delaiRequete)
	defer fin()
	s.Sante.Voir(ctx)
	s.sante(w, r, acc)
}

func relais(w http.ResponseWriter, err error) {
	var e sante.ErrRelais
	if errors.As(err, &e) && e.Message != "" {
		erreur(w, e.Code, e.Message)
		return
	}
	echec(w, "gardien", err)
}

func (s *Service) defiServeur(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in struct {
		Action string `json:"action"`
		Cible  string `json:"cible"`
	}
	if !lire(w, r, &in) {
		return
	}
	d, err := s.Sante.Defi(r.Context(), in.Action, in.Cible)
	if err != nil {
		relais(w, err)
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
	repondre(w, http.StatusOK, map[string]any{"defi": d.Defi, "domaine": d.Domaine, "ids": ids})
}

var gestes = map[string]string{gardien.Sauvegarder: "Sauvegarde lancée", gardien.RelancerCMS: "CMS relancé", gardien.RelancerNginx: "Nginx rechargé", gardien.Conteneur: "Conteneur relancé",
	gardien.MisesAJour: "Mises à jour de sécurité lancées", gardien.Redemarrer: "Serveur redémarré", gardien.Journal: "Journal lu"}

func (s *Service) agirServeur(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in gardien.Demande
	if !lire(w, r, &in) {
		return
	}
	res, err := s.Sante.Agir(r.Context(), in)
	if err != nil {
		relais(w, err)
		return
	}
	s.noter(r.Context(), acc, gestes[res.Action], res.Cible)
	repondre(w, http.StatusOK, res)
}

func (s *Service) reglerSante(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in struct {
		Alertes *bool       `json:"alertes"`
		Ajouter *sante.Site `json:"ajouter"`
		Retirer string      `json:"retirer"`
	}
	if !lire(w, r, &in) {
		return
	}
	l, quoi := s.sitesAjoutes(r.Context()), ""
	switch {
	case in.Alertes != nil:
		v := "0"
		if quoi = "Alertes coupées"; *in.Alertes {
			v, quoi = "1", "Alertes activées"
		}
		if err := s.Comptes.SetSetting(r.Context(), reglageAlertes, v); err != nil {
			echec(w, "santé", err)
			return
		}
	case in.Ajouter != nil:
		u, ok := sante.AdresseValide(in.Ajouter.URL)
		nom, okNom := blocs.Label(in.Ajouter.Nom, 60)
		if !ok || !okNom {
			erreur(w, http.StatusBadRequest, "Donnez un nom et une adresse complète, qui commence par https://")
			return
		}
		if len(l) >= maxSitesSuivis || slices.ContainsFunc(s.SitesSuivis(r.Context()), func(x sante.Site) bool { return x.URL == u }) {
			erreur(w, http.StatusConflict, "Ce site est déjà suivi, ou la liste est pleine.")
			return
		}
		l, quoi = append(l, sante.Site{Nom: nom, URL: u}), "Site suivi : "+nom
	case in.Retirer != "":
		l, quoi = slices.DeleteFunc(l, func(x sante.Site) bool { return x.URL == in.Retirer }), "Site plus suivi"
	default:
		erreur(w, http.StatusBadRequest, msgIncomplet)
		return
	}
	if in.Alertes == nil {
		raw, _ := json.Marshal(l)
		if err := s.Comptes.SetSetting(r.Context(), reglageSites, string(raw)); err != nil {
			echec(w, "santé", err)
			return
		}
	}
	s.noter(r.Context(), acc, quoi, "")
	repondre(w, http.StatusOK, map[string]string{"message": quoi + "."})
}

// essaiEmail : le premier maillon de la connexion et des alertes, vérifié d'un clic.
func (s *Service) essaiEmail(w http.ResponseWriter, _ *http.Request, acc accounts.Account) {
	if !s.defis.premier("email "+acc.Email, s.now(), time.Minute) {
		erreur(w, http.StatusTooManyRequests, "Un email vient de partir. Attendez une minute.")
		return
	}
	if err := s.Mailer.Send(acc.Email, "Essai d'envoi", "Si vous lisez ceci, les emails du panel partent bien : codes de connexion et alertes arriveront.\n"); err != nil {
		echec(w, "essai d'email", demande(http.StatusBadGateway, "L'email n'est pas parti. Vérifiez les réglages d'envoi sur le serveur (/etc/cms-panel.env)."))
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Email envoyé à " + acc.Email + "."})
}

// fermerSessions : toutes, celle-ci comprise. On se reconnecte ensuite avec sa clé, le code et l'appareil.
func (s *Service) fermerSessions(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	if err := s.Comptes.EndOtherSessions(r.Context(), acc.Email); err != nil {
		echec(w, "sessions", err)
		return
	}
	s.noter(r.Context(), acc, "S'est déconnecté partout", acc.Email)
	repondre(w, http.StatusOK, map[string]string{"message": "Toutes vos sessions sont fermées."})
}
