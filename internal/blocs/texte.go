package blocs

import (
	"html/template"
	"sort"
	"strings"
)

// Un texte est soit une simple chaîne (comme avant la v1.8), soit { "riche": [ paragraphe, … ] } où un paragraphe est
// une liste de morceaux { "texte": …, "gras": true, "italique": true, "taille": "grand", "couleur": "#…", "lien": … }.
// Jamais de HTML dans le contenu : il n'y a rien à nettoyer, donc rien à oublier.

type morceau struct {
	Lignes                          []string
	Gras, Italique, Souligne, Barre bool
	Classe                          string
	Lien                            template.URL
}

const (
	maxParagraphes = 60
	maxMorceaux    = 80
)

var taillesTexte = map[string]string{"petit": "t-petit", "grand": "t-grand", "tres-grand": "t-tresgrand"}

func riche(v any) ([]any, bool) {
	l, ok := objet(v)["riche"].([]any)
	if len(l) > maxParagraphes {
		l = l[:maxParagraphes]
	}
	return l, ok
}

func morceauxDe(p any) []map[string]any {
	l := objets(p)
	if len(l) > maxMorceaux {
		l = l[:maxMorceaux]
	}
	return l
}

// brut renvoie le texte sans sa mise en forme.
func brut(v any) string {
	l, ok := riche(v)
	if !ok {
		return texte(v)
	}
	var out []string
	for _, p := range l {
		var s strings.Builder
		for _, m := range morceauxDe(p) {
			s.WriteString(texte(m["texte"]))
		}
		out = append(out, s.String())
	}
	return strings.TrimSpace(strings.Join(out, "\n\n"))
}

// paragraphesDe découpe un texte en paragraphes de morceaux, prêts pour le gabarit.
func (op Options) paragraphesDe(v any) [][]morceau {
	l, ok := riche(v)
	if !ok {
		var out [][]morceau
		for _, p := range paragraphes(v) {
			out = append(out, []morceau{{Lignes: p}})
		}
		return out
	}
	var out [][]morceau
	for _, p := range l {
		var ligne []morceau
		plein := false
		for _, m := range morceauxDe(p) {
			t := strings.ReplaceAll(texte(m["texte"]), "\r\n", "\n")
			if t == "" {
				continue
			}
			plein = plein || strings.TrimSpace(t) != ""
			x := morceau{Lignes: strings.Split(t, "\n"), Gras: m["gras"] == true, Italique: m["italique"] == true, Souligne: m["souligne"] == true, Barre: m["barre"] == true}
			cl := []string{}
			if c := taillesTexte[texte(m["taille"])]; c != "" {
				cl = append(cl, c)
			}
			if c := texte(m["couleur"]); c == "accent" || c == "doux" {
				cl = append(cl, "c-"+c)
			} else if hexPattern.MatchString(c) {
				cl = append(cl, "c-"+strings.ToLower(c[1:]))
			}
			x.Classe = strings.Join(cl, " ")
			if m["lien"] != nil {
				x.Lien = op.lien(m["lien"])
			}
			ligne = append(ligne, x)
		}
		if plein {
			out = append(out, ligne)
		}
	}
	return out
}

// uneLigne : titres et légendes. Tous les morceaux à la suite, sans paragraphe.
func (op Options) uneLigne(v any) []morceau {
	var out []morceau
	for i, p := range op.paragraphesDe(v) {
		if i > 0 {
			out = append(out, morceau{Lignes: []string{" "}})
		}
		out = append(out, p...)
	}
	return out
}

// couleursDuTexte relève les couleurs #rrggbb choisies dans les textes d'un bloc.
func couleursDuTexte(v any, vues map[string]bool, profondeur int) {
	if profondeur > 8 || len(vues) > 200 {
		return
	}
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == "couleur" && hexPattern.MatchString(texte(e)) {
				vues[strings.ToLower(texte(e))] = true
			} else if k != "apparence" {
				couleursDuTexte(e, vues, profondeur+1)
			}
		}
	case []any:
		for _, e := range x {
			couleursDuTexte(e, vues, profondeur+1)
		}
	}
}

func clesTriees(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
