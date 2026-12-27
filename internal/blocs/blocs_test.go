package blocs_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

type o = map[string]any

func rendre(t *testing.T, global o, liste ...any) string {
	t.Helper()
	p := blocs.Page{ID: "accueil", Label: "Accueil", Blocs: true}
	html, err := blocs.Rendre(blocs.Manifeste{Pages: []blocs.Page{p}}, p, o{"blocs": liste}, global, blocs.Options{Racine: "./"})
	if err != nil {
		t.Fatal(err)
	}
	return string(html)
}

// Chaque modèle de page respecte le schéma que l'éditeur utilisera ensuite pour enregistrer.
func TestModelesValides(t *testing.T) {
	d := blocs.Demande{Nom: "Chez <Léa>", Theme: "mer"}
	for _, m := range blocs.Modeles {
		d.Pages = append(d.Pages, blocs.NouvellePage{Label: m.Nom, Modele: m.ID})
	}
	d.Pages = append(d.Pages, blocs.NouvellePage{Label: "Page vide", Modele: "vide"})
	files, err := blocs.Creer(d)
	if err != nil {
		t.Fatal(err)
	}
	m, err := blocs.Lire(files[blocs.ManifestPath])
	if err != nil || m.Valide() != nil {
		t.Fatalf("manifeste : %v %v", err, m.Valide())
	}
	if len(m.Pages) != len(blocs.Modeles)+3 {
		t.Errorf("%d pages", len(m.Pages))
	}
	global := blocs.Objet(files["content/global.json"])
	for _, p := range m.Pages {
		problemes, err := api.ValidateDocument(files["content/"+p.Schema], files["content/"+p.File])
		if err != nil || len(problemes) > 0 {
			t.Errorf("%s : %v %v", p.ID, err, problemes)
		}
		if !p.Blocs {
			continue
		}
		html, err := blocs.Rendre(m, p, blocs.Objet(files["content/"+p.File]), global, blocs.Options{Racine: "../"})
		if err != nil {
			t.Fatalf("%s : %v", p.ID, err)
		}
		if strings.Contains(string(html), "ZgotmplZ") || strings.Contains(string(html), "<Léa>") || strings.Count(string(html), "<h1>") != 1 {
			t.Errorf("%s : rendu incorrect\n%s", p.ID, html)
		}
	}
}

// Le schéma et le gabarit connaissent les mêmes blocs, et aucun ne casse la page, même vide ou mal rempli.
func TestTousLesBlocsSAffichent(t *testing.T) {
	var s struct {
		Defs map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(blocs.Schemas()["content/schema/page.schema.json"], &s); err != nil || len(s.Defs) < 10 {
		t.Fatalf("schéma : %v", err)
	}
	for typ, def := range s.Defs {
		vide := rendre(t, o{}, o{"type": typ})
		plein, faux := o{"type": typ}, o{"type": typ}
		for k := range def.Properties {
			if k != "type" {
				plein[k], faux[k] = "MARQUE", []any{1, nil, o{"x": 1}}
			}
		}
		if !strings.Contains(vide, `class="bloc bloc-`+typ+`"`) {
			t.Errorf("%s absent", typ)
		}
		rendre(t, o{}, faux)
		if html := rendre(t, o{}, plein); typ != "separateur" && typ != "image" && !strings.Contains(html, "MARQUE") {
			t.Errorf("%s : le gabarit n'affiche rien", typ)
		}
	}
}

func TestLiensSurs(t *testing.T) {
	for lien, attendu := range map[string]string{
		"/contact": `href="./contact/"`, "/": `href="./"`, "https://exemple.fr/a?b=1&c=2": `href="https://exemple.fr/a?b=1&amp;c=2"`,
		"tel:05 57 40 13 87": `href="tel:0557401387"`, "mailto:a@b.fr": `href="mailto:a@b.fr"`,
		"javascript:alert(1)": "", "JaVaScRiPt:alert(1)": "", "data:text/html,x": "", "//pirate.test": "", " javascript:x": "", "vbscript:x": "",
	} {
		html := rendre(t, o{}, o{"type": "appel", "titre": "t", "bouton": "Aller", "lien": lien})
		if attendu == "" {
			if strings.Contains(html, "Aller</a>") {
				t.Errorf("%q ne doit donner aucun lien", lien)
			}
		} else if !strings.Contains(html, attendu) {
			t.Errorf("%q : %s introuvable", lien, attendu)
		}
	}
	html := rendre(t, o{"nom": `"><script>x</script>`}, o{"type": "image", "photo": `uploads/a.png" onerror="x`}, o{"type": "texte", "texte": "<img src=x onerror=y>"})
	if strings.Contains(html, "<script>") || strings.Contains(html, "<img") {
		t.Errorf("contenu non échappé : %s", html)
	}
}

// Les textes restent lisibles (AA) dans chaque ambiance, même avec une couleur de client très claire ou très foncée.
func TestThemesLisibles(t *testing.T) {
	for _, theme := range []string{"foret", "ardoise", "brique", "prune", "mer", "nuit"} {
		for _, couleur := range []string{"", "#FFFF00", "#000000", "#FFFFFF", "#888888", "#1E90FF"} {
			v := blocs.Variables(o{"theme": theme, "couleur": couleur})
			for _, paire := range [][2]string{{"--texte", "--fond"}, {"--texte", "--fond2"}, {"--doux", "--fond"}, {"--doux", "--fond2"}, {"--lien", "--fond"}, {"--lien", "--fond2"}, {"--sur-accent", "--accent"}} {
				if c := blocs.Contraste(v[paire[0]], v[paire[1]]); c < 4.5 {
					t.Errorf("%s %s : %s sur %s = %.1f:1", theme, couleur, paire[0], paire[1], c)
				}
			}
		}
	}
	if v := blocs.Variables(o{"couleur": "red;} body{display:none"}); strings.Contains(v["--accent"], "red") {
		t.Error("couleur non vérifiée")
	}
}
