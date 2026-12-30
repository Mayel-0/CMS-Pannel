package blocs

import (
	"bytes"
	_ "embed" // schéma
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Le design d'un site tient dans content/design/theme.json : couleurs, textes, formes, boutons, page. Un bloc peut s'en
// écarter par sa clé « apparence ». Tout ce qui part dans la feuille de style vient d'une liste fermée, d'un nombre
// borné ou d'un #rrggbb vérifié : un contenu piégé ne peut pas y écrire de CSS.

const (
	// DesignID : page « Design » de l'éditeur. Deux tirets : aucun nom de page ne peut donner cet identifiant.
	DesignID        = "design--site"
	designFile      = "design/theme.json"
	themeSchemaFile = "schema/theme.schema.json"
	// DesignPath : fichier du design, relatif à la racine du site.
	DesignPath = "content/" + designFile
)

//go:embed assets/theme.schema.json
var themeSchema []byte

// ModeleDesign : un design prêt à l'emploi.
type ModeleDesign struct {
	ID     string         `json:"id"`
	Nom    string         `json:"nom"`
	Design map[string]any `json:"design"`
}

// ModelesDesign est rangé dans le schéma, pour que l'éditeur et le serveur lisent la même liste.
var ModelesDesign = func() []ModeleDesign {
	var s struct {
		Modeles []ModeleDesign `json:"x-modeles"`
	}
	if err := json.Unmarshal(themeSchema, &s); err != nil || len(s.Modeles) == 0 {
		panic("theme.schema.json : modèles illisibles")
	}
	return s.Modeles
}()

// DesignDe renvoie le design prêt à l'emploi demandé, ou le premier.
func DesignDe(id string) map[string]any {
	for _, m := range ModelesDesign {
		if m.ID == id {
			return m.Design
		}
	}
	return ModelesDesign[0].Design
}

// DesignDuSite lit theme.json. Un site d'avant la v1.8 n'en a pas : ses anciens réglages (« Infos du site ») sont repris
// à l'identique, il ne change pas d'allure.
func DesignDuSite(raw []byte, global map[string]any) map[string]any {
	if d := Objet(raw); len(d) > 0 {
		return d
	}
	t, ok := themes[texte(global["theme"])]
	if !ok {
		t = themes["foret"]
	}
	if c := texte(global["couleur"]); hexPattern.MatchString(c) {
		t.accent = c
	}
	titres, corps := "bricolage", "atkinson"
	switch texte(global["police"]) {
	case "classique":
		titres, corps = "classique", "classique"
	case "sobre":
		titres = "atkinson"
	}
	arrondi := map[string]float64{"droits": 0, "ronds": 18}
	coins, ok := arrondi[texte(global["coins"])]
	if !ok {
		coins = 6
	}
	return map[string]any{
		"couleurs": map[string]any{"fond": t.fond, "surface": t.fond2, "texte": t.texte, "accent": t.accent, "doux": t.doux, "trait": t.trait},
		"textes":   map[string]any{"titres": titres, "corps": corps, "taille": 17.0, "titre": 100.0, "graisse": "grasse", "majuscules": false, "interligne": "normal"},
		"formes":   map[string]any{"arrondi": coins, "bordure": 0.0, "ombre": "aucune"},
		"boutons":  map[string]any{"forme": "plein", "arrondi": coins, "bordure": 2.0, "taille": "normale"},
		"page":     map[string]any{"largeur": 1120.0, "espace": 36.0, "haut": "site", "placement": "gauche", "bas": "doux"},
	}
}

// ——— Lecture tolérante ———

func objet(v any) map[string]any { m, _ := v.(map[string]any); return m }

func nombre(v any, min, max, defaut float64) float64 {
	n, ok := v.(float64)
	if !ok || math.IsNaN(n) {
		return defaut
	}
	return math.Round(math.Max(min, math.Min(max, n)))
}

func hex(v any, defaut string) string {
	if s := texte(v); hexPattern.MatchString(s) {
		return s
	}
	return defaut
}

func choix(v any, valeurs map[string]string, defaut string) string {
	if s, ok := valeurs[texte(v)]; ok {
		return s
	}
	return valeurs[defaut]
}

func num(n float64) string { return strconv.FormatFloat(math.Round(n*10000)/10000, 'f', -1, 64) }

// ——— Couleurs ———

func composantes(c string) [3]float64 {
	n, _ := strconv.ParseUint(c[1:], 16, 32)
	return [3]float64{float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)}
}

