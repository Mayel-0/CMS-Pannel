package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/github"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
	"github.com/Mayel-0/CMS-Pannel/internal/versions"
)

// etat : textes d'un site, chemin -> contenu. nil comme valeur d'un changement = supprimer.
type etat map[string][]byte

var (
	errOccupe    = &api.UserError{Code: http.StatusServiceUnavailable, Message: "Beaucoup de demandes en même temps. Réessayez dans un instant."}
	errComplet   = &api.UserError{Code: http.StatusServiceUnavailable, Message: "Le panel est complet pour le moment. Vous pouvez le lancer sur votre ordinateur, sans limite."}
	errPlace     = &api.UserError{Code: http.StatusInsufficientStorage, Message: "La place prévue pour ce site est pleine. Retirez des photos ou raccourcissez les textes."}
	errConflit   = &api.UserError{Code: http.StatusConflict, Message: "Le dépôt GitHub a été modifié ailleurs. Dans les réglages du site, choisissez « Récupérer depuis GitHub », puis refaites votre modification. Rien n'a été écrasé."}
	errSansJeton = &api.UserError{Code: http.StatusConflict, Message: "La connexion à GitHub manque ou n'est plus valable. Reconnectez GitHub depuis « Vos sites », puis réessayez."}

	refImage = regexp.MustCompile(`uploads/[a-z0-9][a-z0-9_-]{0,99}\.(?:jpg|jpeg|png)`)
)

// expliquer traduit une erreur en code HTTP et phrase pour la personne ; phrase vide = erreur interne.
func expliquer(err error) (int, string) {
	var ue *api.UserError
	switch {
	case errors.As(err, &ue):
		return ue.Code, ue.Message
	case errors.Is(err, github.ErrToken):
		return http.StatusConflict, "GitHub refuse ce jeton : il est faux, expiré ou révoqué."
	case errors.Is(err, github.ErrAccess):
		return http.StatusConflict, "GitHub ne donne pas accès à ce dépôt. Vérifiez son nom et les droits du jeton (« Contents » en lecture et écriture)."
	case errors.Is(err, github.ErrConflict):
		return errConflit.Code, errConflit.Message
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "GitHub met trop de temps à répondre. Rien n'a été enregistré, réessayez."
	}
	return 0, ""
}

type auteur struct {
	email string
	page  string // page touchée, ou « site »
	note  string // ce qui s'est passé
}

// enregistrer applique des changements à un site : GitHub d'abord (s'il refuse, rien ne bouge ici), puis les
// fichiers, puis une version. Le verrou du site doit être pris.
func (s *Service) enregistrer(ctx context.Context, site accounts.Site, a auteur, changes etat) error {
	dir := s.dossierSite(site.ID)
	avant, err := lireEtat(dir)
	if err != nil {
		return err
	}
	apres, change := appliquer(avant, changes)
	if !change {
		return api.ErrUnchanged
	}
	lim := s.limitesDuSite(ctx, site)
	if lim.Contenu > 0 && taille(apres) > lim.Contenu {
		return errPlace
	}
	if site.Mode == accounts.ModeGitHub {
		if err := s.pousser(ctx, site, a, avant, apres, false); err != nil {
			return err
		}
	}
	if err := ecrireEtat(dir, avant, apres); err != nil {
		return err
	}
	_, err = versions.Save(s.dossierVersions(site.ID), dir,
		versions.Entry{Date: s.now(), Page: a.page, Note: a.note, By: a.email}, lim.Versions)
	return err
}

func lireEtat(dir string) (etat, error) {
	files, err := versions.Collect(dir)
	out := make(etat, len(files))
	for k, v := range files {
		out[k] = []byte(v)
	}
	return out, err
}

func appliquer(avant, changes etat) (etat, bool) {
	apres, change := make(etat, len(avant)), false
	for k, v := range avant {
		apres[k] = v
	}
	for k, v := range changes {
		old, had := apres[k]
		switch {
		case v == nil && had:
			delete(apres, k)
			change = true
		case v != nil && (!had || !bytes.Equal(old, v)):
			apres[k] = v
			change = true
		}
	}
	return apres, change
}

func taille(e etat) (n int64) {
	for _, v := range e {
		n += int64(len(v))
	}
	return n
}

