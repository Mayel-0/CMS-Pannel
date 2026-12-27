package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

// « panel local » : le même panel, sur un PC, sans serveur ni email. Tout est rangé dans un dossier choisi ;
// rien n'est relié au panel en ligne. Connexion identique (clé + code), le code s'affiche dans le terminal.

const localCSP = "default-src 'self'; img-src 'self' data: blob:; frame-src http: https:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// consoleMailer écrit les codes dans le terminal, à la place d'un email.
type consoleMailer struct{ out io.Writer }

func (m consoleMailer) Send(to, subject, body string) error {
	line := strings.Repeat("─", 64)
	_, err := fmt.Fprintf(m.out, "\n%s\n%s, pour %s\n\n%s%s\n\n", line, subject, to, body, line)
	return err
}

func runLocal(args []string) error {
	fs := flag.NewFlagSet("local", flag.ContinueOnError)
	data := fs.String("donnees", "donnees-cms", "dossier où ranger les comptes, les sites et leurs versions")
	port := fs.Int("port", 8080, "port d'écoute sur cette machine")
	configPath := fs.String("config", "", "sites.yaml, pour ouvrir aussi des sites existants (optionnel)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir, err := filepath.Abs(*data)
	if err != nil {
		return err
	}
	reg := config.Empty()
	if *configPath != "" {
		if reg, err = config.Load(*configPath); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var mailer auth.Mailer = consoleMailer{os.Stdout}
	url := "http://localhost:" + strconv.Itoa(*port)
	a, err := newApp(appConfig{reg: reg, db: filepath.Join(dir, "accounts.db"), data: dir, mailer: mailer,
		url: url, signup: true, local: true, githubID: os.Getenv("CMS_GITHUB_CLIENT_ID")})
	if err != nil {
		return err
	}
	defer a.close()
	fmt.Printf(`
  Établi, version locale

  1. Ouvrez %s
  2. Cliquez sur « Créer un compte » : le code d'activation s'affiche ici, dans ce terminal.
  3. À chaque connexion : votre fichier de clé, puis le code à 6 chiffres affiché ici.

  Vos sites sont rangés dans : %s
  Pour arrêter : Ctrl+C

`, url, dir)
	// Boucle locale seulement : personne d'autre sur le réseau ne peut ouvrir ce panel.
	return serve(newServer(net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)), localOnly(a.handler)))
}

// localOnly refuse un nom d'hôte étranger (« DNS rebinding » : un site web qui se ferait passer pour localhost)
// et pose les en-têtes que Nginx ajoute en ligne.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "localhost" && host != "127.0.0.1" {
			http.Error(w, "Ce panel ne répond que sur localhost.", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", localCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
