package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp/syntax"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

// Un schéma peut venir d'un inconnu (.zip, dépôt GitHub). Quelques lignes suffisent à en écrire un qui occupe le
// processeur pendant des heures : renvois qui doublent à chaque niveau, récursion, expression régulière énorme.
// verifierCout calcule AVANT de valider le travail maximal, et refuse au-delà. La validation ne peut pas être
// interrompue une fois lancée.
const (
	maxTravail  = 1_500_000   // nœuds du schéma (renvois dépliés) × nœuds du document
	maxSchema   = 20_000      // nœuds du schéma, renvois dépliés (la plus grosse page réelle : 900)
	maxRegle    = 150_000_000 // instructions des expressions (renvois dépliés) × longueur totale des textes
	maxListe    = 200         // éléments d'une liste dans une page en blocs (le schéma s'arrête à 80)
	maxElements = 20_000      // nœuds d'une page en blocs
	maxNombre   = 40          // caractères d'un nombre : « 1e999999 » occuperait le processeur à lui seul
	maxDepth    = 200         // imbrication d'un document ou d'un schéma
	maxPatterns = 400         // expressions régulières différentes
)

// ErrTropComplexe : schéma ou document trop coûteux à vérifier.
var ErrTropComplexe = errors.New("schéma trop complexe")

type coutDoc struct {
	noeuds, texte, liste int // liste : la plus longue
	err                  error
}

func mesurer(v any, d *coutDoc) {
	d.noeuds++
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			d.texte += len(k)
			mesurer(e, d)
		}
	case []any:
		d.liste = max(d.liste, len(x))
		for _, e := range x {
			mesurer(e, d)
		}
	case string:
		d.texte += len(x)
	case json.Number:
		if !nombreSimple(x) {
			d.err = fmt.Errorf("%w : nombre hors limites", ErrTropComplexe)
		}
	}
}

// nombreSimple refuse les nombres qu'un calcul exact ferait exploser. Un nombre à virgule habituel passe toujours.
func nombreSimple(n json.Number) bool {
	if len(n) > maxNombre {
		return false
	}
	_, err := n.Float64()
	return err == nil
}

// lireJSON décode en gardant les nombres tels quels : c'est aussi ce que fait la validation, donc rien ne lui échappe.
func lireJSON(raw []byte) (v any, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	err = dec.Decode(&v)
	return v, err
}

// profondeur borne l'imbrication sans décoder : un JSON à 200 000 crochets ferait déborder les fonctions récursives.
func profondeur(raw []byte) error {
	n, texte, echappe := 0, false, false
	for _, c := range raw {
		switch {
		case echappe:
			echappe = false
		case texte && c == '\\':
			echappe = true
		case c == '"':
			texte = !texte
		case texte:
		case c == '{' || c == '[':
			if n++; n > maxDepth {
				return ErrTropComplexe
			}
		case c == '}' || c == ']':
			n--
		}
	}
	return nil
}

// poids d'un morceau de schéma, renvois dépliés : ses nœuds, et les instructions de ses expressions régulières.
type poids struct{ noeuds, regles int }

func (p poids) plus(q poids) poids {
	return poids{min(p.noeuds+q.noeuds, maxSchema+1), min(p.regles+q.regles, maxRegle+1)}
}

type compteur struct {
	racine   any
	vus      map[string]poids // renvoi -> coût déjà calculé
	encours  map[string]bool
	patterns map[string]int // expression -> instructions
}

func verifierCout(schema, doc []byte) error {
	if err := errors.Join(profondeur(schema), profondeur(doc)); err != nil {
		return err
	}
	s, err := lireJSON(schema)
	if err != nil {
		return nil // schéma illisible : refusé juste après par le même décodeur, avec un meilleur message
	}
	v, err := lireJSON(doc)
	if err != nil {
		return nil
	}
	var d, dansSchema coutDoc
	mesurer(v, &d)
	mesurer(s, &dansSchema)
	if err := errors.Join(d.err, dansSchema.err); err != nil {
		return err
	}
	// Les vieilles versions du format changent le sens des renvois (« id ») : le calcul serait faux.
	if m, ok := s.(map[string]any); ok {
		if v, ok := m["$schema"].(string); ok && !versionsSchema[strings.TrimSuffix(v, "#")] {
			return fmt.Errorf("%w : $schema %q non accepté", ErrTropComplexe, v)
		}
	}
	if blocs.SchemaInterne(schema) {
		// Schéma connu, mais chaque bloc faux coûte cher à expliquer : 300 000 « {} » (1 Mo) prenaient 2,4 Go de mémoire.
		if d.liste > maxListe || d.noeuds > maxElements {
			return ErrTropComplexe
		}
		return nil
	}
	c := compteur{racine: s, vus: map[string]poids{}, encours: map[string]bool{}, patterns: map[string]int{}}
	p, err := c.cout(s, true)
	if err != nil {
		return err
	}
	if p.noeuds > maxSchema || p.noeuds*d.noeuds > maxTravail || p.regles*max(d.texte, 1) > maxRegle {
		return ErrTropComplexe
	}
	return nil
}

