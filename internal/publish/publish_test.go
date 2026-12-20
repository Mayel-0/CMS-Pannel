package publish

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepo crée un dépôt avec un commit initial sur main.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.email", "t@example.com")
	git(t, dir, "config", "user.name", "t")
	for p, c := range map[string]string{
		"content/accueil.json": `{"titre":"a"}`,
		"index.html":           "<html>",
	} {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func newPublisher(dir string) *Publisher {
	return &Publisher{
		Dir:  dir,
		Now:  func() time.Time { return time.Date(2026, 12, 3, 14, 5, 0, 0, time.UTC) },
		Name: "Panel CMS", Email: "cms@example.com",
	}
}

func TestPublishMergesOnMainWithOneCommitPerPage(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{
		{ID: "accueil", Files: []File{{Path: "content/accueil.json", Data: []byte(`{"titre":"b"}`)}}},
		{ID: "contact", Files: []File{{Path: "content/contact.json", Data: []byte(`{"tel":"1"}`)}}},
	}

	res, err := newPublisher(dir).Publish(context.Background(), pages)

	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if res.Branch != "client/2026-12-03-1405" || !res.Merged {
		t.Fatalf("résultat inattendu : %+v", res)
	}
	if got := git(t, dir, "rev-list", "--count", "main"); got != "3" {
		t.Fatalf("main a %s commits, attendu 3 (init + 2 pages)", got)
	}
	if got := git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Fatalf("branche courante %q", got)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "content/accueil.json"))
	if string(b) != `{"titre":"b"}` {
		t.Fatalf("contenu non fusionné : %s", b)
	}
}

func TestPublishRefusesDeletionAndKeepsBranch(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{{ID: "accueil", Files: []File{{Path: "content/accueil.json", Delete: true}}}}

	res, err := newPublisher(dir).Publish(context.Background(), pages)

	var ge *GuardrailError
	if !errors.As(err, &ge) {
		t.Fatalf("attendu GuardrailError, reçu %v", err)
	}
	if res.Merged || ge.Branch != "client/2026-12-03-1405" {
		t.Fatalf("résultat inattendu : %+v / %+v", res, ge)
	}
	assertNotMerged(t, dir, ge.Branch)
}

func TestPublishRefusesForbiddenPath(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{{ID: "x", Files: []File{{Path: "index.html", Data: []byte("<script>")}}}}

	_, err := newPublisher(dir).Publish(context.Background(), pages)

	var ge *GuardrailError
	if !errors.As(err, &ge) {
		t.Fatalf("attendu GuardrailError, reçu %v", err)
	}
	assertNotMerged(t, dir, ge.Branch)
	b, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if string(b) != "<html>" {
		t.Fatalf("index.html modifié sur main : %s", b)
	}
}

func TestPublishRefusesInvalidJSON(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{{ID: "accueil", Files: []File{{Path: "content/accueil.json", Data: []byte("{pas du json")}}}}

	_, err := newPublisher(dir).Publish(context.Background(), pages)

	var ge *GuardrailError
	if !errors.As(err, &ge) {
		t.Fatalf("attendu GuardrailError, reçu %v", err)
	}
	assertNotMerged(t, dir, ge.Branch)
}

func TestPublishRefusesEscapingPathWithoutWriting(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{{ID: "x", Files: []File{{Path: "../evil.json", Data: []byte("{}")}}}}

	_, err := newPublisher(dir).Publish(context.Background(), pages)

	if err == nil {
		t.Fatal("chemin hors dépôt accepté")
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "evil.json")); statErr == nil {
		t.Fatal("fichier écrit hors du dépôt")
	}
}

func TestPublishNothingToChange(t *testing.T) {
	dir := newRepo(t)
	pages := []Page{{ID: "accueil", Files: []File{{Path: "content/accueil.json", Data: []byte(`{"titre":"a"}`)}}}}

	_, err := newPublisher(dir).Publish(context.Background(), pages)

	if !errors.Is(err, ErrNothingToPublish) {
		t.Fatalf("attendu ErrNothingToPublish, reçu %v", err)
	}
}

