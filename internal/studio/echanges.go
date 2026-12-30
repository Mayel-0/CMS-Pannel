package studio

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
	"github.com/Mayel-0/CMS-Pannel/internal/github"
	"github.com/Mayel-0/CMS-Pannel/internal/photo"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

// Ce qui entre (archive .zip, dépôt GitHub) et ce qui sort (export). Tout ce qui vient d'ailleurs passe par
// `controler` : seulement content/**.json et uploads/*.jpg|png, tailles bornées, schémas respectés.

const (
	maxZip      = 5 << 20 // sous la limite Nginx du panel (6 Mo)
	maxZipLocal = 200 << 20
	maxFichiers = 400
	maxTexte    = 1 << 20
	maxImage    = 5 << 20
	maxDeballe  = 25 << 20
	// maxPixelsImport : environ 80 photos de 1600 × 1200.
	maxPixelsImport = 160 << 20
)

var (
	texteImporte = regexp.MustCompile(`^content/([a-z0-9_-]{1,40}/)?[A-Za-z0-9][A-Za-z0-9._-]{0,99}\.json$`)
	imageLocale  = regexp.MustCompile(`^uploads/[a-z0-9][a-z0-9_-]{0,99}\.(jpg|jpeg|png)$`)
)

func typeImage(p string) string {
	if strings.HasSuffix(p, ".png") {
		return "image/png"
	}
	return "image/jpeg"
}

func paris() *time.Location {
	if l, err := time.LoadLocation("Europe/Paris"); err == nil {
		return l
	}
	return time.Local
}

func ecrireImages(dir string, images etat) error {
	st, err := store.NewLocal(dir)
	if err != nil {
		return err
	}
	for p, data := range images {
		if err := st.Write(p, data); err != nil {
			return fmt.Errorf("%s : %w", p, err)
		}
	}
	return nil
}

// nettoyerImages remplace chaque photo par sa version propre (package photo). Le total de pixels est borné : ouvrir des
// centaines de grandes images occuperait le processeur trop longtemps.
func (s *Service) nettoyerImages(ctx context.Context, images etat) error {
	refus := func(p, raison string) error {
		return demande(http.StatusUnprocessableEntity, "Ce site ne peut pas être repris : "+p+" "+raison+".")
	}
	total := 0
	for p, data := range images {
		_, n, err := photo.Dimensions(data)
		if err != nil {
			return refus(p, "n'est pas une photo JPEG ou PNG lisible, ou elle est trop grande")
		}
		total += n
	}
	if total > maxPixelsImport && !s.Local {
		return demande(http.StatusRequestEntityTooLarge, "Les photos de ce site sont trop grandes au total. Réduisez-les (1600 pixels de large suffisent), puis réessayez.")
	}
	for p, data := range images {
		propre, err := func() ([]byte, error) {
			rendre, err := photo.Reserver(ctx, attenteCalcul)
			if err != nil {
				return nil, errOccupe
			}
			defer rendre()
			return photo.Nettoyer(data)
		}()
		if errors.Is(err, photo.ErrFormat) || errors.Is(err, photo.ErrTaille) {
			return refus(p, "est abîmée ou n'est pas une vraie photo")
		}
		if err != nil {
			return err
		}
		images[p] = propre
	}
	return nil
}

// controler vérifie les textes d'un site venu d'ailleurs. Les messages disent quoi corriger.
func controler(textes etat) error {
	refus := func(format string, a ...any) error {
		return demande(http.StatusUnprocessableEntity, "Ce site ne peut pas être repris : "+fmt.Sprintf(format, a...)+".")
	}
	raw, ok := textes[blocs.ManifestPath]
	if !ok {
		return refus("il manque content/manifest.json, la liste des pages")
	}
	m, err := blocs.Lire(raw)
	if err != nil {
		return refus("content/manifest.json n'est pas un JSON valide")
	}
	if err := m.Valide(); err != nil {
		return refus("%s", err)
	}
	for p, data := range textes {
		if !json.Valid(data) {
			return refus("%s n'est pas un JSON valide", p)
		}
	}
	for _, p := range m.Pages {
		contenu, ok := textes["content/"+p.File]
		if !ok {
			return refus("il manque content/%s", p.File)
		}
		schema, ok := textes["content/"+p.Schema]
		if !ok {
			return refus("il manque content/%s", p.Schema)
		}
		problemes, err := api.ValidateDocument(schema, contenu)
		if err != nil {
			return refus("le schéma content/%s n'est pas utilisable", p.Schema)
		}
		if len(problemes) > 0 {
			return refus("content/%s ne respecte pas son schéma (%s)", p.File, strings.TrimSuffix(problemes[0], "."))
		}
	}
	return nil
}

