package blocs

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

//go:embed assets/site.gohtml
var gabarit string

//go:embed assets/site.css
var css string

//go:embed assets/*.woff2 assets/OFL-*.txt
var policesFS embed.FS

// Polices : fichiers servis à côté du site (polices/…), licences comprises.
func Polices() fs.FS {
	sub, err := fs.Sub(policesFS, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

// Theme : couleurs d'une ambiance. Contrastes vérifiés par TestThemesLisibles.
type theme struct{ fond, fond2, texte, doux, accent, trait string }

var themes = map[string]theme{
	"foret":   {"#F7F8F3", "#E8ECE0", "#18211C", "#4A574F", "#1F5A41", "#CDD5C8"},
	"ardoise": {"#F5F7F9", "#E3E9EF", "#1A222D", "#4B586A", "#2B4C7E", "#CBD5DF"},
	"brique":  {"#FFFFFF", "#F6EEEA", "#241815", "#65514A", "#A63A24", "#E3D3CC"},
	"prune":   {"#FBF8FA", "#F0E6EC", "#251822", "#624E5C", "#6E2A55", "#DFCFD9"},
	"mer":     {"#F4F9F9", "#DFECEC", "#10262A", "#43595D", "#0B6370", "#C5D8D9"},
	"nuit":    {"#15191F", "#20262F", "#EEF0F3", "#B3BBC6", "#F0B44A", "#3A424E"},
}

var (
	ligneVide    = regexp.MustCompile(`\n\s*\n`)
	hexPattern   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	imagePattern = regexp.MustCompile(`^uploads/[a-z0-9][a-z0-9_-]{0,99}\.(jpg|jpeg|png)$`)
	telPattern   = regexp.MustCompile(`^[+0-9 .()-]{3,30}$`)
	interne      = regexp.MustCompile(`^/([a-z0-9-]*)/?(#[A-Za-z0-9_-]*)?$`)
)

func luminance(hex string) float64 {
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	f := func(v uint64) float64 {
		c := float64(v&255) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*f(n>>16) + 0.7152*f(n>>8) + 0.0722*f(n)
}

// Contraste renvoie le rapport de contraste WCAG entre deux couleurs #rrggbb.
func Contraste(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// Variables renvoie les variables CSS du site : ambiance, couleur choisie, écriture, coins.
func Variables(global map[string]any) map[string]string {
	t, ok := themes[texte(global["theme"])]
	if !ok {
		t = themes["foret"]
	}
	if c := texte(global["couleur"]); hexPattern.MatchString(c) {
		t.accent = c
	}
	surAccent := "#FFFFFF"
	if Contraste(t.accent, "#14181C") > Contraste(t.accent, surAccent) {
		surAccent = "#14181C"
	}
	// Liens dans le texte : la couleur choisie seulement si elle reste lisible sur le fond.
	lien := t.accent
	if Contraste(lien, t.fond) < 4.5 || Contraste(lien, t.fond2) < 4.5 {
		lien = t.texte
	}
	titres, corps := `"Bricolage Grotesque", sans-serif`, `"Atkinson Hyperlegible Next", sans-serif`
	switch texte(global["police"]) {
	case "classique":
		titres = `"Iowan Old Style", "Palatino Linotype", Palatino, Georgia, serif`
		corps = titres
	case "sobre":
		titres = corps
	}
	coins := map[string]string{"droits": "0px", "ronds": "18px"}[texte(global["coins"])]
	if coins == "" {
		coins = "6px"
	}
	return map[string]string{"--fond": t.fond, "--fond2": t.fond2, "--texte": t.texte, "--doux": t.doux, "--trait": t.trait,
		"--accent": t.accent, "--sur-accent": surAccent, "--lien": lien, "--titres": titres, "--corps": corps, "--coins": coins}
}

var ordreVariables = []string{"--fond", "--fond2", "--texte", "--doux", "--trait", "--accent", "--sur-accent", "--lien", "--titres", "--corps", "--coins"}

// CSS renvoie la feuille du site : les valeurs viennent toutes de listes fermées ou d'un #rrggbb vérifié.
func CSS(global map[string]any) string {
	v := Variables(global)
	var b strings.Builder
	b.WriteString(":root {")
	for _, k := range ordreVariables {
		fmt.Fprintf(&b, " %s: %s;", k, v[k])
	}
	b.WriteString(" }\n")
	return b.String() + css
}

// CSSBase est la feuille sans les couleurs du site (aperçu : elles sont posées par l'éditeur).
func CSSBase() string { return css }

// Options dit d'où partent les liens et les images.
type Options struct {
	Racine   string                     // préfixe des pages et fichiers du site (« ./ », « ../ », « /s/mon-site/ »)
	Image    func(chemin string) string // adresse d'une image « uploads/… » ; nil = Racine + chemin
	Apercu   bool                       // aperçu de l'éditeur : un bloc encore vide dit quoi remplir
	Fichiers bool                       // site exporté : liens vers …/index.html, lisible sans serveur
}

func (op Options) image(v any) string {
	p := texte(v)
	if !imagePattern.MatchString(p) {
		return ""
	}
	if op.Image != nil {
		return op.Image(p)
	}
	return op.Racine + p
}

func (op Options) page(id, ancre string) string {
	u := op.Racine
	if id != "" && id != AccueilID {
		u += id + "/"
	}
	if op.Fichiers {
		u += "index.html"
	}
	return u + ancre
}

// lien n'accepte que des pages du site, http(s), mailto et tel : jamais javascript: ni data:.
// Le résultat est encore échappé par le gabarit (attribut HTML).
func (op Options) lien(v any) template.URL {
	s := strings.TrimSpace(texte(v))
	if m := interne.FindStringSubmatch(s); m != nil {
		return template.URL(op.page(m[1], m[2])) //nolint:gosec // construit ici
	}
	if strings.HasPrefix(s, "#") && !strings.ContainsAny(s, " \"'<>") {
		return template.URL(s) //nolint:gosec
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	switch {
	case (u.Scheme == "https" || u.Scheme == "http") && u.Host != "", u.Scheme == "mailto" && u.Opaque != "":
		return template.URL(u.String()) //nolint:gosec
	case u.Scheme == "tel" && telPattern.MatchString(strings.TrimPrefix(s, "tel:")):
		return tel(strings.TrimPrefix(s, "tel:"))
	}
	return ""
}

func tel(s string) template.URL {
	if !telPattern.MatchString(s) {
		return ""
	}
	return template.URL("tel:" + strings.Map(func(r rune) rune { //nolint:gosec
		if r == '+' || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, s))
}

func texte(v any) string { s, _ := v.(string); return s }

func objets(v any) []map[string]any {
	l, _ := v.([]any)
	out := make([]map[string]any, 0, len(l))
	for _, e := range l {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func textes(v any) []string {
	l, _ := v.([]any)
	out := []string{}
	for _, e := range l {
		if s := strings.TrimSpace(texte(e)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// paragraphes : une ligne vide sépare deux paragraphes, un simple retour reste un retour.
func paragraphes(v any) [][]string {
	var out [][]string
	for _, p := range ligneVide.Split(strings.ReplaceAll(texte(v), "\r\n", "\n"), -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, strings.Split(p, "\n"))
		}
	}
	return out
}

type entreeMenu struct {
	Label  string
	URL    template.URL
	Active bool
}

const maxBlocs = 200 // le schéma en accepte 80 ; un aperçu n'est pas validé

type vue struct {
	Page        Page
	Titre       string
	Description string
	Site        map[string]any
	Blocs       []map[string]any
	Menu, Pied  []entreeMenu
	Style       template.URL
	Accueil     template.URL
}

// Rendre produit le HTML complet d'une page. Un contenu mal formé donne une page plus vide, jamais une erreur.
func Rendre(m Manifeste, p Page, contenu, global map[string]any, op Options) ([]byte, error) {
	return rendre("document", m, p, contenu, global, op)
}

// RendreCorps produit l'intérieur de <body>, pour l'aperçu de l'éditeur.
func RendreCorps(m Manifeste, p Page, contenu, global map[string]any, op Options) ([]byte, error) {
	return rendre("corps", m, p, contenu, global, op)
}

func rendre(nom string, m Manifeste, p Page, contenu, global map[string]any, op Options) ([]byte, error) {
	if len(global) == 0 {
		global = map[string]any{"nom": ""} // les blocs qui reprennent les infos du site s'affichent quand même
	}
	v := vue{Page: p, Site: global, Description: texte(contenu["description"]), Blocs: objets(contenu["blocs"]),
		Accueil: template.URL(op.page("", "")), Style: template.URL(op.Racine + "style.css")} //nolint:gosec
	if len(v.Blocs) > maxBlocs {
		v.Blocs = v.Blocs[:maxBlocs]
	}
	nomSite := texte(global["nom"])
	switch titre := texte(contenu["titre"]); {
	case titre == "" || titre == nomSite:
		v.Titre = nomSite
	case nomSite == "":
		v.Titre = titre
	default:
		v.Titre = titre + " | " + nomSite
	}
	for _, q := range m.Pages {
		if !q.Blocs {
			continue
		}
		e := entreeMenu{q.Label, template.URL(op.page(q.ID, "")), q.ID == p.ID} //nolint:gosec
		if q.Masque {
			v.Pied = append(v.Pied, e)
		} else {
			v.Menu = append(v.Menu, e)
		}
	}
	t, err := template.New("site").Funcs(template.FuncMap{
		"lien": op.lien, "image": op.image, "tel": tel, "texte": texte, "objets": objets, "textes": textes, "paras": paragraphes,
		"oui": func(v any) bool { return v == true },
		"plan": func(v any) template.URL {
			return template.URL("https://www.openstreetmap.org/search?query=" + url.QueryEscape(strings.ReplaceAll(texte(v), "\n", " "))) //nolint:gosec
		},
		"courriel":  func(v any) template.URL { return op.lien("mailto:" + texte(v)) },
		"telephone": func(v any) template.URL { return tel(texte(v)) },
		"indice": func(s string) string {
			if op.Apercu {
				return s
			}
			return ""
		},
		"avec": func(b map[string]any, i int, site map[string]any) map[string]any {
			return map[string]any{"b": b, "site": site, "premier": i == 0}
		},
	}).Parse(gabarit)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := t.ExecuteTemplate(&out, nom, v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Objet décode un fichier de contenu ; un JSON qui n'est pas un objet donne un objet vide.
func Objet(raw []byte) map[string]any {
	var v map[string]any
	if json.Unmarshal(raw, &v) != nil || v == nil {
		return map[string]any{}
	}
	return v
}
