package accounts

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type keyPair struct {
	pub []byte
	key ed25519.PrivateKey
}

func newKeyPair(t *testing.T) keyPair {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, _ := x509.MarshalPKIXPublicKey(pub)
	return keyPair{
		pub: pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}),
		key: priv,
	}
}

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// enrolled crée un compte et importe sa paire de clés.
func enrolled(t *testing.T, s *Store, email, site string) keyPair {
	t.Helper()
	ctx := context.Background()
	token, err := s.CreateAccount(ctx, email, site)
	if err != nil {
		t.Fatal(err)
	}
	kp := newKeyPair(t)
	if err := s.ImportPublicKey(ctx, email, token, kp.pub); err != nil {
		t.Fatal(err)
	}
	return kp
}

func login(t *testing.T, s *Store, email string, key ed25519.PrivateKey) (Account, error) {
	t.Helper()
	nonce, err := s.Challenge(email)
	if err != nil {
		t.Fatal(err)
	}
	return s.Authenticate(context.Background(), email, nonce, ed25519.Sign(key, SignedMessage(nonce)))
}

func TestImportThenLoginSucceeds(t *testing.T) {
	s := openTemp(t)
	kp := enrolled(t, s, "Client@Example.com", "krusty")

	acc, err := login(t, s, "client@example.com", kp.key)
	if err != nil {
		t.Fatalf("connexion refusée : %v", err)
	}
	if acc.SiteID != "krusty" || acc.Email != "client@example.com" {
		t.Fatalf("compte inattendu : %+v", acc)
	}
}

func TestLoginWithAnotherAccountsKeyFails(t *testing.T) {
	s := openTemp(t)
	enrolled(t, s, "a@example.com", "site-a")
	other := enrolled(t, s, "b@example.com", "site-b")

	if _, err := login(t, s, "a@example.com", other.key); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("attendu ErrInvalidCredentials, obtenu %v", err)
	}
}

func TestRevokedKeyIsRefused(t *testing.T) {
	s := openTemp(t)
	kp := enrolled(t, s, "a@example.com", "site-a")
	if err := s.Revoke(context.Background(), "a@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := login(t, s, "a@example.com", kp.key); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("attendu ErrInvalidCredentials, obtenu %v", err)
	}
}

func TestUnknownAccountGivesSameGenericError(t *testing.T) {
	s := openTemp(t)
	kp := newKeyPair(t)
	if _, err := login(t, s, "nobody@example.com", kp.key); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("attendu ErrInvalidCredentials, obtenu %v", err)
	}
}

func TestChallengeIsSingleUse(t *testing.T) {
	s := openTemp(t)
	kp := enrolled(t, s, "a@example.com", "site-a")
	nonce, _ := s.Challenge("a@example.com")
	sig := ed25519.Sign(kp.key, SignedMessage(nonce))
	if _, err := s.Authenticate(context.Background(), "a@example.com", nonce, sig); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(context.Background(), "a@example.com", nonce, sig); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("rejeu accepté : %v", err)
	}
}

func TestExpiredChallengeIsRefused(t *testing.T) {
	s := openTemp(t)
	kp := enrolled(t, s, "a@example.com", "site-a")
	base := time.Now()
	s.challenges.now = func() time.Time { return base }
	nonce, _ := s.Challenge("a@example.com")
	s.challenges.now = func() time.Time { return base.Add(challengeTTL + time.Second) }
	_, err := s.Authenticate(context.Background(), "a@example.com", nonce, ed25519.Sign(kp.key, SignedMessage(nonce)))
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("défi expiré accepté : %v", err)
	}
}

func TestChallengeForAnotherEmailIsRefused(t *testing.T) {
	s := openTemp(t)
	kp := enrolled(t, s, "a@example.com", "site-a")
	enrolled(t, s, "b@example.com", "site-b")
	nonce, _ := s.Challenge("b@example.com")
	_, err := s.Authenticate(context.Background(), "a@example.com", nonce, ed25519.Sign(kp.key, SignedMessage(nonce)))
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("défi d'un autre compte accepté : %v", err)
	}
}

func TestImportRequiresValidTokenAndWorksOnce(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	token, _ := s.CreateAccount(ctx, "a@example.com", "site-a")
	kp := newKeyPair(t)

	if err := s.ImportPublicKey(ctx, "a@example.com", "mauvais-jeton", kp.pub); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("jeton invalide accepté : %v", err)
	}
	if err := s.ImportPublicKey(ctx, "a@example.com", token, kp.pub); err != nil {
		t.Fatal(err)
	}
	second := newKeyPair(t)
	if err := s.ImportPublicKey(ctx, "a@example.com", token, second.pub); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("second import accepté : %v", err)
	}
}

