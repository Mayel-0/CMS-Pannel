package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sites.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadValid(t *testing.T) {
	dir := t.TempDir()
	reg, err := Load(write(t, "sites:\n  - id: krusty-pizza\n    dir: "+dir+"\n    domain: krusty.example\n"))
	if err != nil {
		t.Fatal(err)
	}
	s, ok := reg.Lookup("krusty-pizza")
	if !ok || s.Dir != dir || s.Domain != "krusty.example" {
		t.Fatalf("Lookup = %+v, %v", s, ok)
	}
	if _, ok := reg.Lookup("autre"); ok {
		t.Error("unknown site found")
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"empty":        "sites: []\n",
		"missing id":   "sites:\n  - dir: " + dir + "\n    domain: a.fr\n",
		"bad id":       "sites:\n  - id: ../x\n    dir: " + dir + "\n    domain: a.fr\n",
		"relative dir": "sites:\n  - id: a\n    dir: rel/path\n    domain: a.fr\n",
		"missing dir":  "sites:\n  - id: a\n    dir: " + dir + "/absent\n    domain: a.fr\n",
		"no domain":    "sites:\n  - id: a\n    dir: " + dir + "\n",
		"duplicate id": "sites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n  - id: a\n    dir: " + dir + "\n    domain: b.fr\n",
		"unknown key":  "sites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n    oops: 1\n",
		"bad contact":  "contact: Maël <m@a.fr>\nsites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n",
		"long name":    "sites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n    name: " + strings.Repeat("x", 81) + "\n",
		"control name": "sites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n    name: \"a\\tb\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, body)); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err == nil || !strings.Contains(err.Error(), "sites.yaml") && !strings.Contains(err.Error(), "nope.yaml") {
		t.Errorf("err = %v", err)
	}
}

func TestLoadNameAndContact(t *testing.T) {
	dir := t.TempDir()
	reg, err := Load(write(t, "contact: maël@example.fr\nsites:\n  - id: a\n    dir: "+dir+"\n    domain: a.fr\n    name: Croustill' Pizza\n"))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := reg.Lookup("a")
	if s.Name != "Croustill' Pizza" || reg.Contact() != "maël@example.fr" {
		t.Errorf("name = %q, contact = %q", s.Name, reg.Contact())
	}
}

func TestLoadRender(t *testing.T) {
	dir := t.TempDir()
	site := "sites:\n  - id: a\n    dir: " + dir + "\n    domain: a.fr\n"
	reg, err := Load(write(t, site+"    render: [/usr/bin/node, /var/www/a/prerendu.mjs, /var/www/a]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := reg.Lookup("a"); len(s.Render) != 3 || s.Render[0] != "/usr/bin/node" {
		t.Fatalf("Render = %v", s.Render)
	}
	for name, render := range map[string]string{
		"programme relatif": "    render: [node, prerendu.mjs]\n",
		"argument vide":     "    render: [/usr/bin/node, \"\"]\n",
	} {
		if _, err := Load(write(t, site+render)); err == nil || !strings.Contains(err.Error(), "render") {
			t.Errorf("%s : erreur attendue, obtenu %v", name, err)
		}
	}
}
