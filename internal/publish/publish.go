// Package publish enregistre les modifications d'un client dans le dépôt Git de son site :
// une branche client/AAAA-MM-JJ-HHMM, un commit par page, puis fusion sur main
// si (et seulement si) les garde-fous passent.
package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const (
	mainBranch   = "main"
	branchLayout = "2006-01-02-1504"
	maxSuffix    = 99
	dirMode      = 0o755
	fileMode     = 0o644
	// gitWaitDelay : après la limite de temps, git est tué ; ses sous-processus (git-remote-https)
	// qui gardent la sortie ouverte sont abandonnés au bout de ce délai au lieu de tout bloquer.
	gitWaitDelay = time.Second
)

var (
	// ErrNothingToPublish : les fichiers reçus sont identiques à ceux de main.
	ErrNothingToPublish = errors.New("aucune modification à publier")
	// ErrInvalidPath : chemin absolu, remontant (..) ou visant .git.
	ErrInvalidPath = errors.New("chemin invalide")
	// ErrDirtyRepo : le clone de travail a des changements non commités.
	ErrDirtyRepo = errors.New("le dépôt de travail n'est pas propre")
)

// GuardrailError : un garde-fou a refusé la publication. La branche est conservée pour examen.
type GuardrailError struct {
	Branch  string
	Reasons []string
}

func (e *GuardrailError) Error() string {
	return fmt.Sprintf("publication refusée (branche %s) : %s", e.Branch, strings.Join(e.Reasons, " ; "))
}

// File est une écriture (Data) ou une suppression (Delete) demandée par une page.
type File struct {
	Path   string
	Data   []byte
	Delete bool
}

// Page regroupe les fichiers d'une page : un commit par page.
type Page struct {
	ID    string
	Files []File
}

// Result décrit le résultat d'une publication réussie.
type Result struct {
	Branch string
	Merged bool
}

// Validate vérifie le contenu d'un fichier de content/** avant fusion.
type Validate func(path string, data []byte) error

// Publisher travaille dans un clone du dépôt du site (Dir), jamais dans le dossier servi.
type Publisher struct {
	Dir    string
	Remote string // vide : pas de push (tests, mode local)
	Token  string // jeton GitHub, lu depuis l'environnement par l'appelant ; jamais journalisé
	Name   string // identité des commits
	Email  string
	// Author (email du compte) est inscrit dans chaque commit pour le journal ; vide = non précisé.
	Author string
	Now    func() time.Time
	// Validate s'ajoute au contrôle JSON minimal ; nil = JSON bien formé seulement.
	Validate Validate
}

// Publish applique les pages sur une branche, vérifie les garde-fous, puis fusionne sur main.
func (p *Publisher) Publish(ctx context.Context, pages []Page) (Result, error) {
	if err := checkInput(pages); err != nil {
		return Result{}, err
	}
	if out, err := p.git(ctx, "status", "--porcelain"); err != nil {
		return Result{}, err
	} else if strings.TrimSpace(out) != "" {
		return Result{}, ErrDirtyRepo
	}
	if err := p.syncMain(ctx); err != nil {
		return Result{}, err
	}
	branch, err := p.newBranch(ctx)
	if err != nil {
		return Result{}, err
	}
	committed, err := p.commitPages(ctx, pages)
	if err != nil {
		p.abandon(ctx, branch)
		return Result{}, err
	}
	if committed == 0 {
		p.abandon(ctx, branch)
		return Result{}, ErrNothingToPublish
	}
	if reasons := p.guardrails(ctx, branch); len(reasons) > 0 {
		return Result{Branch: branch}, p.reject(ctx, branch, reasons)
	}
	if err := p.merge(ctx, branch); err != nil {
		return Result{Branch: branch}, err
	}
	return Result{Branch: branch, Merged: true}, nil
}

// checkInput refuse tôt tout chemin qui sortirait du dépôt : rien n'est écrit.
func checkInput(pages []Page) error {
	if len(pages) == 0 {
		return ErrNothingToPublish
	}
	for _, pg := range pages {
		for _, f := range pg.Files {
			if err := safeRelative(f.Path); err != nil {
				return fmt.Errorf("%w : %q", err, f.Path)
			}
		}
	}
	return nil
}