// melange va de a (part 0) à b (part 1).
func melange(a, b string, part float64) string {
	x, y := composantes(a), composantes(b)
	f := func(i int) int { return int(math.Round(x[i] + (y[i]-x[i])*part)) }
	return fmt.Sprintf("#%02X%02X%02X", f(0), f(1), f(2))
}

func surCouleur(c string) string {
	if Contraste(c, "#14181C") >= lisible && Contraste(c, "#14181C") > Contraste(c, "#FFFFFF") {
		return "#14181C"
	}
	if Contraste(c, "#FFFFFF") < lisible {
		return "#000000"
	}
	return "#FFFFFF"
}

const lisible = 4.5 // contraste WCAG AA d'un texte courant

// Palette : couleurs d'une page ou d'un bloc, avec celles qui s'en déduisent.
type palette struct{ fond, surface, texte, doux, accent, surAccent, lien, trait string }

func (p palette) finir() palette {
	p.surAccent = surCouleur(p.accent)
	p.lien = p.accent
	if Contraste(p.lien, p.fond) < lisible || Contraste(p.lien, p.surface) < lisible {
		p.lien = p.texte
	}
	return p
}

// deriver complète fond, texte et accent : texte discret toujours lisible, surface et traits entre les deux.
func deriver(fond, txt, accent string) palette {
	p := palette{fond: fond, texte: txt, accent: accent, surface: melange(fond, txt, .08), trait: melange(fond, txt, .25)}
	if Contraste(txt, p.surface) < lisible { // fond moyen : la surface s'éloigne du texte au lieu de s'en approcher
		p.surface = melange(fond, surCouleur(txt), .08)
	}
	p.doux = txt
	for _, part := range []float64{.3, .22, .15, .08} {
		if c := melange(txt, fond, part); Contraste(c, fond) >= lisible && Contraste(c, p.surface) >= lisible {
			p.doux = c
			break
		}
	}
	return p.finir()
}

func paletteDuSite(design map[string]any) palette {
	c, d := objet(design["couleurs"]), themes["foret"]
	return palette{fond: hex(c["fond"], d.fond), surface: hex(c["surface"], d.fond2), texte: hex(c["texte"], d.texte),
		doux: hex(c["doux"], d.doux), accent: hex(c["accent"], d.accent), trait: hex(c["trait"], d.trait)}.finir()
}

// variante renvoie les couleurs d'un fond nommé (doux, accent, inverse), à partir de celles du site.
func (p palette) variante(nom string) palette {
	switch nom {
	case "doux":
		p.fond, p.surface = p.surface, p.fond
		return p.finir()
	case "accent":
		v := deriver(p.accent, p.surAccent, p.surAccent)
		v.surAccent = p.accent
		return v
	case "inverse":
		accent := p.accent
		for part := .15; Contraste(accent, p.texte) < 3 && part < 1; part += .15 {
			accent = melange(p.accent, p.fond, part)
		}
		return deriver(p.texte, p.fond, accent)
	}
	return p
}

func (p palette) variables() string {
	return "--fond:" + p.fond + ";--fond2:" + p.surface + ";--texte:" + p.texte + ";--doux:" + p.doux + ";--trait:" + p.trait +
		";--accent:" + p.accent + ";--sur-accent:" + p.surAccent + ";--lien:" + p.lien + ";"
}

var bandes = []string{"doux", "accent", "inverse"}

// ——— Feuille de style du site ———

const (
	pileTexte = `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`
	pileSerif = `"Iowan Old Style", "Palatino Linotype", Palatino, Georgia, serif`
)

