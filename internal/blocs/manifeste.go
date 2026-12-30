// Package blocs construit et affiche les sites créés depuis le panel : des pages faites de blocs, écrites en
// JSON (content/<page>.json) et validées par un schéma, exactement comme les sites suivis par Maël
// (docs/METHODO-SITE-DYNAMIQUE.md). La seule différence : le HTML est produit ici, sans React à côté.
package blocs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "embed" // schémas
)

const (
	// GlobalID : page « Infos du site » (nom, couleurs, coordonnées), reprise partout.
	GlobalID = "global"
	// AccueilID : page servie à la racine du site. Elle ne se supprime pas et ne change pas de place.
	AccueilID = "accueil"

	// ManifestPath et les autres chemins sont relatifs à la racine du site.
	ManifestPath   = "content/manifest.json"
	pageSchemaFile = "schema/page.schema.json"
	siteSchemaFile = "schema/site.schema.json"

	// MaxPages : pages d'un site, accueil compris.
	MaxPages = 30
	maxLabel = 60
)

//go:embed assets/page.schema.json
var pageSchema []byte

//go:embed assets/site.schema.json
var siteSchema []byte

// Page est une ligne du manifeste.
type Page struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	File   string `json:"file"`
	Schema string `json:"schema"`
	URL    string `json:"url,omitempty"`
	Blocs  bool   `json:"blocs,omitempty"`  // page faite de blocs
	Masque bool   `json:"masque,omitempty"` // absente du menu du site (la page existe quand même)
	// Catalogue : repris tel quel des sites React (page « Produits »).
	Catalogue bool `json:"catalogue,omitempty"`
}

// Manifeste liste les pages d'un site.
type Manifeste struct {
	SchemaVersion int `json:"schemaVersion"`
	// Constructeur : site affiché par ce package (pages en blocs, créées et supprimées depuis le panel).
	Constructeur bool   `json:"constructeur,omitempty"`
	Pages        []Page `json:"pages"`
}

