// Package faux imite, en mémoire, la petite partie de l'API GitHub utilisée par le panel. Pour les tests seulement.
package faux

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/Mayel-0/CMS-Pannel/internal/github"
)

type commit struct {
	parent, message string
	files           map[string]string // chemin -> empreinte
}

type depot struct {
	private bool
	head    string
	commits map[string]commit
	trees   map[string]map[string]string
	blobs   map[string][]byte
}

// GitHub : un seul compte (« testeur »), un jeton accepté.
type GitHub struct {
	Jeton string
	mu    sync.Mutex
	repos map[string]*depot
	n     int
}

// New crée un faux GitHub avec des dépôts vides.
func New(jeton string, vides ...string) *GitHub {
	g := &GitHub{Jeton: jeton, repos: map[string]*depot{}}
	for _, v := range vides {
		g.repos[v] = nouveau()
	}
	return g
}

func nouveau() *depot {
	return &depot{private: true, commits: map[string]commit{}, trees: map[string]map[string]string{}, blobs: map[string][]byte{}}
}

func (g *GitHub) id(p string) string { g.n++; return fmt.Sprintf("%s%038d", p, g.n) }

// Ecrire simule une modification faite directement sur GitHub.
func (g *GitHub) Ecrire(repo, path, data string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := g.repos[repo]
	files := map[string]string{}
	for k, v := range d.commits[d.head].files {
		files[k] = v
	}
	sha := github.BlobSHA([]byte(data))
	d.blobs[sha], files[path] = []byte(data), sha
	id := g.id("c0")
	d.commits[id] = commit{d.head, "modification sur github.com", files}
	d.head = id
}

// Lire renvoie un fichier de la branche principale.
func (g *GitHub) Lire(repo, path string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := g.repos[repo]
	sha, ok := d.commits[d.head].files[path]
	return string(d.blobs[sha]), ok
}

// Messages renvoie les messages de commit, du plus récent au plus ancien.
func (g *GitHub) Messages(repo string) (out []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d := g.repos[repo]
	for id := d.head; id != ""; id = d.commits[id].parent {
		out = append(out, d.commits[id].message)
	}
	return out
}

func rep(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (g *GitHub) vue(nom string, d *depot) map[string]any {
	return map[string]any{"full_name": nom, "private": d.private, "default_branch": "main", "permissions": map[string]bool{"push": true}}
}

type obj = map[string]any

func (g *GitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+g.Jeton {
		rep(w, 401, obj{"message": "Bad credentials"})
		return
	}
	var in map[string]json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&in)
	str := func(k string) (s string) { _ = json.Unmarshal(in[k], &s); return }
	switch r.URL.Path {
	case "/user":
		rep(w, 200, obj{"login": "testeur"})
		return
	case "/user/repos":
		if r.Method == "POST" {
			nom := "testeur/" + str("name")
			if g.repos[nom] != nil {
				rep(w, 422, obj{"message": "name already exists"})
				return
			}
			d := nouveau()
			g.repos[nom] = d
			g.premier(d, "README.md", []byte("# "+nom))
			rep(w, 201, g.vue(nom, d))
			return
		}
		noms := []string{}
		for n := range g.repos {
			noms = append(noms, n)
		}
		sort.Strings(noms)
		out := []any{}
		for _, n := range noms {
			out = append(out, g.vue(n, g.repos[n]))
		}
		rep(w, 200, out)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/repos/"), "/", 3)
	if len(parts) < 2 || g.repos[parts[0]+"/"+parts[1]] == nil {
		rep(w, 404, obj{"message": "Not Found"})
		return
	}
	nom := parts[0] + "/" + parts[1]
	d, reste := g.repos[nom], ""
	if len(parts) == 3 {
		reste = parts[2]
	}
	suite := func(p string) (string, bool) { return strings.CutPrefix(reste, p) }
	if reste == "" {
		rep(w, 200, g.vue(nom, d))
	} else if _, ok := suite("git/ref/heads/main"); ok {
		if d.head == "" {
			rep(w, 409, obj{"message": "Git Repository is empty."})
			return
		}
		rep(w, 200, obj{"object": obj{"sha": d.head}})
	} else if id, ok := suite("git/commits/"); ok {
		d.trees["t"+id] = d.commits[id].files
		rep(w, 200, obj{"tree": obj{"sha": "t" + id}})
	} else if id, ok := suite("git/trees/"); ok {
		tree := []any{}
		for p, sha := range d.trees[id] {
			tree = append(tree, obj{"path": p, "mode": "100644", "type": "blob", "sha": sha, "size": len(d.blobs[sha])})
		}
		rep(w, 200, obj{"tree": tree})
	} else if id, ok := suite("git/blobs/"); ok {
		rep(w, 200, obj{"content": base64.StdEncoding.EncodeToString(d.blobs[id]), "encoding": "base64"})
	} else if reste == "git/blobs" {
		data, _ := base64.StdEncoding.DecodeString(str("content"))
		sha := github.BlobSHA(data)
		d.blobs[sha] = data
		rep(w, 201, obj{"sha": sha})
	} else if reste == "git/trees" {
		files := map[string]string{}
		for k, v := range d.trees[str("base_tree")] {
			files[k] = v
		}
		var entries []struct {
			Path string
			SHA  *string
		}
		_ = json.Unmarshal(in["tree"], &entries)
		for _, e := range entries {
			if e.SHA == nil {
				delete(files, e.Path)
			} else {
				files[e.Path] = *e.SHA
			}
		}
		id := g.id("a0")
		d.trees[id] = files
		rep(w, 201, obj{"sha": id})
	} else if reste == "git/commits" {
		var parents []string
		_ = json.Unmarshal(in["parents"], &parents)
		id := g.id("c0")
		d.commits[id] = commit{parents[0], str("message"), d.trees[str("tree")]}
		rep(w, 201, obj{"sha": id})
	} else if reste == "git/refs/heads/main" {
		id := str("sha")
		if d.commits[id].parent != d.head {
			rep(w, 422, obj{"message": "Update is not a fast forward"})
			return
		}
		d.head = id
		rep(w, 200, obj{})
	} else if p, ok := suite("contents/"); ok && d.head == "" {
		data, _ := base64.StdEncoding.DecodeString(str("content"))
		g.premier(d, p, data)
		rep(w, 201, obj{})
	} else {
		rep(w, 404, obj{"message": "Not Found"})
	}
}

func (g *GitHub) premier(d *depot, path string, data []byte) {
	sha := github.BlobSHA(data)
	d.blobs[sha] = data
	id := g.id("c0")
	d.commits[id] = commit{"", "Premier commit", map[string]string{path: sha}}
	d.head = id
}