var (
	ecritures = map[string]string{
		"bricolage": `"Bricolage Grotesque", sans-serif`, "atkinson": `"Atkinson Hyperlegible Next", sans-serif`,
		"outfit": `"Outfit", sans-serif`, "nunito": `"Nunito", sans-serif`, "lora": `"Lora", Georgia, serif`,
		"playfair": `"Playfair Display", Georgia, serif`, "caveat": `"Caveat", cursive`, "systeme": pileTexte, "classique": pileSerif,
	}
	graisses    = map[string]string{"normale": "450", "grasse": "650", "tres-grasse": "800"}
	interlignes = map[string]string{"serre": "1.4", "normal": "1.6", "aere": "1.8"}
	ombres      = map[string]string{"aucune": "none", "legere": "0 1px 2px rgb(0 0 0 / .08), 0 6px 18px -8px rgb(0 0 0 / .22)", "marquee": "0 2px 4px rgb(0 0 0 / .1), 0 18px 40px -14px rgb(0 0 0 / .42)"}
	traits      = map[string]string{"plein": "solid", "tirets": "dashed", "points": "dotted"}
	tailles     = map[string]string{"petite": "9px 17px", "normale": "13px 24px", "grande": "17px 34px"}
)

// CSSDesign : couleurs et mesures du site, posées par-dessus site.css.
func CSSDesign(design map[string]any) string {
	p, t, f, b, g := paletteDuSite(design), objet(design["textes"]), objet(design["formes"]), objet(design["boutons"]), objet(design["page"])
	var s strings.Builder
	s.WriteString(":root{" + p.variables())
	fmt.Fprintf(&s, "--titres:%s;--corps:%s;", choix(t["titres"], ecritures, "bricolage"), choix(t["corps"], ecritures, "atkinson"))
	fmt.Fprintf(&s, "--taille:%srem;--echelle:%s;", num(nombre(t["taille"], 14, 22, 17)/16), num(nombre(t["titre"], 70, 150, 100)/100))
	fmt.Fprintf(&s, "--graisse:%s;--interligne:%s;", choix(t["graisse"], graisses, "grasse"), choix(t["interligne"], interlignes, "normal"))
	fmt.Fprintf(&s, "--coins:%spx;--bordure:%spx;--ombre:%s;", num(nombre(f["arrondi"], 0, 40, 6)), num(nombre(f["bordure"], 0, 8, 0)), choix(f["ombre"], ombres, "aucune"))
	fmt.Fprintf(&s, "--b-coins:%spx;--b-bord:%spx;--b-place:%s;", num(nombre(b["arrondi"], 0, 40, 6)), num(nombre(b["bordure"], 0, 6, 2)), choix(b["taille"], tailles, "normale"))
	fmt.Fprintf(&s, "--largeur:%spx;--espace:%spx;}\n", num(nombre(g["largeur"], 720, 1600, 1120)), num(nombre(g["espace"], 0, 120, 36)))
	for _, n := range bandes {
		s.WriteString(".s-" + n + "{" + p.variante(n).variables() + "}\n")
	}
	for _, z := range [][2]string{{"haut", ".haut"}, {"bas", ".bas"}} {
		if v := texte(g[z[0]]); v == "doux" || v == "accent" || v == "inverse" {
			s.WriteString(z[1] + "{" + p.variante(v).variables() + "}\n")
		}
	}
	if texte(g["placement"]) == "centre" {
		s.WriteString(".haut{flex-direction:column;text-align:center}.haut ul{justify-content:center}\n")
	}
	if t["majuscules"] == true {
		s.WriteString("h1,h2,h3{text-transform:uppercase}\n")
	}
	switch texte(b["forme"]) {
	case "contour":
		s.WriteString(".bouton{color:var(--texte);background:none}\n")
	case "souligne":
		s.WriteString(".bouton{padding-inline:0;border-color:transparent;border-radius:0;color:var(--lien);background:none;text-decoration:underline;text-decoration-thickness:2px}\n")
	}
	return s.String()
}

// CSS renvoie la feuille complète du site.
func CSS(design map[string]any) string { return css + "\n" + CSSDesign(design) }

// ——— Un bloc ———

// souple : un grand espace se resserre sur téléphone, sans qu'il y ait deux réglages.
func souple(n float64) string {
	if n <= 32 {
		return num(n) + "px"
	}
	return fmt.Sprintf("clamp(%spx,%svw,%spx)", num(math.Max(24, n/2)), num(n/10), num(n))
}

