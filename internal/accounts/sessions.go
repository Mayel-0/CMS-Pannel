package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Les sessions ouvertes survivent ainsi à un redémarrage du panel. Seule l'empreinte du jeton est
// stockée (clé calculée par le package auth) : une copie de la base ne permet pas de se connecter.
const sessionsSchema = `
CREATE TABLE IF NOT EXISTS sessions (
	key        TEXT PRIMARY KEY,
	email      TEXT NOT NULL,
	site_id    TEXT NOT NULL,
	generation INTEGER NOT NULL,
	expires_at TEXT NOT NULL
);`

// Session est une session de connexion enregistrée.
type Session struct {
	Email      string
	SiteID     string
	Generation int64
	Expires    time.Time
}

func createSessions(db *sql.DB) error {
	if _, err := db.Exec(sessionsSchema); err != nil {
		return fmt.Errorf("création de la table des sessions : %w", err)
	}
	return nil
}

// PutSession enregistre une session ouverte.
func (s *Store) PutSession(ctx context.Context, key string, sess Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO sessions (key, email, site_id, generation, expires_at) VALUES (?, ?, ?, ?, ?)`,
		key, sess.Email, sess.SiteID, sess.Generation, sess.Expires.UTC().Format(time.RFC3339Nano))
	return err
}

// DeleteSession supprime une session (déconnexion, expiration, compte révoqué).
func (s *Store) DeleteSession(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE key = ?`, key)
	return err
}

// ActiveSessions purge les sessions périmées et renvoie les autres (empreinte -> session).
func (s *Store) ActiveSessions(ctx context.Context, now time.Time) (map[string]Session, error) {
	all, err := s.readSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Session{}
	for key, sess := range all {
		if now.Before(sess.Expires) {
			out[key] = sess
			continue
		}
		if err := s.DeleteSession(ctx, key); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) readSessions(ctx context.Context) (map[string]Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, email, site_id, generation, expires_at FROM sessions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Session{}
	for rows.Next() {
		var key, expires string
		var sess Session
		if err := rows.Scan(&key, &sess.Email, &sess.SiteID, &sess.Generation, &expires); err != nil {
			return nil, err
		}
		if sess.Expires, err = time.Parse(time.RFC3339Nano, expires); err != nil {
			return nil, fmt.Errorf("date de session illisible : %w", err)
		}
		out[key] = sess
	}
	return out, rows.Err()
}