// ——— Archive .zip ———

func (s *Service) importerZip(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	limite := int64(maxZip)
	if s.Local {
		limite = maxZipLocal
	}
	rendre, err := s.calcul(r.Context(), acc.Email)
	if err != nil {
		echec(w, "import", err)
		return
	}
	defer rendre()
	r.Body = http.MaxBytesReader(w, r.Body, limite+(64<<10))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var gros *http.MaxBytesError
		if errors.As(err, &gros) {
			erreur(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("L'archive est trop lourde (%d Mo au plus). Reliez plutôt un dépôt GitHub.", limite>>20))
			return
		}
		erreur(w, http.StatusBadRequest, "Aucune archive n'a été reçue.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, h, err := r.FormFile("file")
	if err != nil {
		erreur(w, http.StatusBadRequest, "Aucune archive n'a été reçue.")
		return
	}
	defer f.Close()
	maxTextes := limitesDe(acc.Role).Contenu
	if maxTextes == 0 {
		maxTextes = maxDeballe
	}
	textes, images, err := deballer(f, h.Size, maxTextes)
	if err == nil {
		err = controler(textes)
	}
	if err == nil {
		err = s.nettoyerImages(r.Context(), images)
	}
	if err != nil {
		echec(w, "import", err)
		return
	}
	site, err := s.nouveauSite(r.Context(), acc, r.FormValue("nom"))
	if err == nil {
		err = s.installer(r.Context(), site, auteur{acc.Email, pageSite, "Site importé depuis une archive"}, textes, images)
	}
	if err != nil {
		echec(w, "import", err)
		return
	}
	repondre(w, http.StatusCreated, map[string]string{"id": site.ID})
}

// deballer lit une archive sans rien écrire. Un dossier unique autour du site est accepté (« mon-site/content/… »).
func deballer(f io.ReaderAt, size, maxTextes int64) (textes, images etat, err error) {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return nil, nil, demande(http.StatusBadRequest, "Ce fichier n'est pas une archive .zip lisible.")
	}
	racine := ""
	for _, e := range zr.File {
		if p, ok := strings.CutSuffix(e.Name, blocs.ManifestPath); ok && (p == "" || strings.Count(p, "/") == 1 && strings.HasSuffix(p, "/")) {
			racine = p
		}
	}
	textes, images = etat{}, etat{}
	reste := int64(maxDeballe)
	for _, e := range zr.File {
		p, ok := strings.CutPrefix(e.Name, racine)
		if !ok || !e.Mode().IsRegular() {
			continue
		}
		dest, limite := textes, int64(maxTexte)
		if imageLocale.MatchString(p) {
			dest, limite = images, maxImage
		} else if !texteImporte.MatchString(p) {
			continue // code, HTML, fichiers cachés : ignorés
		}
		if len(textes)+len(images) >= maxFichiers {
			return nil, nil, demande(http.StatusRequestEntityTooLarge, "L'archive contient trop de fichiers.")
		}
		data, err := lireBorne(e, min(limite, reste))
		if err != nil {
			return nil, nil, demande(http.StatusRequestEntityTooLarge, "Un fichier de l'archive est trop lourd ou illisible : "+p+".")
		}
		reste -= int64(len(data))
		if limite == maxTexte {
			if maxTextes -= int64(len(data)); maxTextes < 0 {
				return nil, nil, errPlace
			}
		}
		dest[p] = data
	}
	return textes, images, nil
}