var versionsSchema = map[string]bool{
	"http://json-schema.org/draft-07/schema":       true,
	"https://json-schema.org/draft/2019-09/schema": true,
	"https://json-schema.org/draft/2020-12/schema": true,
}

// cout pèse le schéma une fois tous les renvois dépliés (plafonné : le calcul lui-même ne déborde pas).
func (c *compteur) cout(v any, racine bool) (poids, error) {
	n := poids{noeuds: 1}
	ajouter := func(e any) error {
		k, err := c.cout(e, false)
		n = n.plus(k)
		return err
	}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if err := ajouter(e); err != nil {
				return poids{}, err
			}
		}
	case map[string]any:
		// Ces mots-clés changent la cible des renvois : inutiles ici, ils fausseraient le calcul.
		for _, k := range []string{"$dynamicRef", "$recursiveRef", "$anchor", "$dynamicAnchor"} {
			if _, ok := x[k].(string); ok {
				return poids{}, fmt.Errorf("%w : %s non accepté", ErrTropComplexe, k)
			}
		}
		if _, ok := x["$id"].(string); ok && !racine {
			return poids{}, fmt.Errorf("%w : $id non accepté", ErrTropComplexe)
		}
		if ref, ok := x["$ref"].(string); ok {
			k, err := c.renvoi(ref)
			if err != nil {
				return poids{}, err
			}
			n = n.plus(k)
		}
		if p, ok := x["pattern"].(string); ok {
			k, err := c.expression(p)
			if err != nil {
				return poids{}, err
			}
			n = n.plus(poids{regles: k})
		}
		if pp, ok := x["patternProperties"].(map[string]any); ok {
			for p := range pp {
				k, err := c.expression(p)
				if err != nil {
					return poids{}, err
				}
				n = n.plus(poids{regles: k})
			}
		}
		for k, e := range x {
			if racine && (k == "$defs" || k == "definitions") {
				continue // compté là où on y renvoie
			}
			if err := ajouter(e); err != nil {
				return poids{}, err
			}
		}
	}
	return n, nil
}

func (c *compteur) renvoi(ref string) (poids, error) {
	if n, ok := c.vus[ref]; ok {
		return n, nil
	}
	chemin, ok := strings.CutPrefix(ref, "#/")
	if !ok || c.encours[ref] {
		return poids{}, fmt.Errorf("%w : renvoi %q non accepté", ErrTropComplexe, ref)
	}
	cible := c.racine
	for _, p := range strings.Split(chemin, "/") {
		if d, err := url.PathUnescape(p); err == nil {
			p = d
		}
		m, ok := cible.(map[string]any)
		if !ok {
			return poids{}, fmt.Errorf("%w : renvoi %q", ErrTropComplexe, ref)
		}
		if cible, ok = m[strings.NewReplacer("~1", "/", "~0", "~").Replace(p)]; !ok {
			return poids{}, fmt.Errorf("%w : renvoi %q introuvable", ErrTropComplexe, ref)
		}
	}
	c.encours[ref] = true
	defer delete(c.encours, ref)
	n, err := c.cout(cible, false)
	c.vus[ref] = n
	return n, err
}

// expression renvoie la taille d'une expression régulière compilée.
func (c *compteur) expression(p string) (int, error) {
	if n, ok := c.patterns[p]; ok {
		return n, nil
	}
	if len(p) > 1000 || len(c.patterns) >= maxPatterns {
		return 0, ErrTropComplexe
	}
	n := 0
	if re, err := syntax.Parse(p, syntax.Perl); err == nil { // sinon refusée ensuite, à la lecture du schéma
		if prog, err := syntax.Compile(re.Simplify()); err == nil {
			n = len(prog.Inst)
		}
	}
	c.patterns[p] = n
	return n, nil
}
