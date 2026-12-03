package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
)

// schemaValidator contrôle, dans le clone (branche à fusionner extraite), qu'un fichier de page
// respecte le schéma déclaré dans le manifeste. Les autres fichiers ne sont contrôlés que comme JSON.
func schemaValidator(repo string) func(path string, data []byte) error {
	return func(path string, data []byte) error {
		raw, err := os.ReadFile(filepath.Join(repo, "content", "manifest.json"))
		if err != nil {
			return fmt.Errorf("manifeste illisible : %w", err)
		}
		var m struct {
			Pages []struct {
				File   string `json:"file"`
				Schema string `json:"schema"`
			} `json:"pages"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("manifeste invalide : %w", err)
		}
		rel := strings.TrimPrefix(path, "content/")
		for _, p := range m.Pages {
			if p.File != rel {
				continue
			}
			schema, err := os.ReadFile(filepath.Join(repo, "content", filepath.FromSlash(p.Schema)))
			if err != nil {
				return fmt.Errorf("schéma illisible : %w", err)
			}
			problems, err := api.ValidateDocument(schema, data)
			if err != nil {
				return fmt.Errorf("validation impossible : %w", err)
			}
			if len(problems) > 0 {
				return fmt.Errorf("non conforme au schéma : %s", strings.Join(problems, " ; "))
			}
		}
		return nil
	}
}
