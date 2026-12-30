package studio

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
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
func (s *Service) options(w http.ResponseWriter, r *http.Request) {
	repondre(w, http.StatusOK, map[string]any{"inscription": s.inscriptionOuverte(r.Context()), "local": s.Local})
}

const reglageInscription = "inscription"

// inscriptionOuverte : le choix fait dans le panel, sinon celui du serveur (CMS_SIGNUP). En cas de doute, fermé.
func (s *Service) inscriptionOuverte(ctx context.Context) bool {
	v, ok, err := s.Comptes.Setting(ctx, reglageInscription)
	if err != nil {
		log.Printf("studio : réglage des inscriptions : %v", err)
		return false
	}
	if ok {
		return v == "1"
	}
	return s.Inscription
}

// inscriptionDelai : retard maximal, tiré au hasard, avant de traiter une inscription.
var inscriptionDelai = 300 * time.Millisecond

const msgInscription = "Si cette adresse peut être inscrite, un code d'activation vient d'y être envoyé."

// inscription : même réponse que l'adresse soit neuve, déjà prise ou en attente.
func (s *Service) inscription(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !lire(w, r, &in) {
		return
	}
	if !s.inscriptionOuverte(r.Context()) {
		erreur(w, http.StatusForbidden, "Les inscriptions sont fermées.")
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || len(in.Email) > 254 {
		erreur(w, http.StatusBadRequest, "Cette adresse email n'est pas valable.")
		return
	}
	err = s.Comptes.CheckSignup(r.Context(), addr.Address)
	if errors.Is(err, accounts.ErrBadEmail) {
		erreur(w, http.StatusBadRequest, "Cette adresse email n'est pas valable.")
		return
	}
	if errors.Is(err, accounts.ErrSignupLimit) {
		erreur(w, http.StatusTooManyRequests, "Beaucoup d'inscriptions aujourd'hui : réessayez demain.")
		return
	}
	if err != nil {
		echec(w, "inscription", err)
		return
	}
	// Le reste à part, l'un après l'autre : ni la réponse ni sa durée ne disent si l'adresse était déjà connue.
	select {
	case s.inscriptions <- struct{}{}:
		go func() {
			defer func() { <-s.inscriptions }()
			// Attente au hasard : la requête suivante ne révèle pas non plus ce qui vient d'être écrit.
			time.Sleep(rand.N(inscriptionDelai))
			s.inscrire(context.WithoutCancel(r.Context()), addr.Address)
		}()
	default:
		erreur(w, http.StatusTooManyRequests, "Beaucoup de demandes en même temps. Réessayez dans un instant.")
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": msgInscription})
}

func (s *Service) inscrire(ctx context.Context, email string) {
	s.creation.Lock()
	role := accounts.RoleCreateur
	if s.Local {
		if n, err := s.Comptes.Activated(ctx); err == nil && n == 0 {
			role = accounts.RoleAdmin // sur son propre PC, le premier inscrit est chez lui
		}
	}
	code, ok, err := s.Comptes.Signup(ctx, email, role)
	s.creation.Unlock()
	if err != nil {
		log.Printf("studio : inscription : %v", err)
		return
	}
	if !ok {
		return
	}
	if err := s.Mailer.Send(strings.ToLower(email), "Votre code d'activation", s.messageActivation(email, code)); err != nil {
		log.Printf("studio : email d'inscription non envoyé : %v", err)
	}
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
	out["sites"], out["modeles"], out["designs"], out["limites"] = sites, blocs.Modeles, blocs.ModelesDesign, limitesDe(acc.Role)
	out["github"] = map[string]any{"login": login, "appareil": s.Appareil != nil}
	if acc.Role == accounts.RoleAdmin {
		_, possible := s.partie()
		out["sante"], out["verrou"] = s.Sante != nil, map[string]bool{"possible": possible, "actif": s.verrouille(r.Context(), acc.Email)}
	}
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
			if p.ID != blocs.GlobalID && p.ID != blocs.DesignID {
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
