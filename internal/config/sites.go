// Package config charge la configuration multi-sites (sites.yaml).
package config

import (
	"bytes"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var siteIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

const (
	maxNameRunes  = 80 // nom affiché dans l'en-tête du panel
	maxRenderArgs = 8  // commande de pré-rendu : programme + arguments
)

// Site décrit un site client géré par le panel.
type Site struct {
	ID     string `yaml:"id"`
	Dir    string `yaml:"dir"`
	Domain string `yaml:"domain"`
	// Repo : clone Git de travail du site (jamais le dossier servi). Vide = pas de publication Git.
	Repo string `yaml:"repo"`
	// Remote : dépôt GitHub privé du client (URL ou nom de remote). Vide = pas de push.
	Remote string `yaml:"remote"`
	// Name : nom du client affiché dans l'en-tête du panel (optionnel).
	Name string `yaml:"name"`
	// Render : commande lancée après chaque enregistrement pour refaire les pages HTML du site
	// (ex. [node, /var/www/site/prerendu.mjs, /var/www/site]). Exécutée sans shell ; vide = rien.
	Render []string `yaml:"render"`
}

// Registry est l'ensemble des sites connus, en lecture seule après Load.
type Registry struct {
	sites   map[string]Site
	contact string
}

// Empty renvoie un registre sans site : version locale, où tout se crée depuis le panel.
func Empty() *Registry { return &Registry{sites: map[string]Site{}} }

// Contact renvoie l'adresse proposée aux clients (« Écrire à Maël »), vide si non configurée.
func (r *Registry) Contact() string { return r.contact }

// Lookup renvoie le site d'un identifiant. L'identifiant doit venir du compte
// authentifié, jamais d'un paramètre de la requête.
func (r *Registry) Lookup(id string) (Site, bool) {
	s, ok := r.sites[id]
	return s, ok
}

// Sites renvoie une copie de la liste des sites.
func (r *Registry) Sites() []Site {
	out := make([]Site, 0, len(r.sites))
	for _, s := range r.sites {
		out = append(out, s)
	}
	return out
}

type file struct {
	// Contact : adresse email affichée aux clients pour écrire à Maël (optionnel).
	Contact string `yaml:"contact"`
	Sites   []Site `yaml:"sites"`
}

// Load lit et valide un fichier sites.yaml.
func Load(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", path, err)
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("analyse de %s : %w", path, err)
	}
	if len(f.Sites) == 0 {
		return nil, fmt.Errorf("%s : aucun site déclaré", path)
	}
	if f.Contact != "" {
		if a, err := mail.ParseAddress(f.Contact); err != nil || a.Address != f.Contact {
			return nil, fmt.Errorf("%s : contact n'est pas une adresse email simple : %q", path, f.Contact)
		}
	}
	reg := &Registry{sites: make(map[string]Site, len(f.Sites)), contact: f.Contact}
	for i, s := range f.Sites {
		if err := validate(s); err != nil {
			return nil, fmt.Errorf("%s : site n°%d : %w", path, i+1, err)
		}
		if _, dup := reg.sites[s.ID]; dup {
			return nil, fmt.Errorf("%s : identifiant en double %q", path, s.ID)
		}
		reg.sites[s.ID] = s
	}
	return reg, nil
}

func validate(s Site) error {
	if !siteIDPattern.MatchString(s.ID) {
		return fmt.Errorf("identifiant invalide %q (a-z, 0-9, tirets)", s.ID)
	}
	if !filepath.IsAbs(s.Dir) {
		return fmt.Errorf("dir doit être un chemin absolu : %q", s.Dir)
	}
	if info, err := os.Stat(s.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("dir introuvable ou non dossier : %q", s.Dir)
	}
	if s.Repo != "" {
		if !filepath.IsAbs(s.Repo) {
			return fmt.Errorf("repo doit être un chemin absolu : %q", s.Repo)
		}
		if info, err := os.Stat(s.Repo); err != nil || !info.IsDir() {
			return fmt.Errorf("repo introuvable ou non dossier : %q", s.Repo)
		}
	}
	if s.Domain == "" {
		return fmt.Errorf("domain manquant pour %q", s.ID)
	}
	if err := validateRender(s.Render); err != nil {
		return err
	}
	return validateName(s.Name)
}

// validateRender : programme en chemin absolu (aucune recherche dans PATH), arguments non vides.
func validateRender(cmd []string) error {
	if len(cmd) == 0 {
		return nil
	}
	if len(cmd) > maxRenderArgs {
		return fmt.Errorf("render : %d éléments au plus", maxRenderArgs)
	}
	if !filepath.IsAbs(cmd[0]) {
		return fmt.Errorf("render : le programme doit être un chemin absolu : %q", cmd[0])
	}
	for _, a := range cmd {
		if strings.TrimSpace(a) == "" || strings.ContainsRune(a, 0) {
			return fmt.Errorf("render : argument vide ou invalide")
		}
	}
	return nil
}

func validateName(name string) error {
	if utf8.RuneCountInString(name) > maxNameRunes {
		return fmt.Errorf("name dépasse %d caractères", maxNameRunes)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("name contient un caractère de contrôle")
		}
	}
	return nil
}
