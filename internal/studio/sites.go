package studio

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
	"github.com/Mayel-0/CMS-Pannel/internal/versions"
)

const (
	pageSite   = "site" // « page » d'une version qui touche tout le site
	maxNomSite = 80
	dossierMod = 0o755
)

func lireManifeste(dir string) (blocs.Manifeste, error) {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(blocs.ManifestPath)))
	if err != nil {
		return blocs.Manifeste{}, err
	}
	m, err := blocs.Lire(raw)
	m.AvecDesign()
	return m, err
}

// fichiersAJour montre à l'éditeur un site créé dans le panel avec les réglages d'aujourd'hui (schémas, page « Design »),
// même s'il date d'une version d'avant. Rien n'est écrit avant le prochain enregistrement (aJour).
type fichiersAJour struct {
	store.ContentStore
	m blocs.Manifeste
}

func (f fichiersAJour) Read(p string) ([]byte, error) {
	if raw, ok := blocs.Schemas()[p]; ok {
		return raw, nil
	}
	if p == blocs.ManifestPath {
		return blocs.Encoder(f.m), nil
	}
	raw, err := f.ContentStore.Read(p)
	if err != nil && p == blocs.DesignPath {
		global, _ := f.ContentStore.Read("content/global.json")
		return blocs.Encoder(blocs.DesignDuSite(nil, blocs.Objet(global))), nil
	}
	return raw, err
}

// Fichiers donne accès au contenu du site d'une requête, une fois le droit vérifié.
func (s *Service) Fichiers(c Cible) (store.ContentStore, error) {
	st, err := store.NewLocal(c.Dir)
	if err != nil || c.Site == nil {
		return st, err
	}
	m, err := lireManifeste(c.Dir)
	if err != nil || !m.Constructeur {
		return st, nil //nolint:nilerr // manifeste illisible : l'API le dira
	}
	return fichiersAJour{st, m}, nil
}

// aJour ajoute aux changements les schémas, le manifeste et le design d'un site créé dans le panel.
func (s *Service) aJour(dir string, m blocs.Manifeste, changes etat) {
	for k, v := range blocs.Schemas() {
		changes[k] = v
	}
	changes[blocs.ManifestPath] = blocs.Encoder(m)
	if _, change := changes[blocs.DesignPath]; !change && s.fichier(dir, blocs.DesignPath) == nil {
		changes[blocs.DesignPath] = blocs.Encoder(blocs.DesignDuSite(nil, blocs.Objet(s.fichier(dir, "content/global.json"))))
	}
}

func demande(code int, msg string) error { return &api.UserError{Code: code, Message: msg} }

// nouveauSite réserve un identifiant et vérifie la limite de sites du compte.
func (s *Service) nouveauSite(ctx context.Context, acc accounts.Account, nom string) (accounts.Site, error) {
	nom, ok := blocs.Label(nom, maxNomSite)
	if !ok {
		return accounts.Site{}, demande(http.StatusBadRequest, "Donnez un nom au site (80 caractères au plus).")
	}
	lim := limitesDe(acc.Role)
	if lim.Sites > 0 {
		miens, err := s.Comptes.SitesOf(ctx, acc.Email)
		if err != nil {
			return accounts.Site{}, err
		}
		if len(miens) >= lim.Sites {
			return accounts.Site{}, demande(http.StatusConflict, "Vous avez atteint le nombre de sites de votre compte. Supprimez-en un pour en créer un autre.")
		}
		tous, err := s.Comptes.SitesOf(ctx, "")
		if err != nil {
			return accounts.Site{}, err
		}
		if lim.SitesTotal > 0 && len(tous) >= lim.SitesTotal {
			return accounts.Site{}, errComplet
		}
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return accounts.Site{}, err
	}
	base := blocs.Slug(nom)
	if base == "" {
		base = "site"
	}
	return accounts.Site{ID: base + "-" + hex.EncodeToString(b), Owner: acc.Email, Name: nom, Mode: accounts.ModeFichiers, Created: s.now()}, nil
}

