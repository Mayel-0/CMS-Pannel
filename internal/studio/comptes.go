package studio

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

// options : ce que l'écran de connexion doit savoir. Rien sur les comptes.
func (s *Service) options(w http.ResponseWriter, _ *http.Request) {
	repondre(w, http.StatusOK, map[string]any{"inscription": s.Inscription, "local": s.Local})
}

const msgInscription = "Si cette adresse peut être inscrite, un code d'activation vient d'y être envoyé."

// inscription : même réponse que l'adresse soit neuve, déjà prise ou en attente.
func (s *Service) inscription(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !lire(w, r, &in) {
		return
	}
	if !s.Inscription {
		erreur(w, http.StatusForbidden, "Les inscriptions sont fermées.")
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || len(in.Email) > 254 {
		erreur(w, http.StatusBadRequest, "Cette adresse email n'est pas valable.")
		return
	}
	role := accounts.RoleCreateur
	if s.Local {
		if n, err := s.Comptes.Activated(r.Context()); err == nil && n == 0 {
			role = accounts.RoleAdmin // sur son propre PC, le premier inscrit est chez lui
		}
	}
	code, ok, err := s.Comptes.Signup(r.Context(), addr.Address, role)
	if errors.Is(err, accounts.ErrSignupLimit) {
		erreur(w, http.StatusTooManyRequests, "Beaucoup d'inscriptions aujourd'hui : réessayez demain.")
		return
	}
	if err != nil {
		echec(w, "inscription", err)
		return
	}
	if ok {
		// Envoi à part : la durée de la réponse ne dit pas si l'adresse était neuve.
		go func() {
			if err := s.Mailer.Send(strings.ToLower(addr.Address), "Votre code d'activation", s.messageActivation(addr.Address, code)); err != nil {
				log.Printf("studio : email d'inscription non envoyé : %v", err)
			}
		}()
	}
	repondre(w, http.StatusOK, map[string]string{"message": msgInscription})
}

func (s *Service) messageActivation(email, code string) string {
	lien := ""
	if s.URL != "" {
		// Dans le fragment (#) : le navigateur ne l'envoie à aucun serveur, il n'apparaît dans aucun journal.
		lien = "\n\nOu ouvrez directement ce lien :\n" + strings.TrimRight(s.URL, "/") + "/#activation=" + url.QueryEscape(code) + "&email=" + url.QueryEscape(strings.ToLower(email))
	}
	return fmt.Sprintf("Votre code d'activation : %s%s\n\nIl est valable 72 heures et ne sert qu'une fois. Votre clé de connexion sera créée dans votre navigateur.\n"+
		"Si vous n'avez rien demandé, ignorez ce message.\n", code, lien)
}

type siteVu struct {
	ID      string    `json:"id"`
	Nom     string    `json:"nom"`
	Mode    string    `json:"mode"` // fichiers, github, ou suivi (sites.yaml)
	Depot   string    `json:"depot,omitempty"`
	Branche string    `json:"branche,omitempty"`
	Proprio string    `json:"proprietaire,omitempty"`
	Adresse string    `json:"adresse,omitempty"` // où le site est visible
	Public  bool      `json:"public"`
	Clients []string  `json:"clients,omitempty"` // comptes clients reliés (administrateur)
	Pages   int       `json:"pages"`
	Cree    time.Time `json:"cree,omitzero"`
	Constr  bool      `json:"constructeur"`
}

func (s *Service) moi(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	out := map[string]any{"email": acc.Email, "role": acc.Role, "local": s.Local}
	if acc.Role == accounts.RoleClient {
		repondre(w, http.StatusOK, out)
		return
	}
	sites, err := s.sitesDe(r.Context(), acc)
	if err != nil {
		echec(w, "liste des sites", err)
		return
	}
	login, _, err := s.Comptes.GitHub(r.Context(), acc.Email)
	if err != nil && !errors.Is(err, accounts.ErrNotFound) {
		echec(w, "connexion GitHub", err)
		return
	}
	out["sites"], out["modeles"], out["limites"] = sites, blocs.Modeles, limitesDe(acc.Role)
	out["github"] = map[string]any{"login": login, "appareil": s.Appareil != nil}
	repondre(w, http.StatusOK, out)
}

func (s *Service) sitesDe(ctx context.Context, acc accounts.Account) ([]siteVu, error) {
	admin := acc.Role == accounts.RoleAdmin
	owner := acc.Email
	if admin {
		owner = ""
	}
	list, err := s.Comptes.SitesOf(ctx, owner)
	if err != nil {
		return nil, err
	}
	clients := map[string][]string{}
	out := []siteVu{}
	if admin {
		infos, err := s.Comptes.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, i := range infos {
			if i.Role == accounts.RoleClient && !i.Revoked {
				clients[i.SiteID] = append(clients[i.SiteID], i.Email)
			}
		}
		for _, st := range s.Registre.Sites() {
			nom := st.Name
			if nom == "" {
				nom = st.ID
			}
			m, _ := lireManifeste(st.Dir)
			out = append(out, siteVu{ID: st.ID, Nom: nom, Mode: "suivi", Depot: st.Remote, Adresse: "https://" + st.Domain, Public: true,
				Clients: clients[st.ID], Pages: len(m.Pages)})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Nom < out[j].Nom })
	}
	for _, st := range list {
		m, _ := lireManifeste(s.dossierSite(st.ID))
		v := siteVu{ID: st.ID, Nom: st.Name, Mode: st.Mode, Depot: st.Repo, Branche: st.Branch, Public: st.Public, Clients: clients[st.ID], Cree: st.Created, Constr: m.Constructeur}
		for _, p := range m.Pages {
			if p.ID != blocs.GlobalID {
				v.Pages++
			}
		}
		if admin && st.Owner != acc.Email {
			v.Proprio = st.Owner
		}
		if st.Public && m.Constructeur {
			v.Adresse = "/s/" + st.ID + "/"
		}
		out = append(out, v)
	}
	return out, nil
}

