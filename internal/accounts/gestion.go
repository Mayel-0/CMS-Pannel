package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Gestion des comptes depuis le panel. Aucune de ces fonctions ne touche un administrateur :
// ce rôle, et tout ce qui le concerne, reste en ligne de commande.

// Assign fait d'un compte un client relié à siteID, ou un créateur (siteID ignoré). Effet immédiat.
func (s *Store) Assign(ctx context.Context, email string, role Role, siteID string) error {
	switch {
	case role == RoleClient && strings.TrimSpace(siteID) == "":
		return errors.New("identifiant de site manquant")
	case role == RoleCreateur:
		siteID = ""
	case role != RoleClient:
		return errors.New("rôle réservé à la ligne de commande")
	}
	return s.changeOne(ctx, `UPDATE accounts SET role = ?, site_id = ? WHERE email = ? AND role <> 'admin'`, string(role), siteID, email)
}

// EndSessions déconnecte un compte partout, sans toucher à sa clé.
func (s *Store) EndSessions(ctx context.Context, email string) error {
	return s.changeOne(ctx, `UPDATE accounts SET generation = generation + 1 WHERE email = ? AND role <> 'admin'`, email)
}

// Delete efface un compte (client ou créateur), ses sessions et sa connexion GitHub. Ses sites sont traités par l'appelant.
func (s *Store) Delete(ctx context.Context, email string) error {
	if err := s.changeOne(ctx, `DELETE FROM accounts WHERE email = ? AND role <> 'admin'`, email); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE email = ?`, email); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM appareils WHERE email = ?`, email); err != nil {
		return err
	}
	return s.DeleteGitHub(ctx, email)
}

func (s *Store) changeOne(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// ReplaceKey change la clé d'un compte par la personne elle-même. L'appelant a vérifié l'ancienne clé et un code.
// Toutes les sessions sont fermées, y compris celle qui demande : on se reconnecte avec la nouvelle clé.
func (s *Store) ReplaceKey(ctx context.Context, email string, pubPEM []byte) error {
	pub, err := parsePublicKey(pubPEM)
	if err != nil {
		return err
	}
	err = s.changeOne(ctx, `UPDATE accounts SET public_key = ?, generation = generation + 1
		WHERE email = ? AND revoked_at IS NULL AND public_key IS NOT NULL AND public_key <> ?`, []byte(pub), email, []byte(pub))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrInvalidCredentials
	}
	return err
}

// TouchLogin note une connexion réussie.
func (s *Store) TouchLogin(ctx context.Context, email string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE accounts SET last_login = ? WHERE email = ?`, s.now().Format(time.RFC3339), email)
	return err
}

// ——— Journal des actions d'administration ———

const journalMax = 1000

// Trace est une ligne du journal : qui a fait quoi, sur quel compte. Jamais de code ni de clé.
type Trace struct {
	At     time.Time `json:"date"`
	By     string    `json:"par"`
	Action string    `json:"action"`
	Target string    `json:"cible"`
}

// Record ajoute une ligne au journal et retire les plus anciennes au-delà de journalMax.
func (s *Store) Record(ctx context.Context, by, action, target string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO journal (at, by, action, cible) VALUES (?, ?, ?, ?)`,
		s.now().Format(time.RFC3339), by, action, target); err != nil {
		return fmt.Errorf("journal : %w", err)
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM journal WHERE rowid <= (SELECT MAX(rowid) FROM journal) - ?`, journalMax)
	return err
}

// Journal renvoie les dernières lignes, les plus récentes d'abord.
func (s *Store) Journal(ctx context.Context, limit int) ([]Trace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT at, by, action, cible FROM journal ORDER BY rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trace{}
	for rows.Next() {
		var t Trace
		var at string
		if err := rows.Scan(&at, &t.By, &t.Action, &t.Target); err != nil {
			return nil, err
		}
		t.At, _ = time.Parse(time.RFC3339, at)
		out = append(out, t)
	}
	return out, rows.Err()
}

// Setting lit un réglage changé depuis le panel ; ok est faux s'il n'a jamais été changé.
func (s *Store) Setting(ctx context.Context, key string) (value string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT valeur FROM reglages WHERE cle = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

// SetSetting garde un réglage.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO reglages (cle, valeur) VALUES (?, ?)`, key, value)
	return err
}