// installer écrit un nouveau site, le relie à GitHub si demandé, puis l'enregistre. En cas d'échec, rien ne reste.
func (s *Service) installer(ctx context.Context, site accounts.Site, a auteur, textes, images etat) (err error) {
	dir := s.dossierSite(site.ID)
	if err := os.MkdirAll(filepath.Join(dir, "content"), dossierMod); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
			_ = os.RemoveAll(s.dossierVersions(site.ID))
		}
	}()
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), dossierMod); err != nil {
		return err
	}
	if err := ecrireImages(dir, images); err != nil {
		return err
	}
	if err := s.enregistrer(ctx, site, a, textes); err != nil {
		return err
	}
	s.creation.Lock()
	defer s.creation.Unlock()
	proprio, err := s.Comptes.Get(ctx, site.Owner) // supprimé ou coupé pendant la création
	if err != nil {
		return err
	}
	if lim := limitesDe(proprio.Role); lim.SitesTotal > 0 {
		tous, err := s.Comptes.SitesOf(ctx, "")
		if err != nil {
			return err
		}
		if len(tous) >= lim.SitesTotal {
			return errComplet
		}
	}
	return s.Comptes.AddSite(ctx, site)
}

type demandeSite struct {
	Nom       string               `json:"nom"`
	Mode      string               `json:"mode"`
	Theme     string               `json:"theme"`
	Pages     []blocs.NouvellePage `json:"pages"`
	Depot     string               `json:"depot"`     // « compte/depot » déjà existant
	Nouveau   string               `json:"nouveau"`   // ou nom d'un dépôt privé à créer
	Branche   string               `json:"branche"`   // vide = branche principale
	Recuperer bool                 `json:"recuperer"` // le dépôt contient déjà un site : le reprendre
}