// ecrireEtat écrit le manifeste en dernier : une coupure au milieu ne laisse pas une page listée sans fichier.
func ecrireEtat(dir string, avant, apres etat) error {
	st, err := store.NewLocal(dir)
	if err != nil {
		return err
	}
	const manifeste = "content/manifest.json"
	for p, data := range apres {
		if p != manifeste && !bytes.Equal(avant[p], data) {
			if err := st.Write(p, data); err != nil {
				return fmt.Errorf("%s : %w", p, err)
			}
		}
	}
	if data, ok := apres[manifeste]; ok {
		if err := st.Write(manifeste, data); err != nil {
			return err
		}
	}
	for p := range avant {
		if _, garde := apres[p]; garde || store.CheckPath(p) != nil {
			continue
		}
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func imagesCitees(e etat) map[string]bool {
	out := map[string]bool{}
	for p, data := range e {
		if strings.Contains(p, "/schema/") {
			continue
		}
		for _, m := range refImage.FindAll(data, -1) {
			out[string(m)] = true
		}
	}
	return out
}

// pousser crée un commit dans le dépôt relié. Un texte modifié sur GitHub depuis notre dernier passage n'est
// jamais écrasé (errConflit), sauf si remplacer est vrai : choix explicite au moment de relier le dépôt.
func (s *Service) pousser(ctx context.Context, site accounts.Site, a auteur, avant, apres etat, remplacer bool) error {
	gh, err := s.client(ctx, site.Owner)
	if err != nil {
		return err
	}
	head, items, err := gh.Snapshot(ctx, site.Repo, site.Branch)
	if errors.Is(err, github.ErrEmpty) {
		if err = gh.Init(ctx, site.Repo, lisezMoi(site)); err == nil {
			head, items, err = gh.Snapshot(ctx, site.Repo, site.Branch)
		}
	}
	if err != nil {
		return err
	}
	distant := map[string]string{}
	for _, it := range items {
		if it.Type == "blob" {
			distant[it.Path] = it.SHA
		}
	}
	envoi := map[string][]byte{}
	chemins := map[string]bool{}
	for p := range avant {
		chemins[p] = true
	}
	for p := range apres {
		chemins[p] = true
	}
	for p := range chemins {
		la, voulu, nous := distant[p], empreinte(apres, p), empreinte(avant, p)
		if la == voulu {
			continue
		}
		if la != nous && !remplacer {
			return errConflit
		}
		envoi[p] = apres[p] // nil : supprimé ici aussi
	}
	for img := range imagesCitees(apres) {
		if distant[img] != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dossierSite(site.ID), filepath.FromSlash(img)))
		if err != nil {
			continue // image citée mais absente : le site s'affiche sans elle
		}
		envoi[img] = data
	}
	if len(envoi) == 0 {
		return nil
	}
	_, err = gh.Commit(ctx, site.Repo, site.Branch, head, messageCommit(a), envoi)
	return err
}

func empreinte(e etat, p string) string {
	if data, ok := e[p]; ok {
		return github.BlobSHA(data)
	}
	return ""
}

// messageCommit garde le format des sites suivis par Maël (« contenu: page … », « Par: … »).
func messageCommit(a auteur) string {
	objet := "contenu: page " + a.page
	if a.note != "" {
		objet = "site: " + a.note
	}
	return objet + "\n\nPar: " + a.email
}

func lisezMoi(site accounts.Site) string {
	return "# " + site.Name + "\n\nContenu du site, enregistré par le panel CMS : `content/` (textes en JSON) et `uploads/` (photos).\n"
}

// client renvoie un accès GitHub au nom du propriétaire du site.
func (s *Service) client(ctx context.Context, email string) (*github.Client, error) {
	_, scelle, err := s.Comptes.GitHub(ctx, email)
	if errors.Is(err, accounts.ErrNotFound) {
		return nil, errSansJeton
	}
	if err != nil {
		return nil, err
	}
	jeton, err := s.Coffre.Unseal(email, scelle)
	if err != nil {
		log.Printf("studio : jeton GitHub illisible : %v", err)
		return nil, errSansJeton
	}
	return &github.Client{API: s.GitHubAPI, Token: jeton}, nil
}

// Direct branche l'enregistrement d'une page (PUT /api/pages/{id}) sur les sites créés depuis le panel.
// nil pour un site de sites.yaml : il garde sa publication habituelle.
func (s *Service) Direct(r *http.Request) api.DirectSave {
	c, ok := s.Acces(r)
	if !ok || c.Site == nil {
		return nil
	}
	return func(r *http.Request, pageID, path string, content []byte) error {
		ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
		defer cancel()
		defer s.verrou(c.ID)()
		changes := etat{path: content}
		if m, err := lireManifeste(c.Dir); err == nil && m.Constructeur {
			s.aJour(c.Dir, m, changes)
		}
		err := s.enregistrer(ctx, *c.Site, auteur{email: c.Compte.Email, page: pageID}, changes)
		if code, msg := expliquer(err); msg != "" {
			return &api.UserError{Code: code, Message: msg}
		}
		return err
	}
}

// maxPhotosClient : large pour un vrai site, mais une clé volée ne remplit pas le disque du serveur.
const maxPhotosClient = 500 << 20

// PlaceImages refuse un envoi quand les photos du site ont atteint leur limite.
func (s *Service) PlaceImages(r *http.Request) error {
	c, ok := s.Acces(r)
	if !ok {
		return nil
	}
	max := int64(0)
	if c.Site != nil {
		max = s.limitesDuSite(r.Context(), *c.Site).Images
	}
	if max == 0 && c.Compte.Role == accounts.RoleClient {
		max = maxPhotosClient
	}
	if max > 0 && poids(filepath.Join(c.Dir, "uploads")) >= max {
		return errPlace
	}
	return nil
}

func poids(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, e := d.Info(); e == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}
