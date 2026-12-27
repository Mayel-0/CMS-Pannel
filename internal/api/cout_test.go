package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/blocs"
)

// Attaques trouvées à l'audit du 27/12/2026 : chacune bloquait un cœur du serveur pendant des minutes ou des heures.
func TestSchemasQuiBloquentRefuses(t *testing.T) {
	defs := map[string]any{"a26": map[string]any{"type": "object"}}
	for i := range 26 {
		r := map[string]string{"$ref": fmt.Sprintf("#/$defs/a%d", i+1)}
		defs[fmt.Sprintf("a%d", i)] = map[string]any{"allOf": []any{r, r}}
	}
	expo, _ := json.Marshal(map[string]any{"$defs": defs, "$ref": "#/$defs/a0"})
	texte, _ := json.Marshal(strings.Repeat("a", 900_000))
	grand := "[" + strings.Repeat("{},", 200_000) + "{}]"
	for nom, c := range map[string][2]string{
		"explosion":        {string(expo), `{}`},
		"récursion":        {`{"items":{"allOf":[{"$ref":"#"},{"$ref":"#"}]}}`, strings.Repeat("[", 24) + strings.Repeat("]", 24)},
		"boucle":           {`{"$defs":{"a":{"$ref":"#/$defs/b"},"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`, `{}`},
		"expression":       {`{"pattern":"(((a{1,30}){1,30}))*$"}`, string(texte)},
		"clé expression":   {`{"patternProperties":{"(((a{1,30}){1,30}))*$":true}}`, `{` + string(texte) + `:1}`},
		"$id imbriqué":     {`{"$defs":{"x":{"$id":"http://a/b","$ref":"#/$defs/y"}},"$ref":"#/$defs/x"}`, `{}`},
		"$dynamicRef":      {`{"$dynamicRef":"#a"}`, `{}`},
		"renvoi extérieur": {`{"$ref":"file:///etc/passwd"}`, `{}`},
		"imbrication":      {`{}`, strings.Repeat("[", 100_000) + strings.Repeat("]", 100_000)},
		// Audit du soir : un nombre hors limites faisait échouer la lecture, donc sauter tout le contrôle.
		"nombre hors limites": {string(expo), `{"n":1e999}`},
		"nombre dans schéma":  {`{"minimum":1e999999}`, `1`},
		"nombres géants":      {`{"items":{"minimum":3}}`, "[" + strings.Repeat("1e999999,", 100_000) + "1]"},
		"nombre très long":    {`{"type":"integer"}`, strings.Repeat("9", 500_000)},
		"vieux format":        {`{"$schema":"http://json-schema.org/draft-04/schema#","id":"mem:///x"}`, `{}`},
		"expression répétée":  {`{"allOf":[` + strings.Repeat(`{"pattern":"(a|b)c$"},`, 4096) + `{}]}`, string(texte)},
		"beaucoup de tout":    {`{"items":{"allOf":[` + strings.Repeat(`{"type":"object"},`, 400) + `{}]}}`, grand},
	} {
		debut := time.Now()
		_, err := validate([]byte(c[0]), []byte(c[1]))
		if !errors.Is(err, ErrTropComplexe) {
			t.Errorf("%s : %v", nom, err)
		}
		if d := time.Since(debut); d > 2*time.Second {
			t.Errorf("%s : refusé en %s", nom, d)
		}
	}
}

// Ce qui passe le contrôle de coût reste rapide, même sur les mots-clés qui comparent tout avec tout.
func TestAccepteEtRapide(t *testing.T) {
	l := make([]any, 60_000)
	for i := range l {
		l[i] = map[string]any{"a": i}
	}
	doc, _ := json.Marshal(l)
	debut := time.Now()
	_, err := validate([]byte(`{"type":"array","uniqueItems":true}`), doc)
	if d := time.Since(debut); d > 2*time.Second {
		t.Errorf("uniqueItems : %s (%v)", d, err)
	}
}

// Une grosse page honnête passe toujours : 80 blocs, dont des listes de 80 produits.
func TestGrossePageAcceptee(t *testing.T) {
	schema, err := os.ReadFile("../blocs/assets/page.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	produits := make([]any, 80)
	for i := range produits {
		produits[i] = map[string]any{"nom": "Produit", "prix": "12 €", "description": strings.Repeat("mot ", 40), "photo": "", "alt": "", "etiquette": ""}
	}
	page := make([]any, 80)
	for i := range page {
		if page[i] = (map[string]any{"id": fmt.Sprintf("b%d", i), "type": "texte", "texte": strings.Repeat("mot ", 900)}); i%8 == 0 {
			page[i] = map[string]any{"id": fmt.Sprintf("b%d", i), "type": "produits", "titre": "Tarifs", "presentation": "photos", "produits": produits}
		}
	}
	doc, _ := json.Marshal(map[string]any{"titre": "", "description": "", "blocs": page})
	debut := time.Now()
	if p, err := validate(schema, doc); err != nil || len(p) > 0 {
		t.Fatalf("%v %v", err, p)
	}
	t.Logf("%d Ko vérifiés en %s", len(doc)>>10, time.Since(debut))
}

func FuzzValidate(f *testing.F) {
	f.Add([]byte(`{"type":"object","properties":{"a":{"pattern":"^a+$"}}}`), []byte(`{"a":"aa","n":1e999}`))
	f.Add([]byte(`{"$defs":{"a":{"items":{"$ref":"#/$defs/b"}},"b":{"enum":[1,"x"]}},"$ref":"#/$defs/a"}`), []byte(`[1,"x",[2]]`))
	f.Fuzz(func(t *testing.T, schema, doc []byte) {
		debut := time.Now()
		_, _ = validate(schema, doc)
		if d := time.Since(debut); d > 3*time.Second {
			t.Fatalf("%s", d)
		}
	})
}

// Une page en blocs remplie d'éléments vides : chaque erreur garde de la mémoire, 1 Mo envoyé en prenait 2 400.
func TestPageDeBlocsFausseBornee(t *testing.T) {
	schema := blocs.Schemas()["content/schema/page.schema.json"]
	doc := `{"titre":"x","blocs":[` + strings.Repeat("{},", 300_000) + `{}]}`
	if _, err := validate(schema, []byte(doc)); !errors.Is(err, ErrTropComplexe) {
		t.Errorf("%v", err)
	}
}
