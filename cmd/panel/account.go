package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/config"
)

// runAccount traite « panel account create|revoke|reissue|role ». Seul moyen de donner le rôle administrateur :
// ni l'inscription ni l'écran « Comptes » ne le peuvent.
func runAccount(args []string, out io.Writer) error {
	if len(args) > 0 && strings.HasPrefix(args[0], "appareil") {
		return runAppareils(args, out)
	}
	if len(args) == 0 || (args[0] != "create" && args[0] != "revoke" && args[0] != "reissue" && args[0] != "role") {
		return fmt.Errorf("usage : panel account create|revoke|reissue|role -email … [-site …] [-role client|createur|admin]")
	}
	fs := flag.NewFlagSet("account "+args[0], flag.ContinueOnError)
	dbPath := fs.String("db", "accounts.db", "chemin de la base SQLite des comptes")
	configPath := fs.String("config", "sites.yaml", "chemin du fichier sites.yaml")
	email := fs.String("email", "", "email du compte")
	site := fs.String("site", "", "identifiant du site (création uniquement)")
	role := fs.String("role", "client", "rôle : client, createur ou admin (create et role)")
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

	if args[0] == "role" {
		if err := store.SetRole(ctx, *email, accounts.Role(*role)); err != nil {
			return err
		}
		fmt.Fprintf(out, "rôle du compte : %s\n", *role)
		return nil
	}

	if r := accounts.Role(*role); r != accounts.RoleClient {
		token, err := store.CreateWithRole(ctx, *email, *site, r)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "compte %s créé. Jeton d'enrôlement (affiché une seule fois) :\n%s\n", r, token)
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