// lireBorne ne se fie pas à la taille annoncée par l'archive (« bombe » de décompression).
func lireBorne(e *zip.File, limite int64) ([]byte, error) {
	rc, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limite+1))
	if err == nil && int64(len(data)) > limite {
		err = errors.New("trop lourd")
	}
	return data, err
}

// exporter donne le site entier : les pages HTML prêtes à héberger, et content/ + uploads/ pour le reprendre ailleurs.
// L'archive est fabriquée d'abord, puis envoyée : une connexion lente ne garde ni le verrou du site ni la place de calcul.
func (s *Service) exporter(w http.ResponseWriter, r *http.Request, c Cible) {
	rendre, err := s.calcul(r.Context(), c.Compte.Email)
	if err != nil {
		echec(w, "export", err)
		return
	}
	tmp, err := func() (*os.File, error) {
		defer rendre()
		defer s.verrou(c.ID)()
		return archive(c.Dir)
	}()
	if err != nil {
		echec(w, "export", err)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+c.ID+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, tmp)
}

func archive(dir string) (tmp *os.File, err error) {
	files, err := lireEtat(dir)
	if err != nil {
		return nil, err
	}
	m, err := lireManifeste(dir)
	if err != nil {
		return nil, err
	}
	if m.Constructeur {
		global := blocs.Objet(files["content/global.json"])
		design := blocs.DesignDuSite(files[blocs.DesignPath], global)
		files["style.css"] = []byte(blocs.CSS(design))
		for _, p := range m.Pages {
			if !p.Blocs {
				continue
			}
			nom, op := p.ID+"/index.html", blocs.Options{Racine: "../", Fichiers: true, Design: design}
			if p.ID == blocs.AccueilID {
				nom, op.Racine = "index.html", "./"
			}
			contenu := blocs.Objet(files["content/"+p.File])
			if files[nom], err = blocs.Rendre(m, p, contenu, global, op); err != nil {
				return nil, err
			}
			if css := blocs.CSSPage(contenu, design); css != "" {
				files[blocs.StylesPage+p.ID+".css"] = []byte(css)
			}
		}
		_ = fs.WalkDir(blocs.Polices(), ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && (strings.HasSuffix(p, ".woff2") || strings.HasPrefix(p, "OFL")) {
				files["polices/"+p], _ = fs.ReadFile(blocs.Polices(), p)
			}
			return nil
		})
	}
	if tmp, err = os.CreateTemp("", "export-*.zip"); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	zw := zip.NewWriter(tmp)
	for p, data := range files {
		if err := ajouter(zw, p, data, zip.Deflate); err != nil {
			return nil, err
		}
	}
	images, _ := os.ReadDir(filepath.Join(dir, "uploads"))
	for _, e := range images {
		p := "uploads/" + e.Name()
		if !imageLocale.MatchString(p) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "uploads", e.Name()))
		if err != nil {
			return nil, err
		}
		if err := ajouter(zw, p, data, zip.Store); err != nil { // déjà compressée
			return nil, err
		}
	}
	return tmp, zw.Close()
}

