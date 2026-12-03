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
