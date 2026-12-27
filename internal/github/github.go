// Package github parle à l'API REST de GitHub avec le jeton d'un compte du panel : lire un dépôt,
// y créer un commit. Pas de clone ni de programme git : la même chose marche sur un serveur ou sur un PC.
package github

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // format d'empreinte imposé par Git, pas un usage de sécurité
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// APIBase et LoginBase : adresses fixes, jamais reprises d'une requête (pas de SSRF).
	APIBase   = "https://api.github.com"
	LoginBase = "https://github.com"

	timeout     = 20 * time.Second
	maxResponse = 24 << 20
	apiVersion  = "2022-11-28"
)

var (
	// ErrToken : jeton refusé (faux, expiré ou révoqué).
	ErrToken = errors.New("jeton GitHub refusé")
	// ErrAccess : dépôt introuvable, ou droits du jeton insuffisants.
	ErrAccess = errors.New("dépôt GitHub introuvable ou accès refusé")
	// ErrEmpty : dépôt sans aucun commit sur cette branche.
	ErrEmpty = errors.New("dépôt GitHub vide")
	// ErrConflict : le dépôt a changé entre la lecture et l'écriture.
	ErrConflict = errors.New("le dépôt GitHub a changé entre-temps")

	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	namePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
)

// ValidRepo accepte « compte/depot ».
func ValidRepo(s string) bool {
	return repoPattern.MatchString(s) && !strings.HasSuffix(s, "/.") && !strings.HasSuffix(s, "/..")
}

// ValidName accepte un nom de dépôt à créer.
func ValidName(s string) bool { return namePattern.MatchString(s) }

// ValidBranch accepte un nom de branche courant.
func ValidBranch(s string) bool {
	return branchPattern.MatchString(s) && !strings.Contains(s, "..") && !strings.Contains(s, "//") && !strings.HasSuffix(s, "/")
}

// Client agit au nom d'un jeton. API vide = GitHub (remplacée par un faux serveur dans les tests).
type Client struct {
	API   string
	Token string
	HTTP  *http.Client
}

// Repo est un dépôt accessible avec le jeton.
type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Branch   string `json:"default_branch"`
	Perms    struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

// Item est un fichier d'un dépôt à un commit donné.
type Item struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string { return fmt.Sprintf("GitHub a répondu %d : %s", e.code, e.msg) }

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	base := c.API
	if base == "" {
		base = APIBase
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "cms-panel")
	return send(c.HTTP, req, out)
}

func send(hc *http.Client, req *http.Request, out any) error {
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub injoignable : %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return err
	}
	if len(raw) > maxResponse {
		return errors.New("réponse de GitHub trop volumineuse")
	}
	if res.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		if res.StatusCode == http.StatusUnauthorized {
			return ErrToken
		}
		return &statusError{res.StatusCode, e.Message}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func codeOf(err error) int {
	var se *statusError
	if errors.As(err, &se) {
		return se.code
	}
	return 0
}

func access(err error) error {
	if c := codeOf(err); c == http.StatusNotFound || c == http.StatusForbidden {
		return fmt.Errorf("%w (%v)", ErrAccess, err)
	}
	return err
}

// Login renvoie le nom du compte GitHub du jeton : sert à vérifier un jeton.
func (c *Client) Login(ctx context.Context) (string, error) {
	var u struct {
		Login string `json:"login"`
	}
	if err := c.do(ctx, "GET", "/user", nil, &u); err != nil {
		return "", err
	}
	if u.Login == "" {
		return "", ErrToken
	}
	return u.Login, nil
}

// Repos liste les dépôts où le jeton peut écrire, les plus récents d'abord (100 au plus).
func (c *Client) Repos(ctx context.Context) ([]Repo, error) {
	var all []Repo
	if err := c.do(ctx, "GET", "/user/repos?per_page=100&sort=pushed", nil, &all); err != nil {
		return nil, access(err)
	}
	out := []Repo{}
	for _, r := range all {
		if r.Perms.Push && ValidRepo(r.FullName) {
			out = append(out, r)
		}
	}
	return out, nil
}

// Repo lit un dépôt et vérifie que le jeton peut y écrire.
func (c *Client) Repo(ctx context.Context, name string) (Repo, error) {
	var r Repo
	if !ValidRepo(name) {
		return r, ErrAccess
	}
	if err := c.do(ctx, "GET", "/repos/"+name, nil, &r); err != nil {
		return r, access(err)
	}
	if !r.Perms.Push {
		return r, ErrAccess
	}
	return r, nil
}

// CreateRepo crée un dépôt privé avec un premier commit.
func (c *Client) CreateRepo(ctx context.Context, name, description string) (Repo, error) {
	var r Repo
	if !ValidName(name) {
		return r, ErrAccess
	}
	err := c.do(ctx, "POST", "/user/repos",
		map[string]any{"name": name, "description": description, "private": true, "auto_init": true}, &r)
	return r, access(err)
}

