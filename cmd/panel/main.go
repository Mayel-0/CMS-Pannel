// Commande panel : sert le panel CMS (connexion, API, interface embarquée, /healthz).
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "account" {
		if err := runAccount(os.Args[2:], os.Stdout); err != nil {
			log.Fatalf("compte : %v", err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "local" {
		if err := runLocal(os.Args[2:]); err != nil {
			log.Fatalf("version locale : %v", err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "sauvegarde" {
		if err := runSauvegarde(os.Args[2:], os.Stdout); err != nil {
			log.Fatalf("sauvegarde : %v", err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "gardien" {
		if err := runGardien(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			log.Fatalf("gardien : %v", err)
		}
		return
	}
	configPath := flag.String("config", "sites.yaml", "chemin du fichier sites.yaml")
	addr := flag.String("addr", "127.0.0.1:8080", "adresse d'écoute (derrière Nginx)")
	dbPath := flag.String("db", "accounts.db", "chemin de la base SQLite des comptes")
	dataDir := flag.String("data", "", "dossier des sites créés depuis le panel (par défaut : à côté de la base)")
	flag.Parse()

	reg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("configuration : %v", err)
	}
	if *dataDir == "" {
		*dataDir = filepath.Dir(*dbPath)
	}
	app, err := newApp(appConfig{
		reg: reg, db: *dbPath, data: *dataDir, mailer: smtpFromEnv(),
		url: os.Getenv("CMS_URL"), signup: os.Getenv("CMS_SIGNUP") == "1", githubID: os.Getenv("CMS_GITHUB_CLIENT_ID"),
		gardien: os.Getenv("CMS_GARDIEN"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer app.close()
	log.Printf("panel à l'écoute sur %s (%d site(s) suivis, inscriptions %s)", *addr, len(reg.Sites()), ouvertes(app.studio.Inscription))
	if err := serve(newServer(*addr, app.handler)); err != nil {
		log.Fatalf("serveur : %v", err)
	}
}

func ouvertes(ok bool) string {
	if ok {
		return "ouvertes"
	}
	return "fermées"
}

func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
}

// shutdownGrace laisse finir un enregistrement en cours (publication bornée à publishTimeout).
const shutdownGrace = publishTimeout + 5*time.Second

// serve écoute jusqu'à SIGTERM/SIGINT (systemctl restart, Ctrl+C), puis attend la fin des requêtes
// en cours : une mise en ligne ne coupe plus un enregistrement au milieu des commandes git.
func serve(srv *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Print("arrêt demandé : fin des requêtes en cours")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Print("panel arrêté")
	return nil
}
