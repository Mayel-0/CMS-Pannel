package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// Backup copie la base src dans dst (nouveau fichier, lisible par son propriétaire seul), même pendant que le panel
// travaille, puis vérifie la copie. Renvoie le nombre de comptes copiés.
func Backup(ctx context.Context, src, dst string) (n int, err error) {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			os.Remove(dst)
		}
	}()
	if err := withDB(src, func(db *sql.DB) error {
		_, err := db.ExecContext(ctx, `VACUUM INTO ?`, dst) // accepte un fichier vide
		return err
	}); err != nil {
		return 0, fmt.Errorf("copie de la base : %w", err)
	}
	err = withDB(dst, func(db *sql.DB) error {
		var etat string
		if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&etat); err != nil {
			return err
		}
		if etat != "ok" {
			return errors.New("copie abîmée : " + etat)
		}
		return db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&n)
	})
	return n, err
}

func withDB(path string, f func(*sql.DB) error) error {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	return f(db)
}
