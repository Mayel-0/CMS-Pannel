// Commande panel : sert le panel CMS (squelette : chargement de la config et /healthz).
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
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

	mux := http.NewServeMux()
	// Provisoire : sans comptes ni sessions (tickets CMS 4 et 5), l'API refuse tout.
	mux.Handle("/api/", api.New(func(*http.Request) (store.ContentStore, bool) { return nil, false }))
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
