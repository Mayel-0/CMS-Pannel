package blocs_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

func schemaDe(t *testing.T, nom string) []byte {
	t.Helper()
	raw := blocs.Schemas()["content/schema/"+nom+".schema.json"]
	if raw == nil {
		t.Fatalf("schéma %s absent", nom)
	}
	return raw
}

func valide(t *testing.T, nom string, v any) bool {
	t.Helper()
	raw, _ := json.Marshal(v)
	problemes, err := api.ValidateDocument(schemaDe(t, nom), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(problemes) > 0 {
		t.Logf("%s : %v", nom, problemes)
	}
	return len(problemes) == 0
}

var regleVars = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)

// variablesDe relit les couleurs posées par chaque règle : ce que le navigateur verra.
func variablesDe(css string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, m := range regleVars.FindAllStringSubmatch(css, -1) {
		v := map[string]string{}
		for _, d := range strings.Split(m[2], ";") {
			if k, val, ok := strings.Cut(d, ":"); ok {
				v[k] = val
			}
		}
		if v["--fond"] != "" {
			out[strings.TrimSpace(m[1])] = v
		}
	}
	return out
}

func verifierContrastes(t *testing.T, nom, css string) {
	t.Helper()
	regles := variablesDe(css)
	if len(regles) == 0 {
		t.Fatalf("%s : aucune règle", nom)
	}
	for sel, v := range regles {
		for _, p := range [][2]string{{"--texte", "--fond"}, {"--texte", "--fond2"}, {"--doux", "--fond"}, {"--doux", "--fond2"}, {"--lien", "--fond"}, {"--lien", "--fond2"}, {"--sur-accent", "--accent"}} {
			if c := blocs.Contraste(v[p[0]], v[p[1]]); c < 4.5 {
				t.Errorf("%s, %s : %s sur %s = %.2f:1", nom, sel, p[0], p[1], c)
			}
		}
	}
}

// Les textes restent lisibles (AA) dans chaque design prêt à l'emploi et chacune de ses variantes (doux, principale, inversé),
// même avec une couleur principale très claire, très foncée ou moyenne.
func TestDesignsLisibles(t *testing.T) {
	var s struct {
		M []struct {
			ID     string `json:"id"`
			Design o      `json:"design"`
		} `json:"x-modeles"`
	}
	if err := json.Unmarshal(schemaDe(t, "theme"), &s); err != nil || len(s.M) < 6 {
		t.Fatalf("modèles : %v", err)
	}
	for _, m := range s.M {
		if !valide(t, "theme", m.Design) {
			t.Errorf("%s : refusé par son schéma", m.ID)
		}
		accent := m.Design["couleurs"].(o)["accent"]
		for _, c := range []any{accent, "#FFFF00", "#000000", "#FFFFFF", "#888888", "#1E90FF", "#7A7A7A", "#C0392B"} {
			m.Design["couleurs"].(o)["accent"] = c
			verifierContrastes(t, fmt.Sprintf("%s %s", m.ID, c), blocs.CSSDesign(m.Design))
		}
	}
}

// Un site d'avant la v1.8 garde exactement ses couleurs, ses coins et son écriture.
func TestAncienSiteInchange(t *testing.T) {
	d := blocs.DesignDuSite(nil, o{"theme": "mer", "couleur": "#112233", "police": "classique", "coins": "ronds"})
	if !valide(t, "theme", d) {
		t.Error("design repris refusé par le schéma")
	}
	css := blocs.CSSDesign(d)
	for _, x := range []string{"--fond:#F4F9F9;", "--fond2:#DFECEC;", "--accent:#112233;", "--coins:18px;", "--taille:1.0625rem;", "--echelle:1;", "--graisse:650;", "--largeur:1120px;", "--espace:36px;", `--titres:"Iowan`} {
		if !strings.Contains(css, x) {
			t.Errorf("%s absent : %s", x, css)
		}
	}
	if blocs.DesignDuSite([]byte(`{"couleurs":{}}`), o{"theme": "mer"})["textes"] != nil {
		t.Error("theme.json doit l'emporter")
	}
}