func safeRelative(p string) error {
	if p == "" || strings.ContainsAny(p, "\x00\\") || strings.HasPrefix(p, "/") {
		return ErrInvalidPath
	}
	for i, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" || (i == 0 && seg == ".git") {
			return ErrInvalidPath
		}
	}
	return nil
}

// syncMain aligne main sur le dépôt distant. Si main local a des commits que le distant n'a pas
// (push raté, ou main distant qui a avancé entre-temps), ils sont gardés sur rescue/main-<date>
// avant l'alignement : rien n'est perdu, et l'enregistrement suivant ne reste pas bloqué.
func (p *Publisher) syncMain(ctx context.Context) error {
	if _, err := p.git(ctx, "checkout", "-q", mainBranch); err != nil {
		return err
	}
	if p.Remote == "" {
		return nil
	}
	if _, err := p.git(ctx, "fetch", "-q", p.Remote, mainBranch); err != nil {
		return err
	}
	if _, err := p.git(ctx, "merge-base", "--is-ancestor", mainBranch, "FETCH_HEAD"); err == nil {
		_, err := p.git(ctx, "merge", "-q", "--ff-only", "FETCH_HEAD")
		return err
	}
	if _, err := p.git(ctx, "branch", "rescue/main-"+p.Now().Format(branchLayout), mainBranch); err != nil {
		return err
	}
	_, err := p.git(ctx, "reset", "-q", "--hard", "FETCH_HEAD")
	return err
}

// newBranch crée client/AAAA-MM-JJ-HHMM (suffixe -2, -3… si la minute est déjà prise).
func (p *Publisher) newBranch(ctx context.Context) (string, error) {
	base := "client/" + p.Now().Format(branchLayout)
	name := base
	for n := 2; n <= maxSuffix+1; n++ {
		if _, err := p.git(ctx, "rev-parse", "-q", "--verify", "refs/heads/"+name); err != nil {
			_, err := p.git(ctx, "checkout", "-q", "-b", name, mainBranch)
			return name, err
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return "", errors.New("trop de branches pour cette minute")
}

// commitPages écrit chaque page puis la commite ; renvoie le nombre de commits créés.
func (p *Publisher) commitPages(ctx context.Context, pages []Page) (int, error) {
	count := 0
	for _, pg := range pages {
		for _, f := range pg.Files {
			if err := p.apply(f); err != nil {
				return count, err
			}
		}
		if _, err := p.git(ctx, "add", "-A"); err != nil {
			return count, err
		}
		if _, err := p.git(ctx, "diff", "--cached", "--quiet"); err == nil {
			continue // page inchangée
		}
		if _, err := p.git(ctx, "commit", "-q", "-m", commitMessage(pg.ID, p.Author)); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// commitMessage : l'objet est lu par le journal (package history), ne pas changer le préfixe sans le mettre à jour.
func commitMessage(pageID, author string) string {
	msg := "contenu: page " + sanitizeLine(pageID)
	if author != "" {
		msg += "\n\nPar: " + sanitizeLine(author)
	}
	return msg
}

func sanitizeLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' {
			return -1
		}
		return r
	}, s)
}

// apply écrit ou supprime un fichier, sans jamais sortir du dépôt (liens symboliques compris).
func (p *Publisher) apply(f File) error {
	full := filepath.Join(p.Dir, filepath.FromSlash(f.Path))
	if err := p.insideRepo(filepath.Dir(full)); err != nil {
		return fmt.Errorf("%w : %q", ErrInvalidPath, f.Path)
	}
	if info, err := os.Lstat(full); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w : lien symbolique %q", ErrInvalidPath, f.Path)
	}
	if f.Delete {
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(full), dirMode); err != nil {
		return err
	}
	if err := p.insideRepo(filepath.Dir(full)); err != nil {
		return fmt.Errorf("%w : %q", ErrInvalidPath, f.Path)
	}
	return os.WriteFile(full, f.Data, fileMode)
}

// insideRepo suit les liens symboliques du plus profond ancêtre existant.
func (p *Publisher) insideRepo(dir string) error {
	root, err := filepath.EvalSymlinks(p.Dir)
	if err != nil {
		return err
	}
	for probe := dir; ; probe = filepath.Dir(probe) {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if resolved != root && !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
				return ErrInvalidPath
			}
			return nil
		}
		if !os.IsNotExist(err) || filepath.Dir(probe) == probe {
			return ErrInvalidPath
		}
	}
}

