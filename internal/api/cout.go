package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp/syntax"
	"strings"
)

// Un schéma peut venir d'un inconnu (.zip, dépôt GitHub). Quelques lignes suffisent à en écrire un qui occupe le
// processeur pendant des heures : renvois qui doublent à chaque niveau, récursion, expression régulière énorme.
// verifierCout calcule AVANT de valider le travail maximal, et refuse au-delà. La validation ne peut pas être
// interrompue une fois lancée.
const (
	maxTravail  = 40_000_000 // nœuds du schéma (renvois dépliés) × nœuds du document
	maxRegle    = 20_000_000 // instructions de l'expression × longueur du plus long texte
	maxDepth    = 200        // imbrication d'un document ou d'un schéma
	maxPatterns = 400        // expressions régulières différentes
)

// ErrTropComplexe : schéma ou document trop coûteux à vérifier.
var ErrTropComplexe = errors.New("schéma trop complexe")

type coutDoc struct{ noeuds, texte int }

func mesurer(v any, d *coutDoc) {
	d.noeuds++
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			d.texte = max(d.texte, len(k))
			mesurer(e, d)
		}
	case []any:
		for _, e := range x {
			mesurer(e, d)
		}
	case string:
		d.texte = max(d.texte, len(x))
	}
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

type compteur struct {
	racine   any
	vus      map[string]int // renvoi -> coût déjà calculé
	encours  map[string]bool
	patterns map[string]bool
}

func verifierCout(schema, doc []byte) error {
	if err := errors.Join(profondeur(schema), profondeur(doc)); err != nil {
		return err
	}
	var s, v any
	if json.Unmarshal(schema, &s) != nil || json.NewDecoder(bytes.NewReader(doc)).Decode(&v) != nil {
		return nil // JSON invalide : refusé juste après, avec un meilleur message
	}
	c := compteur{racine: s, vus: map[string]int{}, encours: map[string]bool{}, patterns: map[string]bool{}}
	n, err := c.cout(s, true)
	if err != nil {
		return err
	}
	var d coutDoc
	mesurer(v, &d)
	if n*d.noeuds > maxTravail {
		return ErrTropComplexe
	}
	return c.expressions(d.texte)
}

// cout compte les nœuds du schéma une fois tous les renvois dépliés, plafonné à maxTravail.
func (c *compteur) cout(v any, racine bool) (int, error) {
	n := 1
	ajouter := func(e any) error {
		k, err := c.cout(e, false)
		n = min(n+k, maxTravail+1)
		return err
	}
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if err := ajouter(e); err != nil {
				return 0, err
			}
		}
	case map[string]any:
		// Ces mots-clés changent la cible des renvois : inutiles ici, ils fausseraient le calcul.
		for _, k := range []string{"$dynamicRef", "$recursiveRef", "$anchor", "$dynamicAnchor"} {
			if _, ok := x[k].(string); ok {
				return 0, fmt.Errorf("%w : %s non accepté", ErrTropComplexe, k)
			}
		}
		if _, ok := x["$id"].(string); ok && !racine {
			return 0, fmt.Errorf("%w : $id non accepté", ErrTropComplexe)
		}
		if ref, ok := x["$ref"].(string); ok {
			k, err := c.renvoi(ref)
			if err != nil {
				return 0, err
			}
			n = min(n+k, maxTravail+1)
		}
		if p, ok := x["pattern"].(string); ok {
			c.patterns[p] = true
		}
		if pp, ok := x["patternProperties"].(map[string]any); ok {
			for p := range pp {
				c.patterns[p] = true
			}
		}
		for k, e := range x {
			if racine && (k == "$defs" || k == "definitions") {
				continue // compté là où on y renvoie
			}
			if err := ajouter(e); err != nil {
				return 0, err
			}
		}
	}
	return n, nil
}

func (c *compteur) renvoi(ref string) (int, error) {
	if n, ok := c.vus[ref]; ok {
		return n, nil
	}
	chemin, ok := strings.CutPrefix(ref, "#/")
	if !ok || c.encours[ref] {
		return 0, fmt.Errorf("%w : renvoi %q non accepté", ErrTropComplexe, ref)
	}
	cible := c.racine
	for _, p := range strings.Split(chemin, "/") {
		if d, err := url.PathUnescape(p); err == nil {
			p = d
		}
		m, ok := cible.(map[string]any)
		if !ok {
			return 0, fmt.Errorf("%w : renvoi %q", ErrTropComplexe, ref)
		}
		if cible, ok = m[strings.NewReplacer("~1", "/", "~0", "~").Replace(p)]; !ok {
			return 0, fmt.Errorf("%w : renvoi %q introuvable", ErrTropComplexe, ref)
		}
	}
	c.encours[ref] = true
	defer delete(c.encours, ref)
	n, err := c.cout(cible, false)
	c.vus[ref] = n
	return n, err
}

func (c *compteur) expressions(texte int) error {
	if len(c.patterns) > maxPatterns {
		return ErrTropComplexe
	}
	for p := range c.patterns {
		if len(p) > 1000 {
			return ErrTropComplexe
		}
		re, err := syntax.Parse(p, syntax.Perl)
		if err != nil {
			continue // refusée ensuite, à la lecture du schéma
		}
		prog, err := syntax.Compile(re.Simplify())
		if err != nil {
			continue
		}
		if len(prog.Inst)*max(texte, 1) > maxRegle {
			return ErrTropComplexe
		}
	}
	return nil
}
