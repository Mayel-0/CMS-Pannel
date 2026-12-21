package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

func TestRunRenderLanceLaCommandeSansEnvironnement(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "env.txt")
	t.Setenv("CMS_GIT_TOKEN", "secret")
	site := config.Site{ID: "s", Dir: dir, Render: []string{"/bin/sh", "-c", `env > "$0"`, out}}
	if err := runRender(context.Background(), site); err != nil {
		t.Fatalf("runRender : %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("commande non lancée")
	}
	if strings.Contains(string(got), "CMS_GIT_TOKEN") {
		t.Fatalf("le jeton du panel a fuité vers le script : %s", got)
	}
}

func TestRunRenderSignaleUnEchec(t *testing.T) {
	site := config.Site{ID: "s", Dir: t.TempDir(), Render: []string{"/bin/sh", "-c", "exit 3"}}
	if err := runRender(context.Background(), site); err == nil {
		t.Fatal("échec attendu")
	}
}