// Rien de ce qu'une personne enregistre ne peut écrire du CSS : ni valeur, ni sélecteur, ni adresse.
func TestAucunCSSInjecte(t *testing.T) {
	const mal = `red;}body{display:none}/*url(https://pirate.test/x)`
	pieges := []any{mal, "#12345", "#zzzzzz", "#123456;x:y", -5.0, 1e308, []any{mal}, o{"x": mal}, true, nil}
	for _, x := range pieges {
		design := o{}
		for _, g := range []string{"couleurs", "textes", "formes", "boutons", "page"} {
			design[g] = o{}
			for _, k := range []string{"fond", "surface", "texte", "doux", "accent", "trait", "titres", "corps", "taille", "titre", "graisse", "interligne", "majuscules", "arrondi", "bordure", "ombre", "forme", "largeur", "espace", "haut", "placement", "bas"} {
				design[g].(o)[k] = x
			}
		}
		app := o{"fond": x, "couleurs": o{"fond": x, "texte": x, "accent": x}, "cadre": x, "alignement": x, "largeur": x, "interieur": o{"haut": x, "bas": x, "cotes": x},
			"exterieur": o{"haut": x, "bas": x}, "bordure": o{"cote": x, "epaisseur": 3.0, "trait": x, "couleur": x}, "arrondi": x, "ombre": x, "tailles": o{"titre": x, "texte": x}}
		perso := o{"fond": "perso", "couleurs": app["couleurs"]}
		page := o{"blocs": []any{o{"type": "texte", "apparence": app, "texte": o{"riche": []any{[]any{o{"texte": "a", "couleur": x, "taille": x, "lien": x}}}}}, o{"type": "texte", "apparence": perso}, o{"type": "texte", "apparence": x}}}
		for nom, css := range map[string]string{"design": blocs.CSSDesign(design), "page": blocs.CSSPage(page, design)} {
			for _, interdit := range []string{"red", "body", "pirate", "/*", "url(", "NaN", "Inf", "e+", "x:y"} {
				if strings.Contains(css, interdit) {
					t.Errorf("%s avec %v : %q dans %s", nom, x, interdit, css)
				}
			}
			if strings.Count(css, "{") != strings.Count(css, "}") {
				t.Errorf("%s avec %v : accolades : %s", nom, x, css)
			}
		}
		html := rendre(t, o{"nom": "x"}, page["blocs"].([]any)...)
		if strings.Contains(html, "red;") || strings.Contains(html, "pirate") {
			t.Errorf("%v dans le HTML : %s", x, html)
		}
		if _, nul := x.(bool); !nul && x != nil && valide(t, "page", o{"blocs": []any{o{"id": "b1", "type": "texte", "apparence": app}}}) {
			t.Errorf("%v accepté par le schéma", x)
		}
	}
}

func TestStyleDUnBloc(t *testing.T) {
	app := o{"fond": "perso", "couleurs": o{"fond": "#102030", "accent": "#F5B82E"}, "cadre": "boite", "alignement": "centre", "largeur": "etroite",
		"interieur": o{"haut": 80.0, "bas": 0.0, "cotes": 24.0}, "exterieur": o{"haut": 40.0, "bas": nil},
		"bordure": o{"cote": "haut-bas", "epaisseur": 2.0, "trait": "tirets", "couleur": "#FF0000"}, "arrondi": 12.0, "ombre": "legere", "tailles": o{"titre": 150.0, "texte": 120.0}}
	page := o{"blocs": []any{o{"id": "b1", "type": "titre", "texte": "Bonjour"}, o{"id": "b2", "type": "texte", "texte": "x", "apparence": app}}}
	if !valide(t, "page", page) {
		t.Fatal("refusé par le schéma")
	}
	css := blocs.CSSPage(page, blocs.DesignDe("foret"))
	for _, x := range []string{`main>.bloc[data-bloc="1"]{`, "--fond:#102030", "--texte:#FFFFFF", "padding-top:clamp(40px,8vw,80px);", "padding-bottom:0px;", "--cotes:24px;", "margin-top:clamp(24px,4vw,40px);",
		"border-top:2px dashed #FF0000;", "border-bottom:2px dashed #FF0000;", "border-radius:12px;", "--echelle:1.5;", "--taille:1.275rem;"} {
		if !strings.Contains(css, x) {
			t.Errorf("%s absent de %s", x, css)
		}
	}
	if strings.Contains(css, "margin-bottom") || strings.Contains(css, `"0"`) {
		t.Errorf("règle en trop : %s", css)
	}
	verifierContrastes(t, "bloc", css)
	html := rendre(t, o{}, page["blocs"].([]any)...)
	if !strings.Contains(html, `class="bloc bloc-texte s-perso boite a-centre l-etroite"`) || !strings.Contains(html, `class="bloc bloc-titre"`) {
		t.Errorf("classes : %s", html)
	}
	if blocs.CSSPage(o{"blocs": []any{o{"type": "texte", "texte": "x"}}}, blocs.DesignDe("foret")) != "" {
		t.Error("une page sans réglage n'a pas de feuille à elle")
	}
}

