package history

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@e.fr"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v : %s", args, err, out)
	}
}

func commit(t *testing.T, dir, file, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(msg), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", msg)
}

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	return dir
}

func TestReadListsPanelCommitsNewestFirst(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "a", "initial")
	commit(t, dir, "b", "contenu: page accueil\n\nPar: client@site.fr")
	commit(t, dir, "c", "contenu: page carte")

	got, err := Read(context.Background(), dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Page != "carte" || got[1].Page != "accueil" || got[1].By != "client@site.fr" {
		t.Fatalf("journal inattendu : %+v", got)
	}
	if got[0].By != "" || got[0].Date.IsZero() {
		t.Fatalf("auteur ou date inattendus : %+v", got[0])
	}
}

func TestReadIgnoresBranchesOtherThanMain(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "a", "contenu: page accueil")
	git(t, dir, "checkout", "-q", "-b", "client/2026-12-03-1200")
	commit(t, dir, "b", "contenu: page refusee")
	git(t, dir, "checkout", "-q", "main")

	got, err := Read(context.Background(), dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Page != "accueil" {
		t.Fatalf("journal inattendu : %+v", got)
	}
}

func TestReadHonoursLimit(t *testing.T) {
	dir := repo(t)
	for _, f := range []string{"a", "b", "c"} {
		commit(t, dir, f, "contenu: page "+f)
	}
	got, err := Read(context.Background(), dir, 2)
	if err != nil || len(got) != 2 {
		t.Fatalf("limite non respectée : %+v, %v", got, err)
	}
}

func TestReadEmptyRepoGivesEmptyList(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "a", "initial")
	got, err := Read(context.Background(), dir, 0)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("attendu une liste vide : %+v, %v", got, err)
	}
}

func TestReadFailsOutsideARepo(t *testing.T) {
	if _, err := Read(context.Background(), t.TempDir(), 0); err == nil {
		t.Fatal("une erreur était attendue hors dépôt Git")
	}
}
