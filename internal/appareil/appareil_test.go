package appareil_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"regexp"
	"testing"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
	"github.com/Mayel-0/CMS-Pannel/internal/appareil/faux"
)

var panel = appareil.Partie{ID: "edit.exemple.fr", Origine: "https://edit.exemple.fr"}

func enregistre(t *testing.T) (*faux.Appareil, appareil.Cle) {
	t.Helper()
	a := faux.Nouveau(panel)
	d, _ := appareil.Defi()
	c, err := appareil.Nouvelle(panel, d, a.Enregistrer(d))
	if err != nil {
		t.Fatal(err)
	}
	return a, c
}

func TestBonAppareil(t *testing.T) {
	a, c := enregistre(t)
	if !regexp.MustCompile(`^([A-Z2-7]{4}-){4}[A-Z2-7]{4}$`).MatchString(c.Empreinte) || c.Synchro {
		t.Errorf("%+v", c)
	}
	d, _ := appareil.Defi()
	if _, err := c.Verifier(panel, d, a.Signer(d)); err != nil {
		t.Fatal(err)
	}
	a.Compteur = 7
	n, err := c.Verifier(panel, d, a.Signer(d))
	if err != nil || n != 7 {
		t.Fatal(n, err)
	}
	if c.Compteur = n; c.Compteur != 7 {
		t.Fatal()
	}
	if _, err := c.Verifier(panel, d, a.Signer(d)); err == nil {
		t.Error("compteur qui n'avance pas : clé copiée, à refuser")
	}
}

// Tout ce qu'un voleur peut essayer sans avoir l'appareil en main.
func TestPreuvesRefusees(t *testing.T) {
	a, c := enregistre(t)
	d, _ := appareil.Defi()
	autre, _ := appareil.Defi()
	bonne := a.Signer(d)
	essai := func(nom string, defi string, p appareil.Preuve) {
		t.Helper()
		if _, err := c.Verifier(panel, defi, p); err == nil {
			t.Errorf("accepté : %s", nom)
		}
	}
	essai("rejouée sur un autre défi", autre, bonne)
	essai("défi vide", "", a.Signer(""))
	essai("autre appareil", d, faux.Nouveau(panel).Signer(d))
	vole := faux.Nouveau(panel)
	vole.ID = a.ID
	essai("autre clé, même identifiant", d, vole.Signer(d))
	for nom, change := range map[string]func(*faux.Appareil){
		"site qui imite le panel": func(x *faux.Appareil) { x.Origine = "https://edit.exemple.fr.pirate.test" },
		"autre domaine":           func(x *faux.Appareil) { x.Domaine = "pirate.test" },
		"http":                    func(x *faux.Appareil) { x.Origine = "http://edit.exemple.fr" },
		"cadre d'un autre site":   func(x *faux.Appareil) { x.Croise = true },
		"sans empreinte":          func(x *faux.Appareil) { x.Drapeaux = 0x01 },
		"sans présence":           func(x *faux.Appareil) { x.Drapeaux = 0x04 },
	} {
		x := *a
		change(&x)
		essai(nom, d, x.Signer(d))
		if _, err := appareil.Nouvelle(panel, d, x.Enregistrer(d)); err == nil {
			t.Errorf("enregistrement accepté : %s", nom)
		}
	}
	p := bonne
	p.Signature = ""
	essai("sans signature", d, p)
	p = bonne
	p.AuthData = a.Enregistrer(d).AuthData
	essai("données changées après signature", d, p)
	p = a.Enregistrer(d)
	p.Signature = bonne.Signature
	essai("réponse d'enregistrement", d, p)
	essai("vide", d, appareil.Preuve{})
}

func TestEnregistrementsRefuses(t *testing.T) {
	a := faux.Nouveau(panel)
	d, _ := appareil.Defi()
	refus := func(nom string, p appareil.Preuve) {
		t.Helper()
		if _, err := appareil.Nouvelle(panel, d, p); err == nil {
			t.Errorf("accepté : %s", nom)
		}
	}
	p := a.Enregistrer(d)
	p.ID = base64.RawURLEncoding.EncodeToString([]byte("autre"))
	refus("identifiant qui n'est pas celui signé", p)
	ed, _, _ := ed25519.GenerateKey(rand.Reader)
	spki, _ := x509.MarshalPKIXPublicKey(ed)
	p = a.Enregistrer(d)
	p.Cle = base64.RawURLEncoding.EncodeToString(spki)
	refus("clé Ed25519", p)
	r, _ := rsa.GenerateKey(rand.Reader, 2048)
	spki, _ = x509.MarshalPKIXPublicKey(&r.PublicKey)
	p.Cle = base64.RawURLEncoding.EncodeToString(spki)
	refus("clé RSA", p)
	refus("réponse de connexion", a.Signer(d))
}

func TestPartieDe(t *testing.T) {
	for u, ok := range map[string]bool{"https://edit.exemple.fr": true, "https://edit.exemple.fr/": true, "http://edit.exemple.fr": false, "": false, "https://10.0.0.1": false, "http://localhost:8123": true, "://": false} {
		if p, got := appareil.PartieDe(u); got != ok || (ok && (p.ID == "" || p.Origine == "")) {
			t.Errorf("%q : %+v %v", u, p, got)
		}
	}
}

func FuzzVerifier(f *testing.F) {
	a := faux.Nouveau(panel)
	d, _ := appareil.Defi()
	c, _ := appareil.Nouvelle(panel, d, a.Enregistrer(d))
	p := a.Signer(d)
	f.Add(p.ClientData, p.AuthData, "AAAA", p.ID)
	f.Fuzz(func(t *testing.T, client, auth, sig, id string) {
		if _, err := c.Verifier(panel, d, appareil.Preuve{ID: id, ClientData: client, AuthData: auth, Signature: sig}); err == nil {
			t.Fatal("signature inventée acceptée")
		}
		_, _ = appareil.Nouvelle(panel, d, appareil.Preuve{ID: id, ClientData: client, AuthData: auth, Cle: sig})
	})
}
