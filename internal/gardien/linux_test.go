//go:build linux

package gardien

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
)

func TestEnFrancais(t *testing.T) {
	for in, out := range map[string]string{"Up 3 days (healthy)": "depuis 3 jours (en forme)", "Up About an hour (unhealthy)": "depuis une heure (ne répond pas)", "Exited (137) 2 weeks ago": "arrêté il y a 2 semaines (code 137)", "Created": "Created"} {
		if got := enFrancais(in); got != out {
			t.Errorf("%q : %q", in, got)
		}
	}
}

func TestDemeler(t *testing.T) {
	if got := string(demeler([]byte("\x01\x00\x00\x00\x00\x00\x00\x03abc\x02\x00\x00\x00\x00\x00\x00\x02de"))); got != "abcde" {
		t.Errorf("%q", got)
	}
	for _, x := range []string{"", "texte brut\n", "\x01\x00\x00\x00\xff\xff\xff\xffabc", "\x01\x00"} {
		_ = demeler([]byte(x)) // jamais de panique
	}
}

func TestMasquer(t *testing.T) {
	for _, s := range []string{"password=abcd1234", `"token": "abcd1234"`, "Authorization: Bearer abcd1234", "postgres://u:abcd1234@h/db", "SMTP_PASSWORD=abcd1234", "mot de passe : abcd1234", "Cookie: a=1; b=abcd1234", "SECRET_KEY=abcd1234", "AWS_SECRET_ACCESS_KEY=abcd1234", "private_key=abcd1234", "pwd=abcd1234", "vu ghp_abcd1234abcd", "redis://u:x@abcd1234@h"} {
		if strings.Contains(Masquer(s), "abcd1234") {
			t.Errorf("visible : %s", Masquer(s))
		}
	}
	if s := "GET /api/moi 200 12ms"; Masquer(s) != s {
		t.Error("journal ordinaire abîmé")
	}
}

func TestMesurerCetteMachine(t *testing.T) {
	e := NouveauLinux().Mesurer(Config{Sauvegardes: t.TempDir()})
	if e.Memoire.Total == 0 || e.Disque.Total == 0 || e.Allume == 0 || e.Coeurs == 0 {
		t.Errorf("%+v", e)
	}
}

func TestApprobations(t *testing.T) {
	dir := t.TempDir()
	c := appareil.Cle{ID: "a", SPKI: []byte("cle")}
	e := appareil.Empreinte(c.SPKI)
	if Approuver(dir, c, "FAUX") == nil || Approuver(dir, c, e) != nil || Approuver(dir, c, e) != nil {
		t.Fatal("approbation")
	}
	if l, _ := lireCles(dir); len(l) != 1 {
		t.Errorf("%d clés", len(l))
	}
	if i, _ := os.Stat(filepath.Join(dir, fichierCles)); i.Mode().Perm() != 0o600 {
		t.Error("droits")
	}
	if Retirer(dir, e) != nil {
		t.Fatal("retrait")
	}
	if l, _ := lireCles(dir); len(l) != 0 {
		t.Error("clé encore là")
	}
}
