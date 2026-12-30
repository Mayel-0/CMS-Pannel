package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Appareils d'un compte (package appareil). Un appareil ajouté depuis le panel attend : il ne compte qu'une fois approuvé
// dans le terminal du serveur. Dès qu'un compte en a un, plus rien ne s'ouvre sans lui.
const appareilsSchema = `
CREATE TABLE IF NOT EXISTS appareils (
	id        TEXT PRIMARY KEY,
	email     TEXT NOT NULL,
	nom       TEXT NOT NULL,
	cle       BLOB NOT NULL,
	empreinte TEXT NOT NULL,
	compteur  INTEGER NOT NULL DEFAULT 0,
	synchro   INTEGER NOT NULL DEFAULT 0,
	cree      TEXT NOT NULL,
	approuve  TEXT,
	vu        TEXT
);
CREATE INDEX IF NOT EXISTS appareils_email ON appareils (email);
CREATE TABLE IF NOT EXISTS mesures (heure TEXT NOT NULL, url TEXT NOT NULL, ok INTEGER NOT NULL, total INTEGER NOT NULL, ms INTEGER NOT NULL, PRIMARY KEY (heure, url)) WITHOUT ROWID;`

// Appareil : ID et Cle ne sont pas secrets, l'empreinte résume la clé.
type Appareil struct {
	ID        string     `json:"id"`
	Email     string     `json:"email"`
	Nom       string     `json:"nom"`
	Cle       []byte     `json:"cle"`
	Empreinte string     `json:"empreinte"`
	Compteur  uint32     `json:"compteur"`
	Synchro   bool       `json:"synchro"`
	Cree      time.Time  `json:"cree"`
	Approuve  *time.Time `json:"approuve,omitempty"`
	Vu        *time.Time `json:"vu,omitempty"`
}

const (
	attenteAppareil  = 24 * time.Hour // un appareil jamais approuvé disparaît
	maxAppareils     = 10
	colonnesAppareil = `id, email, nom, cle, empreinte, compteur, synchro, cree, approuve, vu`
)

// ErrTropAppareils : trop d'appareils pour ce compte.
var ErrTropAppareils = errors.New("trop d'appareils")

func date(s sql.NullString) *time.Time {
	t, err := time.Parse(time.RFC3339, s.String)
	if !s.Valid || err != nil {
		return nil
	}
	return &t
}

func (s *Store) lireAppareils(ctx context.Context, ou string, args ...any) ([]Appareil, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+colonnesAppareil+` FROM appareils `+ou+` ORDER BY cree`, args...)
	if err != nil {
		return nil, fmt.Errorf("appareils : %w", err)
	}
	defer rows.Close()
	out := []Appareil{}
	for rows.Next() {
		var a Appareil
		var cree, approuve, vu sql.NullString
		if err := rows.Scan(&a.ID, &a.Email, &a.Nom, &a.Cle, &a.Empreinte, &a.Compteur, &a.Synchro, &cree, &approuve, &vu); err != nil {
			return nil, err
		}
		if t := date(cree); t != nil {
			a.Cree = *t
		}
		a.Approuve, a.Vu = date(approuve), date(vu)
		out = append(out, a)
	}
	return out, rows.Err()
}

// Appareils liste ceux d'un compte, ou tous si email est vide.
func (s *Store) Appareils(ctx context.Context, email string) ([]Appareil, error) {
	if email == "" {
		return s.lireAppareils(ctx, ``)
	}
	return s.lireAppareils(ctx, `WHERE email = ?`, email)
}

