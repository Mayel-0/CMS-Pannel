package studio

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
)

// Écran « Comptes » (administrateur) et changement de clé (tout le monde). Chaque action est au journal, et demande
// un code saisi il y a peu (studio.go, `sensible`). Un compte administrateur ne se gère qu'en ligne de commande.

const journalVisible = 50

func (s *Service) comptes(w http.ResponseWriter, r *http.Request, _ accounts.Account) {
	list, err := s.Comptes.List(r.Context())
	if err != nil {
		echec(w, "liste des comptes", err)
		return
	}
	journal, err := s.Comptes.Journal(r.Context(), journalVisible)
	if err != nil {
		echec(w, "journal", err)
		return
	}
	repondre(w, http.StatusOK, map[string]any{"comptes": list, "journal": journal, "inscription": s.inscriptionOuverte(r.Context())})
}

func (s *Service) noter(ctx context.Context, admin accounts.Account, action, cible string) {
	if err := s.Comptes.Record(ctx, admin.Email, action, cible); err != nil {
		log.Printf("studio : %v", err)
	}
}

type demandeCompte struct {
	Email   string        `json:"email"`
	Role    accounts.Role `json:"role"`
	Site    string        `json:"site"`
	Envoyer bool          `json:"envoyer"` // envoyer aussi le code par email
}

// siteDemande vérifie le rôle et le site voulus. Seuls « client » (avec un site) et « createur » existent ici.
func (s *Service) siteDemande(ctx context.Context, admin accounts.Account, in *demandeCompte) error {
	switch in.Role {
	case accounts.RoleCreateur:
		in.Site = ""
		return nil
	case accounts.RoleClient:
		if _, ok := s.cible(ctx, admin, in.Site); !ok {
			return demande(http.StatusNotFound, msgInconnu)
		}
		return nil
	}
	return demande(http.StatusBadRequest, "Choisissez « client » ou « créateur ». Un administrateur se crée en ligne de commande.")
}

func (s *Service) creerCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	var in demandeCompte
	if !lire(w, r, &in) {
		return
	}
	if err := s.siteDemande(r.Context(), admin, &in); err != nil {
		echec(w, "création de compte", err)
		return
	}
	code, err := s.Comptes.CreateWithRole(r.Context(), in.Email, in.Site, in.Role)
	switch {
	case errors.Is(err, accounts.ErrAccountExists):
		erreur(w, http.StatusConflict, "Un compte existe déjà avec cette adresse.")
		return
	case errors.Is(err, accounts.ErrBadEmail):
		erreur(w, http.StatusBadRequest, "Cette adresse email n'est pas valable.")
		return
	case err != nil:
		echec(w, "création de compte", err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	s.noter(r.Context(), admin, "Compte créé", email)
	repondre(w, http.StatusCreated, s.remettre(email, code, in.Envoyer))
}

// remettre donne le code à l'administrateur, et l'envoie à la personne si demandé.
func (s *Service) remettre(email, code string, envoyer bool) map[string]any {
	out := map[string]any{"code": code, "envoye": false}
	if envoyer {
		if err := s.Mailer.Send(email, "Votre code d'activation", s.messageActivation(email, code)); err != nil {
			log.Printf("studio : code d'activation non envoyé : %v", err)
		} else {
			out["envoye"] = true
		}
	}
	return out
}

// autreCompte lit la demande et refuse de toucher à un administrateur, soi-même compris.
func (s *Service) autreCompte(w http.ResponseWriter, r *http.Request) (demandeCompte, bool) {
	var in demandeCompte
	if !lire(w, r, &in) {
		return in, false
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	infos, err := s.Comptes.List(r.Context())
	if err != nil {
		echec(w, "comptes", err)
		return in, false
	}
	for _, i := range infos {
		if i.Email != in.Email {
			continue
		}
		if i.Role == accounts.RoleAdmin {
			erreur(w, http.StatusConflict, "Un compte administrateur se gère en ligne de commande. Pour votre propre clé : « Changer ma clé ».")
			return in, false
		}
		return in, true
	}
	erreur(w, http.StatusNotFound, "Ce compte n'existe pas.")
	return in, false
}

// surCompte applique une action simple à un compte, puis la note.
func (s *Service) surCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account, action, message string, f func(demandeCompte) error) {
	in, ok := s.autreCompte(w, r)
	if !ok {
		return
	}
	if err := f(in); errors.Is(err, accounts.ErrNotFound) {
		erreur(w, http.StatusConflict, "Rien à changer : l'action est déjà faite.")
		return
	} else if err != nil {
		echec(w, action, err)
		return
	}
	s.noter(r.Context(), admin, action, in.Email)
	repondre(w, http.StatusOK, map[string]string{"message": message})
}

// nouveauCode : clé perdue ou volée. L'ancienne clé et les sessions sont coupées tout de suite, l'accès est rouvert.
func (s *Service) nouveauCode(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	in, ok := s.autreCompte(w, r)
	if !ok {
		return
	}
	code, err := s.Comptes.Reissue(r.Context(), in.Email)
	if err != nil {
		echec(w, "nouvelle clé", err)
		return
	}
	s.noter(r.Context(), admin, "Clé réinitialisée", in.Email)
	repondre(w, http.StatusOK, s.remettre(in.Email, code, in.Envoyer))
}

func (s *Service) couperCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	s.surCompte(w, r, admin, "Accès coupé", "Accès coupé.", func(in demandeCompte) error { return s.Comptes.Revoke(r.Context(), in.Email) })
}

