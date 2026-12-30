package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Sites créés depuis le panel et connexions GitHub. Le CONTENU des sites reste dans des fichiers :
// ici, seulement à qui est le site, son mode, et le jeton GitHub chiffré (voir package coffre).
const studioSchema = `
CREATE TABLE IF NOT EXISTS sites (
	id         TEXT PRIMARY KEY,
	owner      TEXT NOT NULL,
	name       TEXT NOT NULL,
	mode       TEXT NOT NULL,
	repo       TEXT NOT NULL DEFAULT '',
	branch     TEXT NOT NULL DEFAULT '',
	public     INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS sites_owner ON sites (owner);
CREATE TABLE IF NOT EXISTS github (
	email  TEXT PRIMARY KEY,
	login  TEXT NOT NULL,
	secret BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS journal (at TEXT NOT NULL, by TEXT NOT NULL, action TEXT NOT NULL, cible TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS reglages (cle TEXT PRIMARY KEY, valeur TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS signups (email TEXT NOT NULL, at INTEGER NOT NULL);`

func createStudio(db *sql.DB) error {
	if _, err := db.Exec(studioSchema + appareilsSchema); err != nil {
		return fmt.Errorf("création des tables des sites : %w", err)
	}
	return nil
}

// Modes d'enregistrement d'un site créé depuis le panel.
const (
	ModeFichiers = "fichiers" // écrit directement les fichiers sur le serveur, versions gardées à côté
	ModeGitHub   = "github"   // pareil, et chaque enregistrement est aussi un commit dans le dépôt relié
)

// Site est un site créé depuis le panel (ceux de sites.yaml n'y sont pas).
type Site struct {
	ID      string    `json:"id"`
	Owner   string    `json:"proprietaire,omitempty"`
	Name    string    `json:"nom"`
	Mode    string    `json:"mode"`
	Repo    string    `json:"depot,omitempty"` // « compte/depot »
	Branch  string    `json:"branche,omitempty"`
	Public  bool      `json:"public"` // servi sur /s/<id>/ ; accordé par l'administrateur
	Created time.Time `json:"cree"`
}

const siteColumns = `id, owner, name, mode, repo, branch, public, created_at`

func scanSite(row interface{ Scan(...any) error }) (Site, error) {
	var s Site
	var created string
	err := row.Scan(&s.ID, &s.Owner, &s.Name, &s.Mode, &s.Repo, &s.Branch, &s.Public, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Site{}, ErrNotFound
	}
	if err != nil {
		return Site{}, err
	}
	s.Created, err = time.Parse(time.RFC3339, created)
	return s, err
}

// AddSite enregistre un site. L'identifiant doit être neuf.
func (s *Store) AddSite(ctx context.Context, site Site) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sites (`+siteColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		site.ID, site.Owner, site.Name, site.Mode, site.Repo, site.Branch, site.Public, site.Created.UTC().Format(time.RFC3339))
	return err
}

// Site renvoie un site par son identifiant. Le droit d'accès est vérifié par l'appelant.
func (s *Store) Site(ctx context.Context, id string) (Site, error) {
	return scanSite(s.db.QueryRowContext(ctx, `SELECT `+siteColumns+` FROM sites WHERE id = ?`, id))
}

// SitesOf renvoie les sites d'un compte ; owner vide = tous (administrateur).
func (s *Store) SitesOf(ctx context.Context, owner string) ([]Site, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+siteColumns+` FROM sites WHERE owner = ? OR ? = '' ORDER BY created_at DESC, id`, owner, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Site{}
	for rows.Next() {
		site, err := scanSite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, site)
	}
	return out, rows.Err()
}

// UpdateSite change le nom, le mode, le dépôt relié et la mise en ligne. Ni l'identifiant ni le propriétaire.
func (s *Store) UpdateSite(ctx context.Context, site Site) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sites SET name = ?, mode = ?, repo = ?, branch = ?, public = ? WHERE id = ?`,
		site.Name, site.Mode, site.Repo, site.Branch, site.Public, site.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// RemoveSite oublie un site (ses fichiers sont déplacés par l'appelant).
func (s *Store) RemoveSite(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, id)
	return err
}

// PutGitHub garde la connexion GitHub d'un compte. secret est déjà chiffré.
func (s *Store) PutGitHub(ctx context.Context, email, login string, secret []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO github (email, login, secret) VALUES (?, ?, ?)`, email, login, secret)
	return err
}

// GitHub renvoie la connexion GitHub d'un compte (ErrNotFound si aucune).
func (s *Store) GitHub(ctx context.Context, email string) (login string, secret []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT login, secret FROM github WHERE email = ?`, email).Scan(&login, &secret)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return login, secret, err
}

// DeleteGitHub oublie la connexion GitHub d'un compte.
func (s *Store) DeleteGitHub(ctx context.Context, email string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM github WHERE email = ?`, email)
	return err
}