// guardrails relit la vraie différence main..branche : chemins autorisés, aucune suppression, JSON valide.
func (p *Publisher) guardrails(ctx context.Context, branch string) []string {
	out, err := p.git(ctx, "diff", "-z", "--name-status", "--no-renames", mainBranch+"..."+branch)
	if err != nil {
		return []string{"différence illisible : " + err.Error()}
	}
	fields := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	var reasons []string
	for i := 0; i+1 < len(fields); i += 2 {
		status, path := fields[i], fields[i+1]
		if status != "A" && status != "M" {
			reasons = append(reasons, fmt.Sprintf("%s : opération %q non autorisée (aucune suppression)", path, status))
			continue
		}
		if err := store.CheckPath(path); err != nil {
			reasons = append(reasons, fmt.Sprintf("%s : chemin hors content/ et uploads/", path))
			continue
		}
		if reason := p.checkContent(path); reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

func (p *Publisher) checkContent(path string) string {
	if !strings.HasPrefix(path, "content/") || !strings.HasSuffix(path, ".json") {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(p.Dir, filepath.FromSlash(path)))
	if err != nil {
		return fmt.Sprintf("%s : lecture impossible (%v)", path, err)
	}
	if !json.Valid(data) {
		return path + " : JSON invalide"
	}
	if p.Validate != nil {
		if err := p.Validate(path, data); err != nil {
			return fmt.Sprintf("%s : %v", path, err)
		}
	}
	return ""
}

// reject garde la branche (poussée si un dépôt distant existe) et remet main en place.
func (p *Publisher) reject(ctx context.Context, branch string, reasons []string) error {
	ge := &GuardrailError{Branch: branch, Reasons: reasons}
	if _, err := p.git(ctx, "checkout", "-q", mainBranch); err != nil {
		return errors.Join(ge, err)
	}
	if p.Remote != "" {
		if _, err := p.git(ctx, "push", "-q", p.Remote, branch); err != nil {
			return errors.Join(ge, fmt.Errorf("push de la branche : %w", err))
		}
	}
	return ge
}

// abandon supprime une branche vide ou en erreur d'écriture et revient sur main.
func (p *Publisher) abandon(ctx context.Context, branch string) {
	_, _ = p.git(ctx, "reset", "-q", "--hard")
	_, _ = p.git(ctx, "clean", "-qfd")
	_, _ = p.git(ctx, "checkout", "-q", mainBranch)
	_, _ = p.git(ctx, "branch", "-q", "-D", branch)
}

// merge fusionne en avance rapide (la branche part de main) puis pousse main et la branche.
// Si le push de main échoue, main local revient où il était : un commit jamais publié ne reste pas
// sur main. La branche, elle, est gardée (et poussée si possible) pour examen.
func (p *Publisher) merge(ctx context.Context, branch string) error {
	if _, err := p.git(ctx, "checkout", "-q", mainBranch); err != nil {
		return err
	}
	out, err := p.git(ctx, "rev-parse", mainBranch)
	if err != nil {
		return err
	}
	before := strings.TrimSpace(out)
	if _, err := p.git(ctx, "merge", "-q", "--ff-only", branch); err != nil {
		return err
	}
	if p.Remote == "" {
		return nil
	}
	_, pushErr := p.git(ctx, "push", "-q", p.Remote, mainBranch, branch)
	if pushErr == nil {
		return nil
	}
	_, resetErr := p.git(ctx, "reset", "-q", "--hard", before)
	_, _ = p.git(ctx, "push", "-q", p.Remote, branch)
	return errors.Join(pushErr, resetErr)
}

// git lance git dans le clone. Le jeton passe par l'environnement (pas par les arguments visibles dans ps).
func (p *Publisher) git(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-c", "user.name=" + p.Name, "-c", "user.email=" + p.Email}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = p.Dir
	cmd.WaitDelay = gitWaitDelay
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if p.Token != "" {
		cmd.Env = append(cmd.Env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.extraHeader",
			"GIT_CONFIG_VALUE_0=Authorization: Basic "+basicAuth("x-access-token", p.Token),
		)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s : %w : %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