func TestTexteMisEnForme(t *testing.T) {
	riche := o{"riche": []any{
		[]any{o{"texte": "Pain "}, o{"texte": "chaud", "gras": true, "italique": true}, o{"texte": " à <b>7 h</b>\nle matin", "couleur": "#FF8800", "taille": "grand"}},
		[]any{o{"texte": "  "}},
		[]any{o{"texte": "Voir", "lien": "/contact", "souligne": true}, o{"texte": "non", "lien": "javascript:alert(1)"}, o{"texte": "fin", "couleur": "accent", "barre": true}},
	}}
	html := rendre(t, o{}, o{"type": "texte", "texte": riche})
	for _, x := range []string{"<p>Pain <strong><em>chaud</em></strong><span class=\"t-grand c-ff8800\"> à &lt;b&gt;7 h&lt;/b&gt;<br>le matin</span></p>", `<a href="./contact/"><u>Voir</u></a>non<span class="c-accent"><s>fin</s></span>`} {
		if !strings.Contains(html, x) {
			t.Errorf("%s absent de %s", x, html)
		}
	}
	if strings.Contains(html, "javascript") || strings.Contains(html, "<p>  </p>") {
		t.Errorf("rendu : %s", html)
	}
	if css := blocs.CSSPage(o{"blocs": []any{o{"type": "texte", "texte": riche}}}, blocs.DesignDe("foret")); css != ".c-ff8800{color:#ff8800}\n" {
		t.Errorf("couleur du texte : %s", css)
	}
	titre := o{"riche": []any{[]any{o{"texte": "Le "}, o{"texte": "bon", "italique": true}}}}
	for _, typ := range []string{"entete", "duo", "galerie", "cartes", "contact"} {
		if html := rendre(t, o{}, o{"type": typ, "titre": titre}); !strings.Contains(html, "Le <em>bon</em></h") {
			t.Errorf("%s : %s", typ, html)
		}
	}
	page := o{"blocs": []any{o{"id": "b1", "type": "duo", "titre": titre, "texte": o{"riche": []any{[]any{o{"texte": "a", "gras": true}}}}}, o{"id": "b2", "type": "texte", "texte": "simple"}}}
	if !valide(t, "page", page) {
		t.Error("texte mis en forme refusé")
	}
	for _, mal := range []any{o{"riche": "x"}, o{"html": "<b>"}, o{"riche": []any{[]any{o{"texte": "a", "onclick": "x"}}}}, o{"riche": []any{[]any{o{"texte": "a", "lien": "javascript:x"}}}}, 5.0} {
		if valide(t, "page", o{"blocs": []any{o{"id": "b1", "type": "texte", "texte": mal}}}) {
			t.Errorf("accepté : %v", mal)
		}
	}
}

// Un site créé en v1.8 a son design ; un ancien manifeste le reçoit, sans jamais perdre une page nommée « Design ».
func TestPageDesign(t *testing.T) {
	files, err := blocs.Creer(blocs.Demande{Nom: "x", Theme: "prune", Pages: []blocs.NouvellePage{{Label: "Design", Modele: "vide"}, {Label: "Theme", Modele: "vide"}}})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := blocs.Lire(files[blocs.ManifestPath])
	if m.Valide() != nil {
		t.Fatal(m.Valide())
	}
	if _, ok := m.Page("design"); !ok {
		t.Error("page « Design » de la personne perdue")
	}
	if _, ok := m.Page(blocs.DesignID); !ok || m.Pages[len(m.Pages)-1].ID != blocs.DesignID {
		t.Errorf("réglage du design absent ou mal placé : %+v", m.Pages)
	}
	if !strings.Contains(string(files[blocs.DesignPath]), "playfair") {
		t.Error("design choisi non repris")
	}
	ancien := blocs.Manifeste{Constructeur: true, Pages: []blocs.Page{{ID: "accueil", Label: "Accueil", File: "accueil.json", Schema: "schema/page.schema.json", Blocs: true}}}
	ancien.AvecDesign()
	ancien.AvecDesign()
	if len(ancien.Pages) != 2 || ancien.Valide() != nil {
		t.Errorf("%+v %v", ancien.Pages, ancien.Valide())
	}
}