func (s *Service) deconnecterCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	s.surCompte(w, r, admin, "Déconnecté partout", "Ce compte est déconnecté partout.", func(in demandeCompte) error { return s.Comptes.EndSessions(r.Context(), in.Email) })
}

// reglerCompte change le site d'un client, ou passe un compte de créateur à client et inversement.
func (s *Service) reglerCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	s.surCompte(w, r, admin, "Rôle ou site changé", "Compte modifié.", func(in demandeCompte) error {
		if err := s.siteDemande(r.Context(), admin, &in); err != nil {
			return err
		}
		return s.Comptes.Assign(r.Context(), in.Email, in.Role, in.Site)
	})
}

// supprimerUnCompte efface un compte. Les sites qu'il avait créés vont à la corbeille du serveur.
func (s *Service) supprimerUnCompte(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	s.surCompte(w, r, admin, "Compte supprimé", "Compte supprimé.", func(in demandeCompte) error {
		s.creation.Lock()
		defer s.creation.Unlock()
		sites, err := s.Comptes.SitesOf(r.Context(), in.Email)
		if err != nil {
			return err
		}
		infos, err := s.Comptes.List(r.Context())
		if err != nil {
			return err
		}
		for _, site := range sites {
			for _, i := range infos {
				if i.SiteID == site.ID && i.Role == accounts.RoleClient && !i.Revoked && i.Email != in.Email {
					return demande(http.StatusConflict, "Un de ses sites est confié à "+i.Email+". Changez d'abord le site de ce client.")
				}
			}
		}
		if err := s.Comptes.Delete(r.Context(), in.Email); err != nil {
			return err
		}
		for _, site := range sites {
			if err := s.Comptes.RemoveSite(r.Context(), site.ID); err != nil {
				return err
			}
			if err := s.jeter(site.ID); err != nil {
				log.Printf("studio : mise à la corbeille de %s : %v", site.ID, err)
			}
		}
		return nil
	})
}

func (s *Service) reglages(w http.ResponseWriter, r *http.Request, admin accounts.Account) {
	var in struct {
		Inscription *bool `json:"inscription"`
	}
	if !lire(w, r, &in) {
		return
	}
	if in.Inscription == nil {
		erreur(w, http.StatusBadRequest, msgIncomplet)
		return
	}
	v, action := "0", "Inscriptions fermées"
	if *in.Inscription {
		v, action = "1", "Inscriptions ouvertes"
	}
	if err := s.Comptes.SetSetting(r.Context(), reglageInscription, v); err != nil {
		echec(w, "réglages", err)
		return
	}
	s.noter(r.Context(), admin, action, "")
	repondre(w, http.StatusOK, map[string]string{"message": action + "."})
}

// changerMaCle remplace sa propre clé : il faut signer un défi avec l'ancienne ET avoir saisi un code il y a peu.
func (s *Service) changerMaCle(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in struct {
		Nonce     string `json:"nonce"`
		Signature string `json:"signature"`
		PublicKey string `json:"publicKey"`
	}
	if !lire(w, r, &in) {
		return
	}
	sig, err := base64.StdEncoding.DecodeString(in.Signature)
	if err == nil {
		_, err = s.Comptes.Authenticate(r.Context(), acc.Email, in.Nonce, sig)
	}
	if err != nil {
		erreur(w, http.StatusUnauthorized, "Ce fichier n'est pas votre clé actuelle.")
		return
	}
	if err := s.Comptes.ReplaceKey(r.Context(), acc.Email, []byte(in.PublicKey)); err != nil {
		log.Printf("studio : changement de clé : %v", err)
		erreur(w, http.StatusBadRequest, "Cette nouvelle clé n'est pas utilisable. Recommencez.")
		return
	}
	s.noter(r.Context(), acc, "A changé sa clé", acc.Email)
	if err := s.Mailer.Send(acc.Email, "Votre clé a été changée", "La clé de connexion de votre compte vient d'être changée, et toutes les sessions sont fermées.\n\n"+
		"Si ce n'est pas vous, prévenez tout de suite l'administrateur du panel.\n"); err != nil {
		log.Printf("studio : email de changement de clé non envoyé : %v", err)
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Votre clé est changée. Reconnectez-vous avec la nouvelle."})
}