func TestPublishPushesMainAndBranchToRemote(t *testing.T) {
	dir := newRepo(t)
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	git(t, dir, "remote", "add", "origin", remote)
	git(t, dir, "push", "-q", "origin", "main")
	p := newPublisher(dir)
	p.Remote = "origin"

	_, err := p.Publish(context.Background(), []Page{{ID: "a", Files: []File{{Path: "content/a.json", Data: []byte("{}")}}}})

	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if local, remoteHead := git(t, dir, "rev-parse", "main"), git(t, remote, "rev-parse", "main"); local != remoteHead {
		t.Fatalf("main distant %s ≠ local %s", remoteHead, local)
	}
	git(t, remote, "rev-parse", "--verify", "client/2026-12-03-1405")
}

func TestPublishRefusedBranchIsPushedForReview(t *testing.T) {
	dir := newRepo(t)
	remote := t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	git(t, dir, "remote", "add", "origin", remote)
	git(t, dir, "push", "-q", "origin", "main")
	p := newPublisher(dir)
	p.Remote = "origin"

	_, err := p.Publish(context.Background(), []Page{{ID: "a", Files: []File{{Path: "index.html", Data: []byte("x")}}}})

	var ge *GuardrailError
	if !errors.As(err, &ge) {
		t.Fatalf("attendu GuardrailError, reçu %v", err)
	}
	git(t, remote, "rev-parse", "--verify", ge.Branch)
	if git(t, remote, "rev-parse", "main") != git(t, dir, "rev-parse", "main") {
		t.Fatal("main distant a bougé malgré le refus")
	}
}

func TestPublishSameMinuteGetsDistinctBranch(t *testing.T) {
	dir := newRepo(t)
	p := newPublisher(dir)
	one := []Page{{ID: "a", Files: []File{{Path: "content/a.json", Data: []byte("{}")}}}}
	two := []Page{{ID: "b", Files: []File{{Path: "content/b.json", Data: []byte("{}")}}}}

	r1, err1 := p.Publish(context.Background(), one)
	r2, err2 := p.Publish(context.Background(), two)

	if err1 != nil || err2 != nil {
		t.Fatalf("erreurs : %v / %v", err1, err2)
	}
	if r1.Branch == r2.Branch {
		t.Fatalf("même branche %q", r1.Branch)
	}
}

func assertNotMerged(t *testing.T, dir, branch string) {
	t.Helper()
	git(t, dir, "rev-parse", "--verify", branch) // la branche existe encore
	if out := git(t, dir, "branch", "--merged", "main", "--list", branch); out != "" {
		// la branche pointe sur un commit déjà dans main : fusionnée
		t.Fatalf("branche %s fusionnée dans main", branch)
	}
	if got := git(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Fatalf("branche courante %q, attendu main", got)
	}
}

