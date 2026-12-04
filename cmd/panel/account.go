package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

// runAccount traite « panel account create|revoke|reissue » : seul moyen de gérer les
// comptes, il n'existe aucune inscription publique.
func runAccount(args []string, out io.Writer) error {
	if len(args) == 0 || (args[0] != "create" && args[0] != "revoke" && args[0] != "reissue") {
		return fmt.Errorf("usage : panel account create|revoke|reissue -email … [-site …]")
	}
	fs := flag.NewFlagSet("account "+args[0], flag.ContinueOnError)
	dbPath := fs.String("db", "accounts.db", "chemin de la base SQLite des comptes")
	configPath := fs.String("config", "sites.yaml", "chemin du fichier sites.yaml")
	email := fs.String("email", "", "email du compte")
	site := fs.String("site", "", "identifiant du site (création uniquement)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	store, err := accounts.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx := context.Background()

	if args[0] == "revoke" {
		if err := store.Revoke(ctx, *email); err != nil {
			return err
		}
		fmt.Fprintln(out, "compte révoqué")
		return nil
	}

	if args[0] == "reissue" {
		token, err := store.Reissue(ctx, *email)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "compte ré-enrôlable : ancienne clé et sessions invalidées. Jeton d'enrôlement (affiché une seule fois, valable %s, à remettre au client) :\n%s\n", accounts.EnrolTokenTTL, token)
		return nil
	}

	reg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if _, ok := reg.Lookup(*site); !ok {
		return fmt.Errorf("site %q absent de %s", *site, *configPath)
	}
	token, err := store.CreateAccount(ctx, *email, *site)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "compte créé. Jeton d'enrôlement (affiché une seule fois, à remettre au client) :\n%s\n", token)
	return nil
}