// Snapshot liste les fichiers de la branche et renvoie son dernier commit.
func (c *Client) Snapshot(ctx context.Context, repo, branch string) (head string, items []Item, err error) {
	head, tree, err := c.head(ctx, repo, branch)
	if err != nil {
		return "", nil, err
	}
	var t struct {
		Tree      []Item `json:"tree"`
		Truncated bool   `json:"truncated"`
	}
	if err := c.do(ctx, "GET", "/repos/"+repo+"/git/trees/"+tree+"?recursive=1", nil, &t); err != nil {
		return "", nil, access(err)
	}
	if t.Truncated {
		return "", nil, errors.New("dépôt trop grand pour être lu en une fois")
	}
	return head, t.Tree, nil
}

func (c *Client) head(ctx context.Context, repo, branch string) (commit, tree string, err error) {
	if !ValidRepo(repo) || !ValidBranch(branch) {
		return "", "", ErrAccess
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err = c.do(ctx, "GET", "/repos/"+repo+"/git/ref/heads/"+escapePath(branch), nil, &ref)
	switch codeOf(err) {
	case http.StatusNotFound, http.StatusConflict: // 409 : dépôt sans commit
		return "", "", ErrEmpty
	}
	if err != nil {
		return "", "", access(err)
	}
	var co struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.do(ctx, "GET", "/repos/"+repo+"/git/commits/"+ref.Object.SHA, nil, &co); err != nil {
		return "", "", access(err)
	}
	return ref.Object.SHA, co.Tree.SHA, nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// Blob lit un fichier par son empreinte.
func (c *Client) Blob(ctx context.Context, repo, sha string) ([]byte, error) {
	var b struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := c.do(ctx, "GET", "/repos/"+repo+"/git/blobs/"+url.PathEscape(sha), nil, &b); err != nil {
		return nil, access(err)
	}
	if b.Encoding != "base64" {
		return nil, fmt.Errorf("fichier GitHub illisible (%s)", b.Encoding)
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(b.Content, "\n", ""))
}

// Init pose un premier commit dans un dépôt vide (l'API Git refuse d'écrire sans aucun commit).
func (c *Client) Init(ctx context.Context, repo, branch, readme string) error {
	return access(c.do(ctx, "PUT", "/repos/"+repo+"/contents/README.md", map[string]any{
		"message": "Premier commit", "branch": branch,
		"content": base64.StdEncoding.EncodeToString([]byte(readme)),
	}, nil))
}

// Commit ajoute UN commit au-dessus de `parent`, avec les fichiers donnés (nil = supprimer). Les autres
// fichiers du dépôt ne bougent pas. Jamais de push forcé : si la branche a avancé, ErrConflict.
func (c *Client) Commit(ctx context.Context, repo, branch, parent, message string, files map[string][]byte) (string, error) {
	if !ValidRepo(repo) || !ValidBranch(branch) {
		return "", ErrAccess
	}
	var co struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := c.do(ctx, "GET", "/repos/"+repo+"/git/commits/"+parent, nil, &co); err != nil {
		return "", access(err)
	}
	type entry struct {
		Path string  `json:"path"`
		Mode string  `json:"mode"`
		Type string  `json:"type"`
		SHA  *string `json:"sha"` // null = suppression
	}
	var tree []entry
	for path, data := range files {
		e := entry{Path: path, Mode: "100644", Type: "blob"}
		if data != nil {
			var b sha
			if err := c.do(ctx, "POST", "/repos/"+repo+"/git/blobs", map[string]string{
				"content": base64.StdEncoding.EncodeToString(data), "encoding": "base64"}, &b); err != nil {
				return "", access(err)
			}
			e.SHA = &b.SHA
		}
		tree = append(tree, e)
	}
	var t, commit sha
	if err := c.do(ctx, "POST", "/repos/"+repo+"/git/trees", map[string]any{"base_tree": co.Tree.SHA, "tree": tree}, &t); err != nil {
		return "", access(err)
	}
	if err := c.do(ctx, "POST", "/repos/"+repo+"/git/commits",
		map[string]any{"message": message, "tree": t.SHA, "parents": []string{parent}}, &commit); err != nil {
		return "", access(err)
	}
	err := c.do(ctx, "PATCH", "/repos/"+repo+"/git/refs/heads/"+escapePath(branch), map[string]any{"sha": commit.SHA, "force": false}, nil)
	if code := codeOf(err); code == http.StatusUnprocessableEntity || code == http.StatusConflict {
		return "", ErrConflict
	}
	return commit.SHA, access(err)
}

type sha struct {
	SHA string `json:"sha"`
}

// BlobSHA calcule l'empreinte que Git donne à un fichier : compare sans rien télécharger.
func BlobSHA(data []byte) string {
	h := sha1.New() //nolint:gosec
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
