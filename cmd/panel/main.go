// Commande panel : sert le panel CMS (squelette : chargement de la config et /healthz).
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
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
	var apiOpts []api.Option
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
	log.Fatal(srv.ListenAndServe())
}
