package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/coffre"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/github"
	"github.com/Mayel-0/CMS-Pannel/internal/history"
	"github.com/Mayel-0/CMS-Pannel/internal/sante"
	"github.com/Mayel-0/CMS-Pannel/internal/store"
	"github.com/Mayel-0/CMS-Pannel/internal/studio"
	"github.com/Mayel-0/CMS-Pannel/internal/ui"
)

// version : écrite par le Makefile (-ldflags -X main.version=…).
var version = "dev"

const coffreFile = "coffre.key" // clé qui chiffre les jetons GitHub : à sauvegarder à part de la base

type appConfig struct {
	reg       *config.Registry
	db, data  string
	mailer    auth.Mailer
	url       string
	signup    bool
	local     bool
	githubID  string
	githubAPI string // tests
	// verrouLocal : verrou d'appareil aussi en local (tests).
	verrouLocal bool
	now         func() time.Time // tests ; nil = horloge réelle
	sansVeille  bool             // tests : pas de surveillance en fond
	gardien     string           // prise du gardien du serveur (CMS_GARDIEN)
}

type app struct {
	handler http.Handler
	studio  *studio.Service
	accts   *accounts.Store
	fin     context.CancelFunc
}

func (a *app) close() {
	a.fin()
	_ = a.accts.Close()
}

// newApp assemble le panel ; le serveur et la version locale ne diffèrent que par leur configuration.
func newApp(c appConfig) (*app, error) {
	for _, s := range c.reg.Sites() {
		if _, err := store.NewLocal(s.Dir); err != nil {
			return nil, fmt.Errorf("site %s : %w", s.ID, err)
		}
	}
	if err := os.MkdirAll(c.data, 0o750); err != nil {
		return nil, fmt.Errorf("dossier des données : %w", err)
	}
	accts, err := accounts.Open(c.db)
	if err != nil {
		return nil, fmt.Errorf("comptes : %w", err)
	}
	a, err := assemble(c, accts)
	if err != nil {
		accts.Close()
		return nil, err
	}
	return a, nil
}

func assemble(c appConfig, accts *accounts.Store) (*app, error) {
	coffreOuvert, err := coffre.Open(filepath.Join(c.data, coffreFile))
	if err != nil {
		return nil, err
	}
	svc, err := auth.NewService(c.mailer, c.now)
	if err != nil {
		return nil, fmt.Errorf("authentification : %w", err)
	}
	svc.SetValidator(func(id auth.Identity) bool {
		return accts.StillValid(context.Background(), id.Email, id.Generation)
	})
	if err := svc.SetStore(sessionStore{accts}); err != nil {
		return nil, fmt.Errorf("sessions : %w", err)
	}
	login := auth.NewHandler(svc, keyAuth{accts})
	if c.local {
		login.AllowLocalHTTP()
	}
	front, err := ui.Handler()
	if err != nil {
		return nil, fmt.Errorf("interface : %w", err)
	}
	conf := studio.Config{Comptes: accts, Registre: c.reg, Dossier: c.data, Coffre: coffreOuvert, Mailer: c.mailer,
		URL: c.url, Confirme: login.Confirmed, Inscription: c.signup, Local: c.local, GitHubAPI: c.githubAPI}
	if c.githubID != "" {
		conf.Appareil = &github.Device{ClientID: c.githubID}
	}
	if !c.local || c.verrouLocal {
		conf.Appareils = login
	}
	st := studio.New(conf)
	login.SetGate(st.Verrou)
	ctx, fin := context.WithCancel(context.Background())
	if conf.Appareils != nil {
		st.Sante = sante.New(sante.Config{Comptes: accts, Sites: st.SitesSuivis, Envoyer: st.PrevenirAdmins, Alertes: st.AlertesActives, Gardien: c.gardien, Version: version})
		if !c.sansVeille {
			go st.Sante.Veiller(ctx)
		}
	}

	mux := http.NewServeMux()
	login.Routes(mux)
	auth.NewEnrolHandler(accts).Routes(mux)
	st.Routes(mux, login.Protect)
	studio.Apercu(mux)

	// Une seule règle d'accès pour tout le panel : studio.Acces.
	resolve := func(r *http.Request) (store.ContentStore, bool) {
		cible, ok := st.Acces(r)
		if !ok {
			return nil, false
		}
		s, err := st.Fichiers(cible)
		return s, err == nil
	}
	pub := publishingFromEnv(c.reg, st, c.mailer)
	opts := []api.Option{
		api.WithSiteInfo(st.Info), api.WithDirectSave(st.Direct), api.WithUploadCheck(st.PlaceImages), renderOption(st),
		api.WithHistory(func(r *http.Request) ([]history.Entry, error) {
			if entries, ok, err := st.Historique(r); ok {
				return entries, err
			}
			if !pub.enabled() {
				return []history.Entry{}, nil
			}
			return pub.history(r)
		}),
	}
	if pub.enabled() {
		opts = append(opts, pub.option())
	}
	mux.Handle("/api/", login.Protect(api.New(resolve, opts...)))
	mux.Handle("/", front)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return &app{handler: mux, studio: st, accts: accts, fin: fin}, nil
}
