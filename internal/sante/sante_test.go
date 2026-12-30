package sante

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/gardien"
)

func TestAdressesInternesRefusees(t *testing.T) {
	for a, ok := range map[string]bool{"127.0.0.1": false, "10.0.0.5": false, "172.17.0.2": false, "192.168.1.1": false, "169.254.169.254": false, "100.64.1.1": false, "0.0.0.0": false,
		"::1": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "224.0.0.1": false, "104.16.1.1": true, "2606:4700::1": true} {
		if publique(netip.MustParseAddr(a)) != ok {
			t.Errorf("%s", a)
		}
	}
	touche := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { touche = true }))
	defer srv.Close()
	c := clientPublic()
	if res, err := c.Get(srv.URL); err == nil {
		res.Body.Close()
		t.Error("le serveur local a été joint")
	}
	if touche || c.CheckRedirect(httptest.NewRequest("GET", "http://exemple.fr/", nil), nil) == nil {
		t.Error("redirection vers http acceptée")
	}
}

// Un site qui tombe : rien au premier échec, un email au suivant, un seul, puis un quand il revient.
func TestAlertes(t *testing.T) {
	st, err := accounts.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var bas atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if bas.Load() {
			w.WriteHeader(502)
		}
	}))
	defer srv.Close()
	var emails []string
	actif, now := true, time.Now()
	conf := Config{Comptes: st, Sites: func(context.Context) []Site { return []Site{{Nom: "Démo", URL: srv.URL}} }, client: srv.Client(),
		Envoyer: func(s, _ string) error { emails = append(emails, s); return nil }, Alertes: func(context.Context) bool { return actif }}
	s := New(conf)
	s.now = func() time.Time { return now }
	tour := func() { s.voirSites(t.Context()); s.prevenir(t.Context()); now = now.Add(5 * time.Minute) }
	tour()
	bas.Store(true)
	tour()
	if len(emails) != 0 {
		t.Fatalf("alerte trop tôt : %v", emails)
	}
	for range 10 {
		tour()
	}
	if len(emails) != 1 || !strings.Contains(emails[0], "« Démo » est en panne") {
		t.Fatalf("%v", emails)
	}
	s = New(conf) // redémarrage du panel : le même problème n'est ni renvoyé, ni annoncé « réglé »
	s.now = func() time.Time { return now }
	s.demarre = now
	for range 5 {
		tour()
	}
	if len(emails) != 1 {
		t.Errorf("renvoyé après un redémarrage : %v", emails)
	}
	now = now.Add(25 * time.Hour)
	tour()
	if len(emails) != 2 {
		t.Errorf("rappel du lendemain : %v", emails)
	}
	bas.Store(false)
	tour()
	tour()
	if len(emails) != 3 || !strings.HasPrefix(emails[2], "Réglé") {
		t.Errorf("fin du problème : %v", emails)
	}
	actif = false
	bas.Store(true)
	for range 5 {
		tour()
	}
	if len(emails) != 3 {
		t.Errorf("alertes coupées : %v", emails)
	}
	actif = true // alertes rallumées pendant une panne, avec un email qui ne part pas : il repart au passage suivant
	panne := true
	s.Envoyer = func(sujet, _ string) error {
		if panne {
			panne = false
			return context.DeadlineExceeded
		}
		emails = append(emails, sujet)
		return nil
	}
	for range 4 {
		tour()
	}
	if len(emails) != 4 {
		t.Errorf("après un email perdu : %v", emails)
	}
	// Une vérification abandonnée ne compte pas comme une panne.
	bas.Store(false)
	tour()
	tour()
	ctx, fin := context.WithCancel(t.Context())
	fin()
	s.voirSites(ctx)
	s.voirSites(ctx)
	if p := s.problemes(); len(p) != 0 {
		t.Errorf("fausse panne : %v", p)
	}
	e, err := s.Lire(t.Context())
	if err != nil || !e.Sites[0].OK || e.Sites[0].Mois <= 0 || e.Sites[0].Mois >= 100 || e.Relais != "absent" {
		t.Errorf("%+v %v", e, err)
	}
}

// Le gardien se tait un moment : les problèmes du serveur ne sont pas annoncés « réglés » pour autant.
func TestGardienMuet(t *testing.T) {
	st, err := accounts.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var emails []string
	now := time.Now()
	s := New(Config{Comptes: st, Gardien: "/nulle/part", Sites: func(context.Context) []Site { return nil }, Alertes: func(context.Context) bool { return true },
		Envoyer: func(s, _ string) error { emails = append(emails, s); return nil }})
	s.now = func() time.Time { return now }
	s.demarre = now.Add(-time.Hour)
	tour := func(muet bool, pris uint64) {
		hier := now.Add(-time.Hour)
		s.muet, s.serveur = muet, &gardien.Etat{Date: now, Disque: gardien.Jauge{Pris: pris, Total: 100}, Sauvegardes: gardien.Sauvegardes{Derniere: &hier}}
		s.prevenir(t.Context())
		now = now.Add(time.Minute)
	}
	tour(false, 95)
	tour(false, 95)
	for range 5 {
		tour(true, 95)
	}
	for range 3 {
		tour(false, 95)
	}
	want := []string{"À regarder : Le disque est plein à 95 %", "À regarder : Le gardien du serveur ne répond pas", "Réglé : Le gardien du serveur ne répond pas"}
	if strings.Join(emails, "|") != strings.Join(want, "|") {
		t.Errorf("%q", emails)
	}
	tour(false, 50)
	tour(false, 50)
	if len(emails) != 4 || emails[3] != "Réglé : Le disque est plein à 95 %" {
		t.Errorf("%q", emails)
	}
}