func TestPublishRecordsAuthorInCommitBody(t *testing.T) {
	dir := newRepo(t)
	pub := newPublisher(dir)
	pub.Author = "client@site.fr\nInjection: x"

	if _, err := pub.Publish(context.Background(), []Page{{ID: "accueil", Files: []File{{Path: "content/accueil.json", Data: []byte(`{"titre":"b"}`)}}}}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	msg := git(t, dir, "log", "-1", "--format=%B", "main")
	if !strings.Contains(msg, "contenu: page accueil") || !strings.Contains(msg, "Par: client@site.frInjection: x") || strings.Contains(msg, "\nInjection") {
		t.Fatalf("message inattendu : %q", msg)
	}
}

// newRemotePair : dépôt de travail + dépôt distant nu, main déjà poussé.
func newRemotePair(t *testing.T) (dir, remote string) {
	t.Helper()
	dir = newRepo(t)
	remote = t.TempDir()
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	git(t, dir, "remote", "add", "origin", remote)
	git(t, dir, "push", "-q", "origin", "main")
	return dir, remote
}

// advanceRemote simule un développeur qui pousse sur main depuis un autre clone.
func advanceRemote(t *testing.T, remote, file string) {
	t.Helper()
	other := t.TempDir()
	git(t, other, "clone", "-q", remote, ".")
	git(t, other, "config", "user.email", "d@example.com")
	git(t, other, "config", "user.name", "dev")
	if err := os.WriteFile(filepath.Join(other, file), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, other, "add", "-A")
	git(t, other, "commit", "-q", "-m", "dev")
	git(t, other, "push", "-q", "origin", "main")
}

func TestPublishFollowsRemoteMainWhenItAdvanced(t *testing.T) {
	dir, remote := newRemotePair(t)
	advanceRemote(t, remote, "README.md")
	p := newPublisher(dir)
	p.Remote = "origin"

	_, err := p.Publish(context.Background(), []Page{{ID: "a", Files: []File{{Path: "content/a.json", Data: []byte("{}")}}}})

	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if git(t, remote, "rev-parse", "main") != git(t, dir, "rev-parse", "main") {
		t.Fatal("main distant ≠ main local")
	}
	if git(t, remote, "show", "main:README.md") != "x" {
		t.Fatal("le commit du développeur a disparu de main")
	}
}

func TestPublishKeepsDivergedLocalMainOnRescueBranch(t *testing.T) {
	dir, remote := newRemotePair(t)
	// Cas réel : un push raté a laissé un commit client sur main local, puis main distant a avancé.
	if err := os.WriteFile(filepath.Join(dir, "content", "old.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "contenu: page old")
	stuck := git(t, dir, "rev-parse", "main")
	advanceRemote(t, remote, "README.md")
	p := newPublisher(dir)
	p.Remote = "origin"

	_, err := p.Publish(context.Background(), []Page{{ID: "a", Files: []File{{Path: "content/a.json", Data: []byte("{}")}}}})

	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if git(t, remote, "rev-parse", "main") != git(t, dir, "rev-parse", "main") {
		t.Fatal("main distant ≠ main local")
	}
	if git(t, dir, "rev-parse", "rescue/main-2026-12-03-1405") != stuck {
		t.Fatal("le commit resté sur main local n'est pas conservé sur la branche de secours")
	}
}

func TestPublishRollsBackLocalMainWhenPushIsRefused(t *testing.T) {
	dir, remote := newRemotePair(t)
	hook := filepath.Join(remote, "hooks", "update")
	script := "#!/bin/sh\n[ \"$1\" = refs/heads/main ] && exit 1\nexit 0\n"
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	before := git(t, dir, "rev-parse", "main")
	p := newPublisher(dir)
	p.Remote = "origin"

	res, err := p.Publish(context.Background(), []Page{{ID: "a", Files: []File{{Path: "content/a.json", Data: []byte("{}")}}}})

	if err == nil {
		t.Fatal("un push refusé doit renvoyer une erreur")
	}
	if git(t, dir, "rev-parse", "main") != before {
		t.Fatalf("main local garde un commit jamais poussé (err=%v)", err)
	}
	git(t, dir, "rev-parse", "--verify", res.Branch)
	git(t, remote, "rev-parse", "--verify", res.Branch)
}

// MAEL-450 : un git bloqué (push réseau qui ne répond pas, sous-processus qui garde la sortie ouverte)
// rend la main peu après la limite de temps, au lieu de bloquer l'enregistrement et le verrou du site.
func TestGitStopsSoonAfterDeadline(t *testing.T) {
	fake := t.TempDir()
	script := "#!/bin/sh\nsleep 6 &\nsleep 6\n"
	if err := os.WriteFile(filepath.Join(fake, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	p := &Publisher{Dir: t.TempDir()}
	start := time.Now()
	_, err := p.git(ctx, "push")
	if err == nil {
		t.Fatal("erreur attendue")
	}
	if d := time.Since(start); d > 4*time.Second {
		t.Fatalf("git a rendu la main après %v", d)
	}
}