func ajouter(zw *zip.Writer, p string, data []byte, methode uint16) error {
	f, err := zw.CreateHeader(&zip.FileHeader{Name: p, Method: methode, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// ——— GitHub ———

// choisirDepot renvoie le dépôt et la branche : un dépôt existant où le jeton peut écrire, ou un nouveau, privé.
func (s *Service) choisirDepot(ctx context.Context, email, depot, nouveau, branche, nom string) (string, string, error) {
	gh, err := s.client(ctx, email)
	if err != nil {
		return "", "", err
	}
	var repo github.Repo
	if nouveau != "" {
		if !github.ValidName(nouveau) {
			return "", "", demande(http.StatusBadRequest, "Nom de dépôt : lettres, chiffres, tirets et points seulement.")
		}
		repo, err = gh.CreateRepo(ctx, nouveau, "Contenu du site "+nom)
		if err != nil {
			if _, msg := expliquer(err); msg == "" || errors.Is(err, github.ErrAccess) {
				return "", "", demande(http.StatusConflict, "GitHub n'a pas créé ce dépôt : le nom est peut-être déjà pris, ou le jeton n'a pas ce droit. Créez-le sur GitHub, puis choisissez-le dans la liste.")
			}
			return "", "", err
		}
	} else {
		if !github.ValidRepo(depot) {
			return "", "", demande(http.StatusBadRequest, "Choisissez un dépôt GitHub (« compte/depot »).")
		}
		if repo, err = gh.Repo(ctx, depot); err != nil {
			return "", "", err
		}
	}
	if branche == "" {
		branche = repo.Branch
	}
	if branche == "" {
		branche = "main"
	}
	if !github.ValidRepo(repo.FullName) || !github.ValidBranch(branche) {
		return "", "", demande(http.StatusBadRequest, "Ce nom de branche n'est pas valable.")
	}
	return repo.FullName, branche, nil
}

// refuserSiteExistant évite d'écraser un site déjà présent dans le dépôt : la personne doit choisir.
func (s *Service) refuserSiteExistant(ctx context.Context, site accounts.Site) error {
	gh, err := s.client(ctx, site.Owner)
	if err != nil {
		return err
	}
	_, items, err := gh.Snapshot(ctx, site.Repo, site.Branch)
	if errors.Is(err, github.ErrEmpty) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, it := range items {
		if strings.HasPrefix(it.Path, "content/") {
			return demande(http.StatusConflict, "Ce dépôt contient déjà un dossier « content ». Choisissez « Reprendre le site du dépôt », ou un autre dépôt.")
		}
	}
	return nil
}

// lireDepot télécharge content/ et uploads/ d'un dépôt, puis les contrôle.
func (s *Service) lireDepot(ctx context.Context, site accounts.Site) (textes, images etat, err error) {
	gh, err := s.client(ctx, site.Owner)
	if err != nil {
		return nil, nil, err
	}
	_, items, err := gh.Snapshot(ctx, site.Repo, site.Branch)
	if errors.Is(err, github.ErrEmpty) {
		return nil, nil, demande(http.StatusConflict, "Ce dépôt est vide : il n'y a pas de site à reprendre.")
	}
	if err != nil {
		return nil, nil, err
	}
	textes, images = etat{}, etat{}
	var total int64
	for _, it := range items {
		if it.Type != "blob" || it.Mode == "120000" { // liens symboliques ignorés
			continue
		}
		dest, limite := textes, int64(maxTexte)
		if imageLocale.MatchString(it.Path) {
			dest, limite = images, maxImage
		} else if !texteImporte.MatchString(it.Path) {
			continue
		}
		total += it.Size
		if it.Size > limite || total > maxDeballe || len(textes)+len(images) >= maxFichiers {
			return nil, nil, demande(http.StatusRequestEntityTooLarge, "Le site de ce dépôt est trop lourd pour être repris ici ("+it.Path+").")
		}
		if dest[it.Path], err = s.blob(ctx, gh, site, it); err != nil {
			return nil, nil, err
		}
	}
	if err := controler(textes); err != nil {
		return nil, nil, err
	}
	return textes, images, s.nettoyerImages(ctx, images)
}

// blob évite de retélécharger ce qui est déjà là, à l'identique.
func (s *Service) blob(ctx context.Context, gh *github.Client, site accounts.Site, it github.Item) ([]byte, error) {
	if data, err := os.ReadFile(filepath.Join(s.dossierSite(site.ID), filepath.FromSlash(it.Path))); err == nil && github.BlobSHA(data) == it.SHA {
		return data, nil
	}
	return gh.Blob(ctx, site.Repo, it.SHA)
}

// lierGitHub relie un site déjà créé à un dépôt. « envoyer » : le site d'ici part dans le dépôt ;
// « recuperer » : le site du dépôt remplace celui d'ici (l'ancien reste dans les versions).
func (s *Service) lierGitHub(w http.ResponseWriter, r *http.Request, c Cible) {
	var in struct {
		Depot   string `json:"depot"`
		Nouveau string `json:"nouveau"`
		Branche string `json:"branche"`
		Sens    string `json:"sens"`
	}
	if !lire(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
	defer cancel()
	rendre, err := s.monTour(ctx, c.Compte.Email)
	if err != nil {
		echec(w, "liaison GitHub", err)
		return
	}
	defer rendre()
	defer s.verrou(c.ID)()
	site := *c.Site
	if site.Repo, site.Branch, err = s.choisirDepot(ctx, site.Owner, in.Depot, in.Nouveau, in.Branche, site.Name); err != nil {
		echec(w, "liaison GitHub", err)
		return
	}
	site.Mode = accounts.ModeGitHub
	if in.Sens == "recuperer" {
		err = s.reprendre(ctx, site, c.Compte.Email)
	} else {
		var actuel etat
		if err = s.refuserSiteExistant(ctx, site); err == nil {
			if actuel, err = lireEtat(c.Dir); err == nil {
				err = s.pousser(ctx, site, auteur{c.Compte.Email, pageSite, "Site relié à ce dépôt"}, nil, actuel, true)
			}
		}
	}
	if err == nil {
		err = s.Comptes.UpdateSite(ctx, site)
	}
	if err != nil {
		echec(w, "liaison GitHub", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Site relié à " + site.Repo + "."})
}

// reprendre remplace le site d'ici par celui du dépôt, sans rien pousser.
func (s *Service) reprendre(ctx context.Context, site accounts.Site, email string) error {
	textes, images, err := s.lireDepot(ctx, site)
	if err != nil {
		return err
	}
	if err := ecrireImages(s.dossierSite(site.ID), images); err != nil {
		return err
	}
	actuel, err := lireEtat(s.dossierSite(site.ID))
	if err != nil {
		return err
	}
	for p := range actuel {
		if _, ok := textes[p]; !ok {
			textes[p] = nil
		}
	}
	site.Mode = accounts.ModeFichiers // écriture ici seulement : le dépôt a déjà ce contenu
	err = s.enregistrer(ctx, site, auteur{email, pageSite, "Site récupéré depuis GitHub"}, textes)
	if errors.Is(err, api.ErrUnchanged) {
		return nil
	}
	return err
}

func (s *Service) recuperer(w http.ResponseWriter, r *http.Request, c Cible) {
	if c.Site.Mode != accounts.ModeGitHub {
		erreur(w, http.StatusConflict, "Ce site n'est pas relié à GitHub.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), delaiRequete)
	defer cancel()
	rendre, err := s.monTour(ctx, c.Compte.Email)
	if err != nil {
		echec(w, "récupération", err)
		return
	}
	defer rendre()
	defer s.verrou(c.ID)()
	if err := s.reprendre(ctx, *c.Site, c.Compte.Email); err != nil {
		echec(w, "récupération", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Le site est à jour avec GitHub."})
}

func (s *Service) delierGitHub(w http.ResponseWriter, r *http.Request, c Cible) {
	defer s.verrou(c.ID)()
	site := *c.Site
	site.Mode, site.Repo, site.Branch = accounts.ModeFichiers, "", ""
	if err := s.Comptes.UpdateSite(r.Context(), site); err != nil {
		echec(w, "déliaison GitHub", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Le site s'enregistre maintenant en fichiers. Le dépôt GitHub n'a pas été touché."})
}

// connecterGitHub garde un jeton collé par la personne, après l'avoir essayé. Il n'est jamais renvoyé ni journalisé.
func (s *Service) connecterGitHub(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	var in struct {
		Jeton string `json:"jeton"`
	}
	if !lire(w, r, &in) {
		return
	}
	jeton := strings.TrimSpace(in.Jeton)
	if len(jeton) < 20 || len(jeton) > 300 || strings.ContainsAny(jeton, " \r\n\t") {
		erreur(w, http.StatusBadRequest, "Ce n'est pas un jeton GitHub (il commence par « github_pat_ » ou « ghp_ »).")
		return
	}
	login, err := s.garderJeton(r.Context(), acc.Email, jeton)
	if err != nil {
		echec(w, "connexion GitHub", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"login": login})
}

func (s *Service) garderJeton(ctx context.Context, email, jeton string) (string, error) {
	login, err := (&github.Client{API: s.GitHubAPI, Token: jeton}).Login(ctx)
	if err != nil {
		return "", err
	}
	scelle, err := s.Coffre.Seal(email, jeton)
	if err != nil {
		return "", err
	}
	return login, s.Comptes.PutGitHub(ctx, email, login, scelle)
}

func (s *Service) oublierGitHub(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	if err := s.Comptes.DeleteGitHub(r.Context(), acc.Email); err != nil {
		echec(w, "déconnexion GitHub", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"message": "Le jeton a été effacé d'ici. Pensez à le révoquer aussi sur GitHub."})
}

func (s *Service) depots(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	gh, err := s.client(r.Context(), acc.Email)
	if err != nil {
		echec(w, "dépôts", err)
		return
	}
	list, err := gh.Repos(r.Context())
	if err != nil {
		echec(w, "dépôts", err)
		return
	}
	type depot struct {
		Nom   string `json:"nom"`
		Prive bool   `json:"prive"`
	}
	out := []depot{}
	for _, d := range list {
		out = append(out, depot{d.FullName, d.Private})
	}
	repondre(w, http.StatusOK, map[string]any{"depots": out})
}

type demandeAppareil struct {
	secret  string
	expire  time.Time
	suivant time.Time
	pause   time.Duration
}

// appareils : connexions GitHub par code en attente, une par compte. Le secret reste sur le serveur.
type appareils struct {
	mu sync.Mutex
	m  map[string]demandeAppareil
}

func (s *Service) demarrerAppareil(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	if s.Appareil == nil {
		erreur(w, http.StatusNotFound, "Cette connexion n'est pas activée ici : collez un jeton.")
		return
	}
	code, err := s.Appareil.Start(r.Context())
	if err != nil {
		echec(w, "connexion GitHub par code", err)
		return
	}
	pause := time.Duration(max(code.Interval, 5)) * time.Second
	s.appareils.mu.Lock()
	s.appareils.m[acc.Email] = demandeAppareil{secret: code.Secret, expire: s.now().Add(time.Duration(code.Expires) * time.Second), pause: pause}
	s.appareils.mu.Unlock()
	repondre(w, http.StatusOK, map[string]any{"code": code.User, "adresse": "https://github.com/login/device", "pause": int(pause / time.Second)})
}

func (s *Service) etatAppareil(w http.ResponseWriter, r *http.Request, acc accounts.Account) {
	s.appareils.mu.Lock()
	d, ok := s.appareils.m[acc.Email]
	if !ok || s.now().After(d.expire) {
		delete(s.appareils.m, acc.Email)
		s.appareils.mu.Unlock()
		erreur(w, http.StatusGone, "Le code a expiré. Demandez-en un nouveau.")
		return
	}
	attendre := s.now().Before(d.suivant)
	if !attendre {
		d.suivant = s.now().Add(d.pause)
		s.appareils.m[acc.Email] = d
	}
	s.appareils.mu.Unlock()
	if attendre || s.Appareil == nil {
		repondre(w, http.StatusOK, map[string]string{"etat": "attente"})
		return
	}
	jeton, err := s.Appareil.Poll(r.Context(), d.secret)
	if errors.Is(err, github.ErrPending) {
		repondre(w, http.StatusOK, map[string]string{"etat": "attente"})
		return
	}
	s.appareils.mu.Lock()
	delete(s.appareils.m, acc.Email)
	s.appareils.mu.Unlock()
	if errors.Is(err, github.ErrDenied) {
		erreur(w, http.StatusConflict, "La connexion a été refusée ou le code a expiré.")
		return
	}
	var login string
	if err == nil {
		login, err = s.garderJeton(r.Context(), acc.Email, jeton)
	}
	if err != nil {
		echec(w, "connexion GitHub par code", err)
		return
	}
	repondre(w, http.StatusOK, map[string]string{"etat": "ok", "login": login})
}