func TestImportRejectsMalformedPublicKey(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	token, _ := s.CreateAccount(ctx, "a@example.com", "site-a")

	if err := s.ImportPublicKey(ctx, "a@example.com", token, []byte("pas une clé")); err == nil {
		t.Fatal("clé publique malformée acceptée")
	}
}

func TestOpenDropsLegacyPrivateKeyColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(schema, "public_key   BLOB UNIQUE,", "public_key   BLOB UNIQUE,\n\tprivate_key  BLOB,", 1)
	if _, err := db.Exec(legacy); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('accounts') WHERE name = 'private_key'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("colonne private_key toujours présente (n=%d, err=%v)", n, err)
	}
}

func TestSamePublicKeyCannotBelongToTwoAccounts(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	kp := enrolled(t, s, "a@example.com", "site-a")
	token, _ := s.CreateAccount(ctx, "b@example.com", "site-b")
	if err := s.ImportPublicKey(ctx, "b@example.com", token, kp.pub); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("clé partagée acceptée : %v", err)
	}
}

func TestCreateAccountRejectsDuplicateAndBadInput(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if _, err := s.CreateAccount(ctx, "a@example.com", "site-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "A@example.com", "site-b"); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("doublon accepté : %v", err)
	}
	if _, err := s.CreateAccount(ctx, "pas-un-email", "site-a"); err == nil {
		t.Fatal("email invalide accepté")
	}
	if _, err := s.CreateAccount(ctx, "c@example.com", " "); err == nil {
		t.Fatal("site vide accepté")
	}
}

func TestAccountPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	kp := enrolled(t, s, "a@example.com", "site-a")
	s.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if _, err := login(t, s2, "a@example.com", kp.key); err != nil {
		t.Fatalf("connexion après réouverture : %v", err)
	}
}

func TestReissuedAccountRefusesOldKeyAndOldSession(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	old := enrolled(t, s, "a@example.com", "site-a")
	acc, err := login(t, s, "a@example.com", old.key)
	if err != nil {
		t.Fatal(err)
	}
	if !s.StillValid(ctx, acc.Email, acc.Generation) {
		t.Fatal("session valide refusée avant la réémission")
	}

	token, err := s.Reissue(ctx, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := login(t, s, "a@example.com", old.key); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("ancienne clé acceptée : %v", err)
	}
	if s.StillValid(ctx, acc.Email, acc.Generation) {
		t.Fatal("ancienne session toujours valide")
	}

	fresh := newKeyPair(t)
	if err := s.ImportPublicKey(ctx, "a@example.com", token, fresh.pub); err != nil {
		t.Fatalf("ré-enrôlement refusé : %v", err)
	}
	got, err := login(t, s, "a@example.com", fresh.key)
	if err != nil || got.SiteID != "site-a" {
		t.Fatalf("nouvelle clé refusée ou site changé : %+v %v", got, err)
	}
}

func TestReissueAfterRevokeReopensAccountOnSameSite(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	enrolled(t, s, "a@example.com", "site-a")
	if err := s.Revoke(ctx, "a@example.com"); err != nil {
		t.Fatal(err)
	}
	token, err := s.Reissue(ctx, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ImportPublicKey(ctx, "a@example.com", token, newKeyPair(t).pub); err != nil {
		t.Fatalf("compte révoqué non ré-enrôlable : %v", err)
	}
}

func TestReissueUnknownAccountIsNotFound(t *testing.T) {
	if _, err := openTemp(t).Reissue(context.Background(), "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("attendu ErrNotFound, obtenu %v", err)
	}
}

func TestReissuedTokenIsSingleUseAndExpires(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	enrolled(t, s, "a@example.com", "site-a")

	token, _ := s.Reissue(ctx, "a@example.com")
	if err := s.ImportPublicKey(ctx, "a@example.com", token, newKeyPair(t).pub); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportPublicKey(ctx, "a@example.com", token, newKeyPair(t).pub); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("jeton réutilisé : %v", err)
	}

	expired, _ := s.Reissue(ctx, "a@example.com")
	now := s.now()
	s.now = func() time.Time { return now.Add(EnrolTokenTTL + time.Minute) }
	if err := s.ImportPublicKey(ctx, "a@example.com", expired, newKeyPair(t).pub); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("jeton expiré accepté : %v", err)
	}
}

func TestOpenUpgradesLegacyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.db")
	db, _ := sql.Open("sqlite", path)
	db.Exec(`CREATE TABLE accounts (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE,
		site_id TEXT NOT NULL, enrol_hash TEXT, public_key BLOB UNIQUE, revoked_at TEXT, created_at TEXT NOT NULL)`)
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateAccount(context.Background(), "a@example.com", "site-a"); err != nil {
		t.Fatalf("base ancienne non mise à niveau : %v", err)
	}
}
