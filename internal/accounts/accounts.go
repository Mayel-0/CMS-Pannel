// Package accounts gère les comptes du panel (SQLite) et la connexion par clé Ed25519.
//
// Les comptes sont créés uniquement par Maël (commande CLI) : aucune inscription.
// Le serveur ne stocke que la clé publique : la clé privée reste sur le PC de Maël
// (dossier 06_Cles-Clients), jamais sur le serveur.
package accounts

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pilote SQLite en Go pur
)

// ErrInvalidCredentials est l'unique erreur de connexion : message générique,
// pour ne révéler ni l'existence d'un compte ni la raison du refus.
var ErrInvalidCredentials = errors.New("identifiants invalides")

// ErrAccountExists : un compte existe déjà pour cet email.
var ErrAccountExists = errors.New("un compte existe déjà pour cet email")

// ErrBadEmail : adresse refusée (forme invalide ou piégeuse).
var ErrBadEmail = errors.New("email invalide")

// ErrNotFound : aucun compte pour cet email (usage CLI, jamais exposé au client).
var ErrNotFound = errors.New("compte introuvable")

const schema = `
CREATE TABLE IF NOT EXISTS accounts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	email        TEXT NOT NULL UNIQUE,
	site_id      TEXT NOT NULL,
	enrol_hash   TEXT,
	public_key   BLOB UNIQUE,
	revoked_at   TEXT,
	created_at   TEXT NOT NULL,
	enrol_expires TEXT,
	generation   INTEGER NOT NULL DEFAULT 0
);`

// EnrolTokenTTL est la durée de vie d'un jeton d'enrôlement.
const EnrolTokenTTL = 72 * time.Hour

// Account est un compte client, lié à un seul site.
type Account struct {
	ID         int64
	Email      string
	SiteID     string
	Generation int64 // change à chaque réémission : invalide les sessions en cours
	Role       Role
}

// Store ouvre la base des comptes.
type Store struct {
	db         *sql.DB
	now        func() time.Time
	challenges *challenges
}

// Open ouvre (et crée si besoin) la base SQLite des comptes.
func Open(path string) (*Store, error) {
	// secure_delete : ce qui est effacé (codes, jetons, comptes) l'est vraiment du fichier, donc aussi des copies.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("création du schéma : %w", err)
	}
	if err := dropPrivateKeyColumn(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := addMissingColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := createSessions(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := createStudio(db); err != nil {
		db.Close()
		return nil, err
	}
	// Lisible par le panel seul : la base contient les adresses des comptes et les jetons GitHub (chiffrés).
	if path != "" && !strings.HasPrefix(path, ":") {
		if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			db.Close()
			return nil, fmt.Errorf("droits de la base : %w", err)
		}
	}
	now := func() time.Time { return time.Now().UTC() }
	return &Store{db: db, now: now, challenges: newChallenges(func() time.Time { return now() })}, nil
}

// dropPrivateKeyColumn supprime, sur une base créée avant ce choix, la colonne
// qui conservait les clés privées (les valeurs sont effacées avec la colonne).
func dropPrivateKeyColumn(db *sql.DB) error {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('accounts') WHERE name = 'private_key'`).Scan(&n)
	if err != nil {
		return fmt.Errorf("lecture du schéma : %w", err)
	}
	if n == 0 {
		return nil
	}
	if _, err := db.Exec(`ALTER TABLE accounts DROP COLUMN private_key`); err != nil {
		return fmt.Errorf("suppression de la colonne private_key : %w", err)
	}
	return nil
}

// addMissingColumns met à niveau une base créée avant la réémission de jeton.
func addMissingColumns(db *sql.DB) error {
	for _, c := range []struct{ name, ddl string }{
		{"enrol_expires", "TEXT"},
		{"generation", "INTEGER NOT NULL DEFAULT 0"},
		{"role", "TEXT NOT NULL DEFAULT 'client'"}, // comptes d'avant la v1.5 : tous des clients
		{"last_login", "TEXT"},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('accounts') WHERE name = ?`, c.name).Scan(&n); err != nil {
			return fmt.Errorf("lecture du schéma : %w", err)
		}
		if n > 0 {
			continue
		}
		if _, err := db.Exec(`ALTER TABLE accounts ADD COLUMN ` + c.name + ` ` + c.ddl); err != nil {
			return fmt.Errorf("ajout de la colonne %s : %w", c.name, err)
		}
	}
	return nil
}

// Close ferme la base.
func (s *Store) Close() error { return s.db.Close() }

// plainEmail refuse les formes légales mais piégeuses (« "a b"@x.fr », espaces, chevrons) : l'adresse finit dans
// des emails, des messages de commit et des écrans.
var plainEmail = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]{1,64}@[A-Za-z0-9](?:[A-Za-z0-9.-]{0,250}[A-Za-z0-9])?$`)

func normalizeEmail(email string) (string, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return "", fmt.Errorf("%w : %v", ErrBadEmail, err)
	}
	if !plainEmail.MatchString(addr.Address) {
		return "", ErrBadEmail
	}
	return strings.ToLower(addr.Address), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateAccount crée un compte lié à un site et renvoie un jeton d'enrôlement à
// usage unique, à remettre au client : il sert à importer sa paire de clés.
// Seul le hachage du jeton est stocké.
func (s *Store) CreateAccount(ctx context.Context, email, siteID string) (string, error) {
	if strings.TrimSpace(siteID) == "" {
		return "", errors.New("identifiant de site manquant")
	}
	return s.insertAccount(ctx, email, siteID, RoleClient)
}

func (s *Store) insertAccount(ctx context.Context, email, siteID string, role Role) (string, error) {
	addr, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	token, err := newEnrolToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO accounts (email, site_id, enrol_hash, enrol_expires, created_at, role) VALUES (?, ?, ?, ?, ?, ?)`,
		addr, siteID, hashToken(token), now.Add(EnrolTokenTTL).Format(time.RFC3339), now.Format(time.RFC3339), string(role))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return "", ErrAccountExists
		}
		return "", fmt.Errorf("création du compte : %w", err)
	}
	return token, nil
}

func newEnrolToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Reissue ré-enrôle un compte (révoqué, clé perdue ou compromise) : l'ancienne
// clé publique est effacée, les sessions en cours sont invalidées (génération
// incrémentée) et un nouveau jeton à usage unique, limité dans le temps, est
// renvoyé. Le compte reste lié à son site.
func (s *Store) Reissue(ctx context.Context, email string) (string, error) {
	addr, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	token, err := newEnrolToken()
	if err != nil {
		return "", err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE accounts SET public_key = NULL, revoked_at = NULL, enrol_hash = ?, enrol_expires = ?,
		 generation = generation + 1 WHERE email = ?`,
		hashToken(token), s.now().Add(EnrolTokenTTL).Format(time.RFC3339), addr)
	if err != nil {
		return "", fmt.Errorf("réémission : %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrNotFound
	}
	return token, nil
}

// StillValid dit si une session ouverte avec cette génération reste valable :
// compte présent, non révoqué, non réémis depuis.
func (s *Store) StillValid(ctx context.Context, email string, generation int64) bool {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM accounts WHERE email = ? AND revoked_at IS NULL
		 AND public_key IS NOT NULL AND generation = ?`, email, generation).Scan(&n)
	return err == nil && n == 1
}

// ImportPublicKey enregistre la clé publique du client à la première connexion.
// Elle exige le jeton d'enrôlement et ne marche qu'une fois. La clé privée n'est
// jamais reçue. Un mauvais jeton renvoie ErrInvalidCredentials.
func (s *Store) ImportPublicKey(ctx context.Context, email, token string, pubPEM []byte) error {
	addr, err := normalizeEmail(email)
	if err != nil {
		return ErrInvalidCredentials
	}
	pub, err := parsePublicKey(pubPEM)
	if err != nil {
		return err
	}

	var enrolHash, expires sql.NullString
	var id int64
	err = s.db.QueryRowContext(ctx,
		`SELECT id, enrol_hash, enrol_expires FROM accounts WHERE email = ? AND public_key IS NULL AND revoked_at IS NULL`, addr).
		Scan(&id, &enrolHash, &expires)
	if err != nil || !enrolHash.Valid ||
		subtle.ConstantTimeCompare([]byte(enrolHash.String), []byte(hashToken(token))) != 1 {
		return ErrInvalidCredentials
	}
	if exp, perr := time.Parse(time.RFC3339, expires.String); expires.Valid && (perr != nil || !s.now().Before(exp)) {
		return ErrInvalidCredentials // jeton expiré
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE accounts SET public_key = ?, enrol_hash = NULL WHERE id = ? AND public_key IS NULL`,
		[]byte(pub), id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrInvalidCredentials // clé déjà utilisée par un autre compte
		}
		return fmt.Errorf("import de la clé publique : %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrInvalidCredentials
	}
	return nil
}

// Revoke révoque le compte : sa clé ne permet plus de se connecter.
func (s *Store) Revoke(ctx context.Context, email string) error {
	addr, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE accounts SET revoked_at = ? WHERE email = ? AND revoked_at IS NULL`,
		s.now().Format(time.RFC3339), addr)
	if err != nil {
		return fmt.Errorf("révocation : %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// Challenge renvoie un défi à signer. La réponse est la même que le compte
// existe ou non.
func (s *Store) Challenge(email string) (string, error) {
	addr, err := normalizeEmail(email)
	if err != nil {
		addr = "" // défi inutilisable, mais réponse identique
	}
	return s.challenges.issue(addr)
}

// SignedMessage est le message que le client doit signer pour un défi donné.
func SignedMessage(nonce string) []byte { return []byte(loginContext + nonce) }

// cleLeurre : clé publique dont personne n'a la clé privée.
var cleLeurre = func() ed25519.PublicKey {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return pub
}()

// Authenticate vérifie la signature du défi avec la clé publique du compte.
// Toute cause d'échec (compte inconnu, révoqué, défi périmé ou rejoué, mauvaise
// signature, clé d'un autre compte) renvoie la même ErrInvalidCredentials.
func (s *Store) Authenticate(ctx context.Context, email, nonce string, signature []byte) (Account, error) {
	addr, err := normalizeEmail(email)
	if err != nil || !s.challenges.consume(nonce, addr) {
		return Account{}, ErrInvalidCredentials
	}
	var acc Account
	var pub []byte
	err = s.db.QueryRowContext(ctx,
		`SELECT id, email, site_id, public_key, generation, role FROM accounts
		 WHERE email = ? AND revoked_at IS NULL AND public_key IS NOT NULL`, addr).
		Scan(&acc.ID, &acc.Email, &acc.SiteID, &pub, &acc.Generation, &acc.Role)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		// Même calcul que pour un vrai compte : la durée de la réponse ne dit pas si l'adresse existe.
		_ = ed25519.Verify(cleLeurre, SignedMessage(nonce), signature)
		return Account{}, ErrInvalidCredentials
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), SignedMessage(nonce), signature) {
		return Account{}, ErrInvalidCredentials
	}
	return acc, nil
}
