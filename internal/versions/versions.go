// Package versions garde l'historique d'un site modifié directement en fichiers, sans Git :
// après chaque enregistrement, une copie complète des textes (content/**) est posée à côté du site.
// Les images ne sont pas recopiées : leur nom est unique et le panel ne les efface jamais.
package versions

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	dirMode  = 0o750
	fileMode = 0o640
	layout   = "20060102T150405.000"
)

// ErrNotFound : identifiant de version inconnu.
var ErrNotFound = errors.New("version introuvable")

var idPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{3}-[0-9a-f]{6}$`)

// Entry décrit une version, sans son contenu.
type Entry struct {
	ID   string    `json:"id"`
	Date time.Time `json:"date"`
	Page string    `json:"page"`           // page enregistrée, ou « site »
	Note string    `json:"note,omitempty"` // ce qui s'est passé, en clair
	By   string    `json:"by,omitempty"`
}

type file struct {
	Entry
	Files map[string]string `json:"files"` // « content/accueil.json » -> texte
}

// Save copie l'état actuel de siteDir/content dans dir, et ne garde que les max versions les plus récentes.
func Save(dir, siteDir string, e Entry, max int) (Entry, error) {
	files, err := Collect(siteDir)
	if err != nil {
		return Entry{}, err
	}
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return Entry{}, err
	}
	e.Date = e.Date.UTC()
	e.ID = e.Date.Format(layout) + "-" + hex.EncodeToString(suffix)
	raw, err := json.Marshal(file{Entry: e, Files: files})
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return Entry{}, err
	}
	tmp := filepath.Join(dir, ".tmp-"+e.ID)
	if err := os.WriteFile(tmp, raw, fileMode); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(tmp, filepath.Join(dir, e.ID+".json")); err != nil {
		return Entry{}, err
	}
	return e, prune(dir, max)
}

// Collect lit tous les fichiers de siteDir/content (les liens symboliques sont ignorés).
func Collect(siteDir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(siteDir, "content"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(siteDir, p)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	return files, err
}

func ids(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if id := strings.TrimSuffix(e.Name(), ".json"); idPattern.MatchString(id) {
			out = append(out, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out, nil
}

func prune(dir string, max int) error {
	all, err := ids(dir)
	if err != nil {
		return err
	}
	for i := max; i < len(all); i++ {
		if err := os.Remove(filepath.Join(dir, all[i]+".json")); err != nil {
			return err
		}
	}
	return nil
}

func read(dir, id string) (file, error) {
	var f file
	if !idPattern.MatchString(id) {
		return f, ErrNotFound
	}
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return f, ErrNotFound
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, fmt.Errorf("version %s : %w", id, err)
	}
	return f, nil
}

// entete lit la description d'une version sans décoder les textes, écrits en dernier : lister 100 versions d'un gros
// site ne coûte presque rien.
func entete(dir, id string) (Entry, error) {
	f, err := os.Open(filepath.Join(dir, id+".json"))
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	raw := make([]byte, 4<<10)
	n, err := io.ReadFull(f, raw)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Entry{}, err
	}
	tete, _, ok := bytes.Cut(raw[:n], []byte(`,"files":{`))
	if !ok { // description plus longue que prévu : lecture complète
		v, err := read(dir, id)
		return v.Entry, err
	}
	var e Entry
	err = json.Unmarshal(append(tete, '}'), &e)
	return e, err
}

// List renvoie les versions, de la plus récente à la plus ancienne.
func List(dir string) ([]Entry, error) {
	all, err := ids(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(all))
	for _, id := range all {
		e, err := entete(dir, id)
		if err != nil {
			continue // une version abîmée ne cache pas les autres
		}
		out = append(out, e)
	}
	return out, nil
}

// Files renvoie les fichiers d'une version (chemin -> texte).
func Files(dir, id string) (Entry, map[string]string, error) {
	f, err := read(dir, id)
	return f.Entry, f.Files, err
}