var (
	// ErrLabel : nom de page vide ou trop long.
	ErrLabel = errors.New("Donnez un nom à la page (60 caractères au plus).")
	// ErrTropDePages : limite atteinte.
	ErrTropDePages = fmt.Errorf("Un site peut avoir %d pages au plus.", MaxPages)

	idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,59}$`)
	// urlPattern : une page du site, ou une adresse https (jamais javascript:, ni « //autre-site »).
	urlPattern = regexp.MustCompile(`^(?:|/|/[^/\\\s"'<>][^\\\s"'<>]*|https://[^\s"'<>]+)$`)
	reserves   = map[string]bool{GlobalID: true, "manifest": true, "schema": true, "uploads": true, "polices": true, "style": true, "styles": true, "content": true}
)

// Lire décode un manifeste.
func Lire(raw []byte) (Manifeste, error) {
	var m Manifeste
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("manifeste illisible : %w", err)
	}
	return m, nil
}

// Encoder écrit un JSON lisible, avec un saut de ligne final.
func Encoder(v any) []byte {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err) // types internes seulement
	}
	return append(raw, '\n')
}

// Page renvoie la page d'identifiant id.
func (m Manifeste) Page(id string) (Page, bool) {
	for _, p := range m.Pages {
		if p.ID == id {
			return p, true
		}
	}
	return Page{}, false
}

// Slug transforme « Nos réalisations » en « nos-realisations ».
func Slug(s string) string {
	repl := strings.NewReplacer("à", "a", "â", "a", "ä", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
		"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "œ", "oe", "æ", "ae", "’", "-", "'", "-")
	var b strings.Builder
	dash := false
	for _, r := range repl.Replace(strings.ToLower(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	out := b.String()
	if len(out) > 40 {
		out = strings.TrimRight(out[:40], "-")
	}
	return out
}

// Label nettoie un nom saisi : une ligne, sans caractère de contrôle.
func Label(s string, max int) (string, bool) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	return s, s != "" && utf8.RuneCountInString(s) <= max
}

func (m Manifeste) libre(base string) string {
	if base == "" {
		base = "page"
	}
	id := base
	for n := 2; ; n++ {
		if _, pris := m.Page(id); !pris && !reserves[id] {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// AvecDesign ajoute la page « Design » aux sites d'avant la v1.8.
func (m *Manifeste) AvecDesign() {
	if _, ok := m.Page(DesignID); ok || !m.Constructeur {
		return
	}
	m.Pages = append(m.Pages, Page{ID: DesignID, Label: "Design", File: designFile, Schema: themeSchemaFile})
}

// Ajouter crée une page à partir d'un modèle, avant « Infos du site ». Renvoie les fichiers à écrire.
func (m *Manifeste) Ajouter(label, modele string) (Page, map[string][]byte, error) {
	label, ok := Label(label, maxLabel)
	if !ok {
		return Page{}, nil, ErrLabel
	}
	pages := 0
	for _, q := range m.Pages {
		if q.Blocs {
			pages++
		}
	}
	if pages >= MaxPages {
		return Page{}, nil, ErrTropDePages
	}
	id := m.libre(Slug(label))
	p := Page{ID: id, Label: label, File: id + ".json", Schema: pageSchemaFile, URL: "/" + id, Blocs: true}
	if id == AccueilID {
		p.URL = "/"
	}
	p.Masque = modele == "mentions"
	at := len(m.Pages)
	for i, q := range m.Pages {
		if q.ID == GlobalID || q.ID == DesignID {
			at = i
			break
		}
	}
	m.Pages = append(m.Pages[:at], append([]Page{p}, m.Pages[at:]...)...)
	return p, map[string][]byte{"content/" + p.File: Encoder(contenuDe(modele, label))}, nil
}

// Demande décrit un site à créer.
type Demande struct {
	Nom   string
	Theme string
	Pages []NouvellePage // l'accueil est toujours ajouté en premier
}

// NouvellePage : un nom et un modèle (voir Modeles).
type NouvellePage struct {
	Label  string `json:"nom"`
	Modele string `json:"modele"`
}

// Creer renvoie tous les fichiers d'un nouveau site (chemin relatif -> contenu).
func Creer(d Demande) (map[string][]byte, error) {
	m := Manifeste{SchemaVersion: 1, Constructeur: true, Pages: []Page{
		{ID: GlobalID, Label: "Infos du site", File: "global.json", Schema: siteSchemaFile},
	}}
	m.AvecDesign()
	files := map[string][]byte{"content/global.json": Encoder(infosDe(d)), DesignPath: Encoder(DesignDe(d.Theme))}
	for _, np := range append([]NouvellePage{{Label: "Accueil", Modele: "accueil"}}, d.Pages...) {
		_, f, err := m.Ajouter(np.Label, np.Modele)
		if err != nil {
			return nil, err
		}
		for k, v := range f {
			files[k] = v
		}
	}
	for k, v := range Schemas() {
		files[k] = v
	}
	files[ManifestPath] = Encoder(m)
	return files, nil
}

// SchemaInterne dit si un schéma est exactement un de ceux du panel : son coût est connu, il n'est pas à vérifier.
func SchemaInterne(raw []byte) bool {
	return bytes.Equal(raw, pageSchema) || bytes.Equal(raw, siteSchema) || egalSchema(raw)
}

// Schemas renvoie les schémas à jour, réécrits à chaque changement de structure du site.
func Schemas() map[string][]byte {
	return map[string][]byte{"content/" + pageSchemaFile: pageSchema, "content/" + siteSchemaFile: siteSchema, "content/" + themeSchemaFile: themeSchema}
}

// Valide dit si un manifeste venu d'ailleurs (import) est utilisable : identifiants et chemins simples.
func (m Manifeste) Valide() error {
	if len(m.Pages) == 0 || len(m.Pages) > 2*MaxPages {
		return errors.New("le manifeste doit lister entre 1 et 60 pages")
	}
	vus := map[string]bool{}
	for _, p := range m.Pages {
		if !idPattern.MatchString(p.ID) || vus[p.ID] {
			return fmt.Errorf("identifiant de page invalide ou en double : %q", p.ID)
		}
		vus[p.ID] = true
		if !urlPattern.MatchString(p.URL) {
			return fmt.Errorf("page %q : adresse invalide", p.ID)
		}
		if _, ok := Label(p.Label, 120); !ok {
			return fmt.Errorf("page %q sans nom", p.ID)
		}
		for _, f := range []string{p.File, p.Schema} {
			if !strings.HasSuffix(f, ".json") || strings.HasPrefix(f, "/") || strings.Contains(f, "..") || strings.Contains(f, `\`) || f == "manifest.json" {
				return fmt.Errorf("page %q : fichier invalide %q", p.ID, f)
			}
		}
	}
	if m.Constructeur && !vus[AccueilID] {
		return errors.New("il manque la page « accueil »")
	}
	return nil
}
