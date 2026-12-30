package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
	"github.com/Mayel-0/CMS-Pannel/internal/gardien"
)

// « panel gardien » : le relais du serveur (docs/SECURITE.md). « panel gardien approuver|retirer » : ses appareils, en root.
func runGardien(args []string, in io.Reader, out io.Writer) error {
	action := ""
	if len(args) > 0 && args[0][0] != '-' {
		action, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("gardien", flag.ContinueOnError)
	conf := fs.String("config", "/etc/cms-gardien.json", "réglages du gardien")
	dossier := fs.String("dossier", "/var/lib/cms-gardien", "dossier du gardien, à root seul")
	empreinte := fs.String("empreinte", "", "empreinte de l'appareil")
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch action {
	case "approuver":
		var c appareil.Cle
		if err := json.NewDecoder(io.LimitReader(in, 16<<10)).Decode(&c); err != nil {
			return fmt.Errorf("clé illisible : %w", err)
		}
		if err := gardien.Approuver(*dossier, c, *empreinte); err != nil {
			return err
		}
		fmt.Fprintln(out, "Le gardien du serveur reconnaît cet appareil.")
		return nil
	case "retirer":
		return gardien.Retirer(*dossier, *empreinte)
	case "":
	default:
		return fmt.Errorf("commande inconnue : %s", action)
	}

	raw, err := os.ReadFile(*conf)
	if err != nil {
		return err
	}
	var c gardien.Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return fmt.Errorf("%s : %w", *conf, err)
	}
	g, err := gardien.Nouveau(c, *dossier, gardien.NouveauLinux())
	if err != nil {
		return err
	}
	l, err := gardien.Prise(c.Utilisateur)
	if err != nil {
		return err
	}
	ctx, fin := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer fin()
	go g.Veiller(ctx)
	srv := &http.Server{Handler: g.Routes(), ReadTimeout: 10 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 4 << 10}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Print("gardien prêt")
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
