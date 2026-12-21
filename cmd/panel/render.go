package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/api"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

const (
	renderTimeout = 20 * time.Second // ~30 pages en Node : moins d'une seconde d'habitude
	renderLogMax  = 2000             // octets de sortie gardés dans le journal en cas d'échec
	renderPath    = "PATH=/usr/local/bin:/usr/bin:/bin"
)

// renderMu : un seul pré-rendu à la fois (deux rendus simultanés supprimeraient le dossier l'un de l'autre).
var renderMu sync.Mutex

// runRender lance la commande de pré-rendu du site, sans shell ni variable d'environnement du panel
// (le jeton Git et les accès SMTP restent hors de portée du script).
func runRender(ctx context.Context, site config.Site) error {
	renderMu.Lock()
	defer renderMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, site.Render[0], site.Render[1:]...)
	cmd.Dir = site.Dir
	cmd.Env = []string{renderPath}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		tail := out.Bytes()
		if len(tail) > renderLogMax {
			tail = tail[len(tail)-renderLogMax:]
		}
		log.Printf("pré-rendu %s : %v : %s", site.ID, err, tail)
		return err
	}
	return nil
}

// renderOption refait les pages HTML du site du compte connecté après chaque enregistrement.
// Lancé à part, après la réponse : la publication Git a déjà pris l'essentiel du délai d'écriture.
// Un échec ne bloque pas le client (sa page est en ligne) : il est écrit dans le journal du panel,
// et le site garde ses pages précédentes, puis relit le contenu à jour dans le navigateur.
func renderOption(reg *config.Registry) api.Option {
	return api.WithAfterSave(func(r *http.Request, _ string) {
		sess, ok := auth.SessionFrom(r)
		if !ok {
			return
		}
		site, ok := reg.Lookup(sess.Identity.SiteID)
		if !ok || len(site.Render) == 0 {
			return
		}
		// Contexte détaché : un client qui ferme l'onglet n'interrompt pas un rendu à moitié fait.
		ctx := context.WithoutCancel(r.Context())
		go func() { _ = runRender(ctx, site) }()
	})
}