// Verrouille dit si ce compte n'ouvre plus rien sans son appareil.
func (s *Store) Verrouille(ctx context.Context, email string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM appareils WHERE email = ? AND approuve IS NOT NULL`, email).Scan(&n)
	return n > 0, err
}

// AjouterAppareil enregistre un appareil en attente. Les demandes oubliées sont retirées au passage.
func (s *Store) AjouterAppareil(ctx context.Context, a Appareil) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM appareils WHERE approuve IS NULL AND cree < ?`, s.now().Add(-attenteAppareil).Format(time.RFC3339)); err != nil {
		return err
	}
	l, err := s.Appareils(ctx, a.Email)
	if err != nil {
		return err
	}
	if len(l) >= maxAppareils {
		return ErrTropAppareils
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO appareils (id, email, nom, cle, empreinte, compteur, synchro, cree) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Email, a.Nom, a.Cle, a.Empreinte, a.Compteur, a.Synchro, s.now().Format(time.RFC3339))
	return err
}

// AppareilParEmpreinte retrouve un appareil (terminal du serveur).
func (s *Store) AppareilParEmpreinte(ctx context.Context, empreinte string) (Appareil, error) {
	l, err := s.lireAppareils(ctx, `WHERE empreinte = ?`, strings.ToUpper(strings.TrimSpace(empreinte)))
	if err != nil {
		return Appareil{}, err
	}
	if len(l) != 1 {
		return Appareil{}, ErrNotFound
	}
	return l[0], nil
}

// ApprouverAppareil l'admet et ferme les sessions du compte. Réservé au terminal du serveur : aucune route n'y mène.
func (s *Store) ApprouverAppareil(ctx context.Context, a Appareil) error {
	if err := s.changeOne(ctx, `UPDATE appareils SET approuve = ? WHERE id = ?`, s.now().Format(time.RFC3339), a.ID); err != nil {
		return err
	}
	return s.changeOne(ctx, `UPDATE accounts SET generation = generation + 1 WHERE email = ?`, a.Email)
}

// RetirerAppareil l'oublie et ferme les sessions du compte. Réservé au terminal du serveur.
func (s *Store) RetirerAppareil(ctx context.Context, a Appareil) error {
	if err := s.changeOne(ctx, `DELETE FROM appareils WHERE id = ?`, a.ID); err != nil {
		return err
	}
	return s.changeOne(ctx, `UPDATE accounts SET generation = generation + 1 WHERE email = ?`, a.Email)
}

// AppareilVu note une preuve réussie et fait avancer le compteur.
func (s *Store) AppareilVu(ctx context.Context, id string, compteur uint32) error {
	return s.changeOne(ctx, `UPDATE appareils SET vu = ?, compteur = ? WHERE id = ? AND approuve IS NOT NULL`, s.now().Format(time.RFC3339), compteur, id)
}

// ——— Mesures des sites (page « Santé ») : une ligne par site et par heure, gardée 30 jours ———

// Mesure : réponses d'un site pendant une heure.
type Mesure struct {
	Heure string
	URL   string
	OK    int
	Total int
	MS    int
}

const formatHeure = "2006-01-02T15"

// Mesurer ajoute une vérification.
func (s *Store) Mesurer(ctx context.Context, url string, ok bool, ms int) error {
	n := 0
	if ok {
		n = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO mesures (heure, url, ok, total, ms) VALUES (?, ?, ?, 1, ?)
		ON CONFLICT (heure, url) DO UPDATE SET ok = ok + excluded.ok, total = total + 1, ms = ms + excluded.ms`, s.now().Format(formatHeure), url, n, ms); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM mesures WHERE heure < ?`, s.now().AddDate(0, 0, -30).Format(formatHeure))
	return err
}

// Mesures renvoie celles des 30 derniers jours, de la plus ancienne à la plus récente.
func (s *Store) Mesures(ctx context.Context) ([]Mesure, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT heure, url, ok, total, ms FROM mesures ORDER BY heure`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mesure
	for rows.Next() {
		var m Mesure
		if err := rows.Scan(&m.Heure, &m.URL, &m.OK, &m.Total, &m.MS); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// EndOtherSessions ferme toutes les sessions d'un compte, administrateur compris.
func (s *Store) EndOtherSessions(ctx context.Context, email string) error {
	return s.changeOne(ctx, `UPDATE accounts SET generation = generation + 1 WHERE email = ?`, email)
}
