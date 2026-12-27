package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
)

// runSauvegarde traite « panel sauvegarde -db … -vers … » : une copie cohérente de la base, panel en marche, puis relue
// et vérifiée. Une copie du fichier faite avec cp pourrait tomber au milieu d'une écriture.
func runSauvegarde(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("sauvegarde", flag.ContinueOnError)
	db := fs.String("db", "accounts.db", "base des comptes")
	vers := fs.String("vers", "", "fichier à créer (ne doit pas exister)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *vers == "" {
		return errors.New("usage : panel sauvegarde -db accounts.db -vers copie.db")
	}
	if _, err := os.Stat(*db); err != nil {
		return err
	}
	n, err := accounts.Backup(context.Background(), *db, *vers)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "copie vérifiée : %d compte(s)\n", n)
	return nil
}
