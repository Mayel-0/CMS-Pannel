package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
)

// « panel account appareils|appareil-montrer|appareil-approuver|appareil-retirer » : les appareils admis se décident ici,
// dans le terminal du serveur, jamais dans une page. Sur le serveur, passer par « cms-appareil » (scripts/cms-appareil.sh).
func runAppareils(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("account "+args[0], flag.ContinueOnError)
	dbPath := fs.String("db", "accounts.db", "chemin de la base SQLite des comptes")
	empreinte := fs.String("empreinte", "", "empreinte affichée par le panel (XXXX-XXXX-XXXX-XXXX-XXXX)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	store, err := accounts.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx := context.Background()
	if args[0] == "appareils" {
		l, err := store.Appareils(ctx, "")
		if err != nil {
			return err
		}
		for _, a := range l { // %q : un nom piégé ne peut pas réécrire l'écran du terminal
			etat := "EN ATTENTE"
			if a.Approuve != nil {
				etat = "approuvé"
			}
			fmt.Fprintf(out, "%q  %-10s  %q  %q\n", a.Empreinte, etat, a.Email, a.Nom)
		}
		if len(l) == 0 {
			fmt.Fprintln(out, "Aucun appareil : les comptes ne sont pas verrouillés.")
		}
		return nil
	}
	a, err := store.AppareilParEmpreinte(ctx, *empreinte)
	if err != nil {
		return fmt.Errorf("aucun appareil avec l'empreinte %q : %w", *empreinte, err)
	}
	switch args[0] {
	case "appareil-montrer":
		return json.NewEncoder(out).Encode(a)
	case "appareil-approuver":
		if err := store.ApprouverAppareil(ctx, a); err != nil {
			return err
		}
		fmt.Fprintf(out, "%q est admis pour %q. Ses sessions sont fermées : reconnectez-vous depuis cet appareil.\n", a.Nom, a.Email)
	case "appareil-retirer":
		if err := store.RetirerAppareil(ctx, a); err != nil {
			return err
		}
		fmt.Fprintf(out, "%q n'est plus admis pour %q.\n", a.Nom, a.Email)
	default:
		return fmt.Errorf("commande inconnue : %s", args[0])
	}
	return nil
}
