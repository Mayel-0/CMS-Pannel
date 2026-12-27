package accounts

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSauvegardeEtEffacementReel(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	src, dst := filepath.Join(dir, "a.db"), filepath.Join(dir, "copie.db")
	s, err := Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, e := range []string{"reste@test.fr", "efface-moi@test.fr"} {
		if _, err := s.CreateAccount(ctx, e, "site"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(ctx, "efface-moi@test.fr"); err != nil {
		t.Fatal(err)
	}
	n, err := Backup(ctx, src, dst) // base ouverte par ailleurs
	if err != nil || n != 1 {
		t.Fatalf("%d comptes, %v", n, err)
	}
	if i, _ := os.Stat(dst); i.Mode().Perm() != 0o600 {
		t.Errorf("droits %v", i.Mode())
	}
	if _, err := Backup(ctx, src, dst); err == nil {
		t.Error("une copie existante ne doit pas être écrasée")
	}
	raw, _ := os.ReadFile(src)
	if bytes.Contains(raw, []byte("efface-moi")) {
		t.Error("un compte supprimé reste lisible dans le fichier de la base")
	}
}

func TestDefisBornes(t *testing.T) {
	c := newChallenges(time.Now)
	for range maxChallenges + 500 {
		if _, err := c.issue("a@b.fr"); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.items) > maxChallenges {
		t.Errorf("%d défis en mémoire", len(c.items))
	}
}