func (s *Service) creerSite(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in demandeSite
	if !lire(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
	defer cancel()
	site, err := s.creer(ctx, acc, in)
	if err != nil {
		echec(w, "création de site", err)
		return
	}
	repondre(w, http.StatusCreated, map[string]string{"id": site.ID})
}

func (s *Service) creer(ctx context.Context, acc accounts.Account, in demandeSite) (accounts.Site, error) {
	// Une création à la fois par compte : la limite de sites ne se contourne pas avec deux requêtes simultanées, et un
	// GitHub lent chez l'un ne fait pas attendre les autres.
	rendre, err := s.monTour(ctx, acc.Email)
	if err != nil {
		return accounts.Site{}, err
	}
	defer rendre()
	site, err := s.nouveauSite(ctx, acc, in.Nom)
	if err != nil {
		return site, err
	}
	var textes, images etat
	note := "Création du site"
	if in.Mode == accounts.ModeGitHub {
		if site.Repo, site.Branch, err = s.choisirDepot(ctx, acc.Email, in.Depot, in.Nouveau, in.Branche, site.Name); err != nil {
			return site, err
		}
		site.Mode = accounts.ModeGitHub
	} else if in.Mode != accounts.ModeFichiers {
		return site, demande(http.StatusBadRequest, "Choisissez comment enregistrer le site : fichiers ou GitHub.")
	}
	if in.Recuperer {
		if site.Mode != accounts.ModeGitHub {
			return site, demande(http.StatusBadRequest, msgIncomplet)
		}
		if textes, images, err = s.lireDepot(ctx, site); err != nil {
			return site, err
		}
		note = "Site récupéré depuis GitHub"
	} else {
		if site.Mode == accounts.ModeGitHub {
			if err := s.refuserSiteExistant(ctx, site); err != nil {
				return site, err
			}
		}
		if textes, err = blocs.Creer(blocs.Demande{Nom: site.Name, Theme: in.Theme, Pages: in.Pages}); err != nil {
			return site, demande(http.StatusBadRequest, err.Error())
		}
	}
	return site, s.installer(ctx, site, auteur{acc.Email, pageSite, note}, textes, images)
}

func (s *Service) reglerSite(w http.ResponseWriter, r *http.Request, c Cible) {
	var in struct {
		Nom    *string `json:"nom"`
		Public *bool   `json:"public"`
	}
	if !lire(w, r, &in) {
		return
	}
	defer s.verrou(c.ID)()
	site, err := s.Comptes.Site(r.Context(), c.ID) // relu sous le verrou
	if err != nil {
		echec(w, "réglage du site", err)
		return
	}
	if in.Nom != nil {
		nom, ok := blocs.Label(*in.Nom, maxNomSite)
		if !ok {
			erreur(w, http.StatusBadRequest, "Donnez un nom au site (80 caractères au plus).")
			return
		}
		site.Name = nom
	}
	if in.Public != nil {
		// Mettre une page en ligne sur le domaine du panel engage l'administrateur : lui seul décide.
		if c.Compte.Role != accounts.RoleAdmin {
			erreur(w, http.StatusForbidden, "La mise en ligne est décidée par l'administrateur. Vous pouvez télécharger votre site et l'héberger où vous voulez.")
			return
		}
		site.Public = *in.Public
	}
	if err := s.Comptes.UpdateSite(r.Context(), site); err != nil {
		echec(w, "réglage du site", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Réglages enregistrés."})
}

// supprimerSite range le site dans corbeille/ : récupérable à la main. Le dépôt GitHub n'est jamais touché.
func (s *Service) supprimerSite(w http.ResponseWriter, r *http.Request, c Cible) {
	defer s.verrou(c.ID)()
	infos, err := s.Comptes.List(r.Context())
	if err != nil {
		echec(w, "suppression du site", err)
		return
	}
	for _, i := range infos {
		if i.SiteID == c.ID && i.Role == accounts.RoleClient && !i.Revoked {
			erreur(w, http.StatusConflict, "Un client utilise ce site. Coupez d'abord son accès dans « Comptes ».")
			return
		}
	}
	if err := s.Comptes.RemoveSite(r.Context(), c.ID); err != nil {
		echec(w, "suppression du site", err)
		return
	}
	if c.Site.Owner == c.Compte.Email && c.Compte.Role == accounts.RoleCreateur {
		// Compte d'essai : ses données partent vraiment, elles n'ont pas à rester sur le serveur.
		for _, d := range []string{c.Dir, s.dossierVersions(c.ID)} {
			if err := os.RemoveAll(d); err != nil {
				log.Printf("studio : effacement de %s : %v", c.ID, err)
			}
		}
	} else if err := s.jeter(c.ID); err != nil {
		log.Printf("studio : mise à la corbeille de %s : %v", c.ID, err)
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Site supprimé."})
}

// supprimerCompte efface un compte d'essai et tout ce qu'il a créé. Les dépôts GitHub ne sont pas touchés.
func (s *Service) supprimerCompte(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	if acc.Role != accounts.RoleCreateur {
		erreur(w, http.StatusConflict, "Un compte administrateur se supprime en ligne de commande.")
		return
	}
	s.creation.Lock() // aucun site ne se crée pendant l'effacement
	defer s.creation.Unlock()
	sites, err := s.Comptes.SitesOf(r.Context(), acc.Email)
	if err != nil {
		echec(w, "suppression de compte", err)
		return
	}
	infos, err := s.Comptes.List(r.Context())
	if err != nil {
		echec(w, "suppression de compte", err)
		return
	}
	for _, site := range sites {
		for _, i := range infos {
			if i.SiteID == site.ID && i.Role == accounts.RoleClient && !i.Revoked {
				erreur(w, http.StatusConflict, "L'administrateur a confié un de vos sites à quelqu'un : demandez-lui de le reprendre d'abord.")
				return
			}
		}
	}
	for _, site := range sites {
		if err := s.effacer(r.Context(), site.ID); err != nil {
			echec(w, "suppression de compte", err)
			return
		}
	}
	if err := s.Comptes.DeleteCreator(r.Context(), acc.Email); err != nil {
		echec(w, "suppression de compte", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Votre compte et vos sites sont effacés."})
}

func (s *Service) effacer(ctx context.Context, id string) error {
	defer s.verrou(id)()
	if err := s.Comptes.RemoveSite(ctx, id); err != nil {
		return err
	}
	return errors.Join(os.RemoveAll(s.dossierSite(id)), os.RemoveAll(s.dossierVersions(id)))
}

func (s *Service) jeter(id string) error {
	dest := filepath.Join(s.Dossier, "corbeille", id+"-"+s.now().UTC().Format("20060102T150405"))
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	if err := os.Rename(s.dossierSite(id), filepath.Join(dest, "site")); err != nil {
		return err
	}
	err := os.Rename(s.dossierVersions(id), filepath.Join(dest, "versions"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ——— Pages ———

func (s *Service) creerPage(w http.ResponseWriter, r *http.Request, c Cible) {
	var in blocs.NouvellePage
	if !lire(w, r, &in) {
		return
	}
	var id string
	s.structure(w, r, c, func(m *blocs.Manifeste) (etat, string, error) {
		p, files, err := m.Ajouter(in.Label, in.Modele)
		if err != nil {
			return nil, "", demande(http.StatusBadRequest, err.Error())
		}
		id = p.ID
		return files, "Page « " + p.Label + " » ajoutée", nil
	}, func() any { return map[string]string{"id": id} })
}

func (s *Service) reglerPage(w http.ResponseWriter, r *http.Request, c Cible) {
	var in struct {
		Nom    *string `json:"nom"`
		Masque *bool   `json:"masque"`
		Place  *int    `json:"place"` // rang voulu parmi les pages (0 = juste après l'accueil)
	}
	if !lire(w, r, &in) {
		return
	}
	id := r.PathValue("page")
	s.structure(w, r, c, func(m *blocs.Manifeste) (etat, string, error) {
		i := rang(*m, id)
		if i < 0 || !m.Pages[i].Blocs {
			return nil, "", demande(http.StatusNotFound, "Cette page n'existe pas.")
		}
		if in.Nom != nil {
			nom, ok := blocs.Label(*in.Nom, 60)
			if !ok {
				return nil, "", demande(http.StatusBadRequest, blocs.ErrLabel.Error())
			}
			m.Pages[i].Label = nom // l'adresse ne change pas : les liens déjà partagés restent bons
		}
		if in.Masque != nil && id != blocs.AccueilID {
			m.Pages[i].Masque = *in.Masque
		}
		if in.Place != nil {
			deplacer(m, id, *in.Place)
		}
		return etat{}, "Pages réorganisées", nil
	}, nil)
}

func rang(m blocs.Manifeste, id string) int {
	for i, p := range m.Pages {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// deplacer range la page au rang voulu, entre l'accueil (toujours premier) et « Infos du site » (toujours dernier).
func deplacer(m *blocs.Manifeste, id string, place int) {
	var tete, libres, queue []blocs.Page
	var page blocs.Page
	for _, p := range m.Pages {
		switch {
		case p.ID == blocs.AccueilID:
			tete = append(tete, p)
		case p.ID == blocs.GlobalID || p.ID == blocs.DesignID:
			queue = append(queue, p)
		case p.ID == id:
			page = p
		default:
			libres = append(libres, p)
		}
	}
	if page.ID == "" {
		return
	}
	place = max(0, min(place, len(libres)))
	out := append(append(tete, libres[:place]...), page)
	m.Pages = append(append(out, libres[place:]...), queue...)
}

func (s *Service) supprimerPage(w http.ResponseWriter, r *http.Request, c Cible) {
	id := r.PathValue("page")
	s.structure(w, r, c, func(m *blocs.Manifeste) (etat, string, error) {
		i := rang(*m, id)
		if i < 0 {
			return nil, "", demande(http.StatusNotFound, "Cette page n'existe pas.")
		}
		p := m.Pages[i]
		if !p.Blocs || id == blocs.AccueilID || id == blocs.GlobalID {
			return nil, "", demande(http.StatusConflict, "Cette page ne peut pas être supprimée.")
		}
		m.Pages = append(m.Pages[:i], m.Pages[i+1:]...)
		return etat{"content/" + p.File: nil}, "Page « " + p.Label + " » supprimée", nil
	}, nil)
}

// structure change le manifeste d'un site en blocs, sous verrou, en une seule version.
func (s *Service) structure(w http.ResponseWriter, r *http.Request, c Cible, f func(*blocs.Manifeste) (etat, string, error), reponse func() any) {
	ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
	defer cancel()
	defer s.verrou(c.ID)()
	m, err := lireManifeste(c.Dir)
	if err != nil {
		echec(w, "manifeste", err)
		return
	}
	if !m.Constructeur {
		erreur(w, http.StatusConflict, "Les pages de ce site viennent de son propre code : elles s'ajoutent dans le code du site.")
		return
	}
	changes, note, err := f(&m)
	if err != nil {
		echec(w, "pages", err)
		return
	}
	s.aJour(c.Dir, m, changes)
	err = s.enregistrer(ctx, *c.Site, auteur{c.Compte.Email, pageSite, note}, changes)
	if err != nil && !errors.Is(err, api.ErrUnchanged) {
		echec(w, "pages", err)
		return
	}
	if reponse == nil {
		repondre(w, http.StatusOK, map[string]string{"message": "Pages enregistrées."})
		return
	}
	repondre(w, http.StatusCreated, reponse())
}

// restaurer remet les textes d'une version. C'est un nouvel enregistrement : rien n'est effacé de l'historique.
func (s *Service) restaurer(w http.ResponseWriter, r *http.Request, c Cible) {
	ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
	defer cancel()
	defer s.verrou(c.ID)()
	v, files, err := versions.Files(s.dossierVersions(c.ID), r.PathValue("version"))
	if errors.Is(err, versions.ErrNotFound) {
		erreur(w, http.StatusNotFound, "Cette version n'existe plus.")
		return
	}
	if err != nil {
		echec(w, "restauration", err)
		return
	}
	actuel, err := lireEtat(c.Dir)
	if err != nil {
		echec(w, "restauration", err)
		return
	}
	changes := etat{}
	for p := range actuel {
		changes[p] = nil
	}
	for p, t := range files {
		changes[p] = []byte(t)
	}
	quand := v.Date.In(paris()).Format("02/01/2006 à 15:04")
	err = s.enregistrer(ctx, *c.Site, auteur{c.Compte.Email, pageSite, "Retour à la version du " + quand}, changes)
	if errors.Is(err, api.ErrUnchanged) {
		repondre(w, http.StatusOK, map[string]string{"message": "Le site est déjà dans cet état."})
		return
	}
	if err != nil {
		echec(w, "restauration", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Version restaurée."})
}

// ——— Aperçu et mise en ligne ———

func (s *Service) fichier(dir, rel string) []byte {
	raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	return raw
}

// apercu renvoie l'intérieur d'une page avec le brouillon en cours, sans rien écrire. Le HTML est échappé par
// le gabarit ; l'éditeur l'affiche dans un cadre sans script.
func (s *Service) apercu(w http.ResponseWriter, r *http.Request) {
	c, ok := s.Acces(r)
	if !ok {
		introuvable(w)
		return
	}
	var in struct {
		Page    string         `json:"page"`
		Contenu map[string]any `json:"contenu"`
		Sur     string         `json:"sur"` // page où montrer un design ou des infos en cours
	}
	if !lire(w, r, &in) {
		return
	}
	rendre, err := s.calcul(r.Context(), c.Compte.Email)
	if err != nil {
		echec(w, "aperçu", err)
		return
	}
	defer rendre()
	m, err := lireManifeste(c.Dir)
	if err != nil || !m.Constructeur {
		erreur(w, http.StatusConflict, "Ce site a son propre aperçu.")
		return
	}
	global := blocs.Objet(s.fichier(c.Dir, "content/global.json"))
	design := blocs.DesignDuSite(s.fichier(c.Dir, blocs.DesignPath), global)
	id, contenu := in.Page, in.Contenu
	switch id { // infos du site et design se voient sur une page : celle demandée, sinon l'accueil
	case blocs.GlobalID:
		global, contenu = in.Contenu, nil
	case blocs.DesignID:
		design, contenu = in.Contenu, nil
	}
	if contenu == nil {
		if id = in.Sur; id == "" {
			id = blocs.AccueilID
		}
	}
	p, ok := m.Page(id)
	if !ok || !p.Blocs {
		introuvable(w)
		return
	}
	if contenu == nil {
		contenu = blocs.Objet(s.fichier(c.Dir, path.Join("content", path.Clean("/"+p.File))))
	}
	html, err := blocs.RendreCorps(m, p, contenu, global, blocs.Options{Racine: "/", Apercu: true, Image: func(img string) string {
		return "/api/" + img + "?site=" + c.ID
	}})
	if err != nil {
		echec(w, "aperçu", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"html": string(html), "css": blocs.CSSDesign(design) + blocs.CSSPage(contenu, design)})
}

// cspSite : le site créé n'a aucun script, et ne peut rien appeler. sandbox l'isole en plus du panel,
// servi sur le même domaine (pas de formulaire, pas d'accès au cookie de session).
const cspSite = "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; " +
	"sandbox allow-same-origin allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation"

// public sert un site créé depuis le panel, seulement si l'administrateur l'a mis en ligne.
func (s *Service) public(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", cspSite)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	id := r.PathValue("site")
	site, err := s.Comptes.Site(r.Context(), id)
	if err != nil || !site.Public {
		http.NotFound(w, r)
		return
	}
	dir := s.dossierSite(id)
	m, err := lireManifeste(dir)
	if err != nil || !m.Constructeur {
		http.NotFound(w, r)
		return
	}
	global := blocs.Objet(s.fichier(dir, "content/global.json"))
	design := blocs.DesignDuSite(s.fichier(dir, blocs.DesignPath), global)
	contenuDe := func(p blocs.Page) map[string]any {
		return blocs.Objet(s.fichier(dir, path.Join("content", path.Clean("/"+p.File))))
	}
	feuille := func(css string) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(css))
	}
	chemin := r.PathValue("chemin")
	switch {
	case chemin == "style.css":
		feuille(blocs.CSS(design))
	case strings.HasPrefix(chemin, blocs.StylesPage):
		p, ok := m.Page(strings.TrimSuffix(strings.TrimPrefix(chemin, blocs.StylesPage), ".css"))
		if !ok || !p.Blocs || !strings.HasSuffix(chemin, ".css") {
			http.NotFound(w, r)
			return
		}
		feuille(blocs.CSSPage(contenuDe(p), design))
	case strings.HasPrefix(chemin, "polices/"):
		servirPolice(w, r, strings.TrimPrefix(chemin, "polices/"))
	case imageLocale.MatchString(chemin):
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("Content-Type", typeImage(chemin))
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(chemin)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	default:
		nom := strings.TrimSuffix(chemin, "/")
		if nom != "" && nom == chemin { // /s/x/contact -> /s/x/contact/ : les liens relatifs restent justes
			if _, ok := m.Page(nom); ok {
				http.Redirect(w, r, "/s/"+id+"/"+nom+"/", http.StatusFound)
				return
			}
		}
		if nom == "" {
			nom = blocs.AccueilID
		}
		p, ok := m.Page(nom)
		if !ok || !p.Blocs {
			http.NotFound(w, r)
			return
		}
		html, err := blocs.Rendre(m, p, contenuDe(p), global, blocs.Options{Racine: "/s/" + id + "/", Design: design})
		if err != nil {
			log.Printf("studio : rendu public : %v", err)
			http.Error(w, "Page momentanément indisponible", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(html)
	}
}

func servirPolice(w http.ResponseWriter, r *http.Request, nom string) {
	if !strings.HasSuffix(nom, ".woff2") || strings.Contains(nom, "/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, blocs.Polices(), nom)
}

// Apercu sert la feuille et les polices de l'aperçu (/apercu/…) : rien de propre à un site.
func Apercu(mux *http.ServeMux) {
	mux.HandleFunc("GET /apercu/style.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(blocs.CSSBase()))
	})
	mux.HandleFunc("GET /apercu/polices/{nom}", func(w http.ResponseWriter, r *http.Request) { servirPolice(w, r, r.PathValue("nom")) })
}