// classes : ce qui se règle par une liste fermée. Le reste passe par CSSPage.
func classes(b map[string]any) string {
	a, out := objet(b["apparence"]), ""
	switch f := texte(a["fond"]); f {
	case "doux", "accent", "inverse", "perso":
		out += " s-" + f
	case "":
		if texte(b["type"]) == "appel" { // ce bloc est fait pour ressortir
			out += " s-accent"
		}
	}
	for _, c := range []struct{ cle, val, classe string }{{"cadre", "boite", "boite"}, {"alignement", "gauche", "a-gauche"}, {"alignement", "centre", "a-centre"}, {"alignement", "droite", "a-droite"}, {"largeur", "etroite", "l-etroite"}, {"largeur", "large", "l-large"}} {
		if texte(a[c.cle]) == c.val {
			out += " " + c.classe
		}
	}
	return out
}

func regleDuBloc(a map[string]any, site palette, design map[string]any) string {
	var s strings.Builder
	if texte(a["fond"]) == "perso" {
		c := objet(a["couleurs"])
		fond := hex(c["fond"], site.fond)
		s.WriteString(deriver(fond, hex(c["texte"], lisibleSur(site.texte, fond)), hex(c["accent"], site.accent)).variables())
	}
	mesure := func(prop string, v any, max float64, f func(float64) string) {
		if n := nombre(v, 0, max, -1); n >= 0 {
			s.WriteString(prop + ":" + f(n) + ";")
		}
	}
	px := func(n float64) string { return num(n) + "px" }
	dedans, dehors := objet(a["interieur"]), objet(a["exterieur"])
	mesure("padding-top", dedans["haut"], 240, souple)
	mesure("padding-bottom", dedans["bas"], 240, souple)
	mesure("--cotes", dedans["cotes"], 160, souple)
	mesure("margin-top", dehors["haut"], 240, souple)
	mesure("margin-bottom", dehors["bas"], 240, souple)
	mesure("border-radius", a["arrondi"], 80, px)
	if o := texte(a["ombre"]); o == "legere" || o == "marquee" {
		s.WriteString("box-shadow:" + ombres[o] + ";")
	}
	if b := objet(a["bordure"]); nombre(b["epaisseur"], 0, 16, 0) > 0 {
		regle := fmt.Sprintf("%spx %s %s", num(nombre(b["epaisseur"], 0, 16, 0)), choix(b["trait"], traits, "plein"), hex(b["couleur"], "var(--trait)"))
		for _, cote := range map[string][]string{"": {"border"}, "tour": {"border"}, "haut": {"border-top"}, "bas": {"border-bottom"}, "haut-bas": {"border-top", "border-bottom"}}[texte(b["cote"])] {
			s.WriteString(cote + ":" + regle + ";")
		}
	}
	t := objet(a["tailles"])
	if n := nombre(t["titre"], 60, 200, 0); n > 0 {
		s.WriteString("--echelle:" + num(nombre(objet(design["textes"])["titre"], 70, 150, 100)*n/10000) + ";")
	}
	if n := nombre(t["texte"], 80, 160, 0); n > 0 {
		s.WriteString("--taille:" + num(nombre(objet(design["textes"])["taille"], 14, 22, 17)*n/1600) + "rem;")
	}
	return s.String()
}

func lisibleSur(txt, fond string) string {
	if Contraste(txt, fond) >= lisible {
		return txt
	}
	return surCouleur(fond)
}

// CSSPage : règles propres à une page (blocs réglés à part, couleurs choisies dans un texte). Vide si rien n'est réglé.
func CSSPage(contenu, design map[string]any) string {
	var s strings.Builder
	site, liste := paletteDuSite(design), objets(contenu["blocs"])
	if len(liste) > maxBlocs {
		liste = liste[:maxBlocs]
	}
	couleurs := map[string]bool{}
	for i, b := range liste {
		if a := objet(b["apparence"]); a != nil {
			if r := regleDuBloc(a, site, design); r != "" {
				fmt.Fprintf(&s, `main>.bloc[data-bloc="%d"]{%s}`+"\n", i, r)
			}
		}
		couleursDuTexte(b, couleurs, 0)
	}
	for _, c := range clesTriees(couleurs) {
		fmt.Fprintf(&s, ".c-%s{color:%s}\n", c[1:], c)
	}
	return s.String()
}

func egalSchema(raw []byte) bool { return bytes.Equal(raw, themeSchema) }
