package api

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const schemaURL = "mem:///schema.json"

// validate vérifie `doc` contre `schema`. Les mots-clés d'extension (x-widget…)
// sont ignorés par la validation. Renvoie des messages en français, ou une erreur
// si le schéma lui-même est inutilisable (erreur du site, pas du client).
func validate(schema, doc []byte) ([]string, error) {
	sch, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil, fmt.Errorf("schéma illisible : %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaURL, sch); err != nil {
		return nil, err
	}
	compiled, err := c.Compile(schemaURL)
	if err != nil {
		return nil, fmt.Errorf("schéma invalide : %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		return []string{"Le contenu envoyé n'est pas un JSON valide."}, nil
	}
	err = compiled.Validate(inst)
	if err == nil {
		return nil, nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return nil, err
	}
	var out []string
	collect(ve, &out)
	return out, nil
}

func collect(ve *jsonschema.ValidationError, out *[]string) {
	if len(ve.Causes) > 0 {
		for _, c := range ve.Causes {
			collect(c, out)
		}
		return
	}
	*out = append(*out, frenchMessage(ve))
}

func frenchMessage(ve *jsonschema.ValidationError) string {
	field := "contenu"
	if len(ve.InstanceLocation) > 0 {
		field = "« " + strings.Join(ve.InstanceLocation, " › ") + " »"
	}
	switch ve.ErrorKind.KeywordPath()[0] {
	case "required":
		return fmt.Sprintf("Un champ obligatoire est manquant (%s).", field)
	case "additionalProperties":
		return fmt.Sprintf("Champ inconnu dans %s.", field)
	case "type":
		return fmt.Sprintf("Le champ %s n'a pas le bon type de valeur.", field)
	case "minLength", "minimum", "minItems", "exclusiveMinimum":
		return fmt.Sprintf("Le champ %s est trop court ou trop petit.", field)
	case "maxLength", "maximum", "maxItems", "exclusiveMaximum":
		return fmt.Sprintf("Le champ %s est trop long ou trop grand.", field)
	case "enum", "const":
		return fmt.Sprintf("Le champ %s a une valeur non autorisée.", field)
	case "pattern", "format":
		return fmt.Sprintf("Le champ %s n'a pas le bon format.", field)
	default:
		return fmt.Sprintf("Le champ %s n'est pas valide.", field)
	}
}

// ValidateDocument valide doc contre schema et renvoie les problèmes (en français) ; exporté pour les garde-fous de publication.
func ValidateDocument(schema, doc []byte) ([]string, error) { return validate(schema, doc) }
