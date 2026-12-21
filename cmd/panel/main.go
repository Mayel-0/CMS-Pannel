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
	"syscall"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
	"github.com/Mayel-0/CMS-Pannel/internal/ui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "account" {
		if err := runAccount(os.Args[2:], os.Stdout); err != nil {
			log.Fatalf("compte : %v", err)
		}
		return
	}
	configPath := flag.String("config", "sites.yaml", "chemin du fichier sites.yaml")
	addr := flag.String("addr", "127.0.0.1:8080", "adresse d'écoute (derrière Nginx)")
	dbPath := flag.String("db", "accounts.db", "chemin de la base SQLite des comptes")
	flag.Parse()

	reg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("configuration : %v", err)
	}
	for _, s := range reg.Sites() {
		if _, err := store.NewLocal(s.Dir); err != nil {
			log.Fatalf("site %s : %v", s.ID, err)
		}
	}

	accts, err := accounts.Open(*dbPath)
	if err != nil {
		log.Fatalf("comptes : %v", err)
	}
	defer accts.Close()
	mailer := smtpFromEnv()
	svc, err := auth.NewService(mailer, nil)
	if err != nil {
		log.Fatalf("authentification : %v", err)
	}
	svc.SetValidator(func(id auth.Identity) bool {
		return accts.StillValid(context.Background(), id.Email, id.Generation)
	})
	if err := svc.SetStore(sessionStore{accts}); err != nil {
		log.Fatalf("sessions : %v", err)
	}
	login := auth.NewHandler(svc, keyAuth{accts})

	mux := http.NewServeMux()
	login.Routes(mux)
	auth.NewEnrolHandler(accts).Routes(mux)
	// Le site est déduit de la session du compte, jamais de la requête.
	resolve := func(r *http.Request) (store.ContentStore, bool) {
		sess, ok := auth.SessionFrom(r)
		if !ok {
			return nil, false
		}
		site, ok := reg.Lookup(sess.Identity.SiteID)
		if !ok {
			return nil, false
		}
		st, err := store.NewLocal(site.Dir)
		return st, err == nil
	}
	// Nom du client et adresse de contact : configuration du panel (sites.yaml), site déduit de la session.
	apiOpts := []api.Option{api.WithSiteInfo(func(r *http.Request) api.SiteInfo {
		info := api.SiteInfo{Contact: reg.Contact()}
		if sess, ok := auth.SessionFrom(r); ok {
			if site, ok := reg.Lookup(sess.Identity.SiteID); ok {
				info.Name = site.Name
			}
		}
		return info
	})}
	apiOpts = append(apiOpts, renderOption(reg))
	if pub := publishingFromEnv(reg, mailer); pub.enabled() {
		apiOpts = append(apiOpts, pub.option(), pub.historyOption())
	}
	mux.Handle("/api/", login.Protect(api.New(resolve, apiOpts...)))
	front, err := ui.Handler()
	if err != nil {
		log.Fatalf("interface : %v", err)
	}
	mux.Handle("/", front)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Printf("panel à l'écoute sur %s (%d site(s))", *addr, len(reg.Sites()))
	if err := serve(srv); err != nil {
		log.Fatalf("serveur : %v", err)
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
