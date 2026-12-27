package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
	"github.com/Mayel-0/CMS-Pannel/internal/history"
	"github.com/Mayel-0/CMS-Pannel/internal/publish"
	"github.com/Mayel-0/CMS-Pannel/internal/studio"
)

const (
	defaultGitName  = "Panel CMS"
	defaultGitEmail = "cms@mael-llado.com"
	publishTimeout  = 25 * time.Second // sous le WriteTimeout du serveur
)

// publishing publie les pages sur le clone Git du site du compte connecté et prévient Maël par email.
type publishing struct {
	reg     *config.Registry
	studio  *studio.Service
	mailer  auth.Mailer
	alertTo string
	token   string
	site    func(r *http.Request) (config.Site, error) // remplaçable en test
	locks   sync.Map                                   // identifiant de site -> *sync.Mutex : un seul git à la fois par clone
}

func publishingFromEnv(reg *config.Registry, st *studio.Service, m auth.Mailer) *publishing {
	to := os.Getenv("CMS_ALERT_TO")
	p := &publishing{reg: reg, studio: st, mailer: m, alertTo: to, token: os.Getenv("CMS_GIT_TOKEN")}
	if to == "" && p.enabled() {
		log.Print("attention : CMS_ALERT_TO absent, aucune alerte d'erreur ne sera envoyée")
	}
	p.site = p.siteOfSession
	return p
}

// enabled : au moins un site a un clone de travail.
func (p *publishing) enabled() bool {
	for _, s := range p.reg.Sites() {
		if s.Repo != "" {
			return true
		}
	}
	return false
}

func (p *publishing) option() api.Option { return api.WithPublishing(p.publish, p.alert) }

// history lit le journal du site de la session (jamais d'un paramètre de la requête). Même verrou que la
// publication : git ne doit pas lire pendant un changement de branche.
func (p *publishing) history(r *http.Request) ([]history.Entry, error) {
	site, err := p.site(r)
	if err != nil {
		return nil, err
	}
	mu, _ := p.locks.LoadOrStore(site.ID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	ctx, cancel := contextWithTimeout(r)
	defer cancel()
	return history.Read(ctx, site.Repo, history.DefaultLimit)
}

func sessionEmail(r *http.Request) string {
	if sess, ok := auth.SessionFrom(r); ok {
		return sess.Identity.Email
	}
	return ""
}

func (p *publishing) publish(r *http.Request, pages []publish.Page) (publish.Result, error) {
	site, err := p.site(r)
	if err != nil {
		return publish.Result{}, err
	}
	start := time.Now()
	mu, _ := p.locks.LoadOrStore(site.ID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	waited := time.Since(start)
	ctx, cancel := contextWithTimeout(r)
	defer cancel()
	pub := &publish.Publisher{
		Dir: site.Repo, Remote: site.Remote, Token: p.token, Author: sessionEmail(r),
		Name: envOr("CMS_GIT_NAME", defaultGitName), Email: envOr("CMS_GIT_EMAIL", defaultGitEmail),
		Now: time.Now, Validate: schemaValidator(site.Repo),
	}
	res, err := pub.Publish(ctx, pages)
	logPublish(site.ID, pages, res, err, waited, time.Since(start))
	return res, err
}

// logPublish écrit une ligne par enregistrement : site, pages, branche, attente du verrou, durée.
// Ni email, ni contenu, ni jeton. Le détail d'une erreur est journalisé par l'API (avec alerte).
func logPublish(siteID string, pages []publish.Page, res publish.Result, err error, waited, total time.Duration) {
	ids := make([]string, len(pages))
	for i, pg := range pages {
		ids[i] = oneLine(pg.ID)
	}
	state := "fusionné"
	switch {
	case errors.Is(err, publish.ErrNothingToPublish):
		state = "rien à publier"
	case err != nil:
		state = "échec"
	case !res.Merged:
		state = "non fusionné"
	}
	log.Printf("publication : site=%s pages=%s branche=%s état=%s attente=%s durée=%s",
		siteID, strings.Join(ids, ","), res.Branch, state, waited.Round(time.Millisecond), total.Round(time.Millisecond))
}

// siteOfSession : même règle d'accès que le reste du panel (studio.Acces). Pour un client, le site vient du compte.
func (p *publishing) siteOfSession(r *http.Request) (config.Site, error) {
	c, ok := p.studio.Acces(r)
	if !ok {
		return config.Site{}, fmt.Errorf("session absente ou site refusé")
	}
	if c.Static == nil || c.Static.Repo == "" {
		return config.Site{}, fmt.Errorf("site %q sans dépôt de travail", c.ID)
	}
	return *c.Static, nil
}

// alert envoie l'email à Maël. Un échec d'envoi est journalisé : la branche reste de toute façon.
func (p *publishing) alert(r *http.Request, pageID, cause string) {
	if p.alertTo == "" {
		return
	}
	siteID := "inconnu"
	if site, err := p.site(r); err == nil {
		siteID = site.ID
	}
	cause = p.redact(cause)
	body := fmt.Sprintf("Site : %s\nPage : %s\nCause : %s\n\nLa branche client/… est conservée pour examen.\n", siteID, pageID, cause)
	subject := "CMS : enregistrement refusé (" + oneLine(siteID) + ")"
	if err := p.mailer.Send(p.alertTo, subject, body); err != nil {
		log.Printf("alerte email non envoyée : %v", err)
	}
}

func (p *publishing) redact(s string) string {
	if p.token != "" {
		s = strings.ReplaceAll(s, p.token, "***")
	}
	return s
}

func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, s)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func contextWithTimeout(r *http.Request) (ctx context.Context, cancel context.CancelFunc) {
	return context.WithTimeout(r.Context(), publishTimeout)
}