// ——— Comptes (administrateur) ———

func (s *Service) comptes(w http.ResponseWriter, r *http.Request, _ accounts.Account) {
	list, err := s.Comptes.List(r.Context())
	if err != nil {
		echec(w, "liste des comptes", err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"comptes": list})
}

// creerCompte crée un compte CLIENT relié à un site. Un compte administrateur ne se crée qu'en ligne de commande.
func (s *Service) creerCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	var in struct{ Email, Site string }
	if !lire(w, r, &in) {
		return
	}
	if _, ok := s.cible(r.Context(), admin, in.Site); !ok {
		introuvable(w)
		return
	}
	if _, err := mail.ParseAddress(strings.TrimSpace(in.Email)); err != nil {
		erreur(w, http.StatusBadRequest, "Cette adresse email n'est pas valable.")
		return
	}
	code, err := s.Comptes.CreateAccount(r.Context(), in.Email, in.Site)
	if errors.Is(err, accounts.ErrAccountExists) {
		erreur(w, http.StatusConflict, "Un compte existe déjà avec cette adresse.")
		return
	}
	if err != nil {
		echec(w, "création de compte", err)
		return
	}
	log.Printf("studio : compte client créé pour le site %s par %s", in.Site, admin.Email)
	repondre(w, http.StatusCreated, map[string]string{"code": code})
}

func (s *Service) autreCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) (string, bool) {
	var in struct{ Email string }
	if !lire(w, r, &in) {
		return "", false
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == admin.Email {
		erreur(w, http.StatusConflict, "C'est votre propre compte : passez par la ligne de commande.")
		return "", false
	}
	return email, true
}

// nouveauCode : clé perdue. L'ancienne clé et les sessions sont coupées, un code est affiché une fois.
func (s *Service) nouveauCode(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	email, ok := s.autreCompte(w, r, admin)
	if !ok {
		return
	}
	code, err := s.Comptes.Reissue(r.Context(), email)
	if errors.Is(err, accounts.ErrNotFound) {
		erreur(w, http.StatusNotFound, "Ce compte n'existe pas.")
		return
	}
	if err != nil {
		echec(w, "nouveau code", err)
		return
	}
	log.Printf("studio : nouveau code d'activation pour un compte, par %s", admin.Email)
	repondre(w, http.StatusOK, map[string]string{"code": code})
}

func (s *Service) couperCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	email, ok := s.autreCompte(w, r, admin)
	if !ok {
		return
	}
	if err := s.Comptes.Revoke(r.Context(), email); errors.Is(err, accounts.ErrNotFound) {
		erreur(w, http.StatusNotFound, "Ce compte n'existe pas, ou son accès est déjà coupé.")
		return
	} else if err != nil {
		echec(w, "coupure de compte", err)
		return
	}
	log.Printf("studio : accès coupé pour un compte, par %s", admin.Email)
	repondre(w, http.StatusOK, map[string]string{"message": "Accès coupé."})
}
