package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Role dit ce qu'un compte peut faire. Il est relu dans la base à chaque requête : le retirer agit tout de suite.
type Role string

const (
	// RoleClient : créé et relié à UN site par Maël. Modifie le contenu, rien d'autre.
	RoleClient Role = "client"
	// RoleCreateur : inscrit seul pour essayer. Ne voit que les sites qu'il a créés.
	RoleCreateur Role = "createur"
	// RoleAdmin : Maël (ou le propriétaire d'une copie locale). Donné seulement en ligne de commande.
	RoleAdmin Role = "admin"
)

// Valid dit si le rôle existe.
func (r Role) Valid() bool { return r == RoleClient || r == RoleCreateur || r == RoleAdmin }

// ErrSignupLimit : trop d'inscriptions récentes (protège l'envoi d'emails).
var ErrSignupLimit = errors.New("trop d'inscriptions pour le moment")

const (
	signupCooldown = 10 * time.Minute // entre deux emails à la même adresse
	signupPerDay   = 40               // emails d'inscription par 24 h, tout le panel
)

// Info est la fiche d'un compte, pour l'écran « Comptes » (jamais la clé ni le jeton).
type Info struct {
	Email   string    `json:"email"`
	Role    Role      `json:"role"`
	SiteID  string    `json:"site,omitempty"`
	Active  bool      `json:"actif"`   // a importé sa clé
	Revoked bool      `json:"revoque"` // accès coupé
	Created time.Time `json:"cree"`
	// LastLogin : dernière connexion réussie (nulle si jamais, ou avant la v1.6).
	LastLogin time.Time `json:"connexion,omitzero"`
}

// Get renvoie un compte non révoqué, tel qu'il est maintenant dans la base.
func (s *Store) Get(ctx context.Context, email string) (Account, error) {
	var a Account
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, site_id, generation, role FROM accounts WHERE email = ? AND revoked_at IS NULL`, email).
		Scan(&a.ID, &a.Email, &a.SiteID, &a.Generation, &a.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return a, err
}

// List renvoie tous les comptes, les plus récents d'abord.
func (s *Store) List(ctx context.Context) ([]Info, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT email, role, site_id, public_key IS NOT NULL, revoked_at IS NOT NULL, created_at, COALESCE(last_login, '') FROM accounts ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Info{}
	for rows.Next() {
		var i Info
		var created, login string
		if err := rows.Scan(&i.Email, &i.Role, &i.SiteID, &i.Active, &i.Revoked, &created, &login); err != nil {
			return nil, err
		}
		i.Created, _ = time.Parse(time.RFC3339, created)
		i.LastLogin, _ = time.Parse(time.RFC3339, login)
		out = append(out, i)
	}
	return out, rows.Err()
}

// SetRole change le rôle d'un compte existant (ligne de commande seulement). Les sessions restent ouvertes.
func (s *Store) SetRole(ctx context.Context, email string, role Role) error {
	addr, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if !role.Valid() {
		return fmt.Errorf("rôle inconnu %q (client, createur ou admin)", role)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET role = ? WHERE email = ?`, string(role), addr)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// CreateWithRole crée un compte sans site imposé (admin, créateur) ou relié à un site (client).
func (s *Store) CreateWithRole(ctx context.Context, email, siteID string, role Role) (string, error) {
	if !role.Valid() {
		return "", fmt.Errorf("rôle inconnu %q", role)
	}
	if role == RoleClient {
		return s.CreateAccount(ctx, email, siteID)
	}
	return s.insertAccount(ctx, email, siteID, role)
}

// CheckSignup dit tout de suite ce qui ne dépend pas de l'adresse elle-même : sa forme, et la limite du jour.
func (s *Store) CheckSignup(ctx context.Context, email string) error {
	if _, err := normalizeEmail(email); err != nil {
		return err
	}
	var today int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM signups WHERE at >= ?`, s.now().Add(-24*time.Hour).Unix()).Scan(&today); err != nil {
		return err
	}
	if today >= signupPerDay {
		return ErrSignupLimit
	}
	return nil
}

// Signup inscrit un créateur et renvoie son code d'activation, à envoyer à SON adresse : la recevoir prouve
// qu'elle est à lui. Une adresse déjà utilisée par un compte actif, client ou révoqué ne renvoie rien
// (ok = false) : l'appelant répond la même chose dans tous les cas, pour ne rien révéler.
func (s *Store) Signup(ctx context.Context, email string, role Role) (token string, ok bool, err error) {
	if role == RoleClient {
		return "", false, errors.New("un compte client est toujours créé par l'administrateur")
	}
	addr, err := normalizeEmail(email)
	if err != nil {
		return "", false, err
	}
	now := s.now()
	// Inscriptions jamais activées : oubliées une fois le code périmé.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM accounts WHERE role = 'createur' AND public_key IS NULL AND revoked_at IS NULL AND enrol_expires < ?`,
		now.Format(time.RFC3339)); err != nil {
		return "", false, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM signups WHERE at < ?`, now.Add(-24*time.Hour).Unix()); err != nil {
		return "", false, err
	}
	var today, recent int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(email = ? AND at > ?), 0) FROM signups`,
		addr, now.Add(-signupCooldown).Unix()).Scan(&today, &recent); err != nil {
		return "", false, err
	}
	if today >= signupPerDay {
		return "", false, ErrSignupLimit
	}
	if recent > 0 {
		return "", false, nil
	}
	// Noté dans tous les cas, adresse connue ou non : même travail, même limite.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO signups (email, at) VALUES (?, ?)`, addr, now.Unix()); err != nil {
		return "", false, err
	}
	token, err = s.insertAccount(ctx, addr, "", role)
	if errors.Is(err, ErrAccountExists) {
		token, ok, err = s.renewSignup(ctx, addr, role)
		if err != nil || !ok {
			return "", false, err
		}
	} else if err != nil {
		return "", false, err
	}
	return token, true, nil
}

// renewSignup redonne un code à un créateur qui n'a pas encore de clé. Jamais à un compte déjà activé :
// recevoir ses emails ne suffit pas à remplacer sa clé.
func (s *Store) renewSignup(ctx context.Context, addr string, role Role) (string, bool, error) {
	token, err := newEnrolToken()
	if err != nil {
		return "", false, err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE accounts SET enrol_hash = ?, enrol_expires = ? WHERE email = ? AND role = ? AND public_key IS NULL
		 AND revoked_at IS NULL AND generation = 0`,
		hashToken(token), s.now().Add(EnrolTokenTTL).Format(time.RFC3339), addr, string(role))
	if err != nil {
		return "", false, err
	}
	n, _ := res.RowsAffected()
	return token, n == 1, nil
}

// Activated renvoie le nombre de comptes qui ont une clé (copie locale : le premier en est le propriétaire).
func (s *Store) Activated(ctx context.Context) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE public_key IS NOT NULL`).Scan(&n)
	return n, err
}

// DeleteCreator efface un compte d'essai, sa connexion GitHub et ses sessions. Jamais un client ni un administrateur.
func (s *Store) DeleteCreator(ctx context.Context, email string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE email = ? AND role = 'createur'`, email)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE email = ?`, email); err != nil {
		return err
	}
	return s.DeleteGitHub(ctx, email)
}
