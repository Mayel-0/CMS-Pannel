// Package auth gère la seconde étape de connexion (code à 6 chiffres par email),
// les sessions de 8 h, le jeton CSRF et le blocage après trois essais ratés.
//
// L'état est gardé en mémoire : un redémarrage du panel déconnecte tout le monde
// et lève les blocages en cours.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"
)

const (
	codeTTL     = 10 * time.Minute
	maxAttempts = 3
	lockout     = 15 * time.Minute
	sessionTTL  = 8 * time.Hour
)

// ErrBadCode : code faux, expiré ou inconnu (message unique, rien n'est révélé).
var ErrBadCode = errors.New("code invalide")

// ErrLocked : trop d'essais ratés, le compte est bloqué quelques minutes.
var ErrLocked = errors.New("compte temporairement bloqué")

// Mailer envoie un email texte.
type Mailer interface {
	Send(to, subject, body string) error
}

// Identity est le compte authentifié par sa clé. Le site vient d'ici, jamais de la requête.
type Identity struct {
	Email      string
	SiteID     string
	Generation int64 // génération du compte à la connexion (voir Service.SetValidator)
}

// Session est une session ouverte. Token va dans le cookie, CSRF dans l'en-tête des écritures.
type Session struct {
	Identity Identity
	Token    string
	CSRF     string
	expires  time.Time
}

type pendingCode struct {
	identity Identity
	hash     []byte
	expires  time.Time
	attempts int
}

// Service garde les codes en attente, les blocages et les sessions.
type Service struct {
	mailer Mailer
	now    func() time.Time
	secret []byte // clé HMAC : un code de 6 chiffres haché seul se retrouve en 1 s

	valid func(Identity) bool // nil = aucune vérification (tests)

	mu       sync.Mutex
	pending  map[string]*pendingCode
	lockedTo map[string]time.Time // email -> fin du blocage
	sessions map[string]Session   // empreinte du jeton -> session
}

// NewService crée un service. now sert aux tests ; nil = horloge réelle.
func NewService(m Mailer, now func() time.Time) (*Service, error) {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	return &Service{
		mailer: m, now: now, secret: secret,
		pending:  map[string]*pendingCode{},
		lockedTo: map[string]time.Time{},
		sessions: map[string]Session{},
	}, nil
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (s *Service) mac(v string) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(v))
	return h.Sum(nil)
}

// SetValidator branche un contrôle appliqué à chaque requête et à chaque code :
// une session ou un code dont le compte a été révoqué ou réémis est refusé.
func (s *Service) SetValidator(f func(Identity) bool) { s.valid = f }

func (s *Service) stillValid(id Identity) bool { return s.valid == nil || s.valid(id) }

// StartCode envoie un code à 6 chiffres et renvoie l'identifiant de l'attente.
// À appeler seulement après la vérification de la clé.
func (s *Service) StartCode(id Identity) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	pendingID, err := randomToken()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	now := s.now()
	if now.Before(s.lockedTo[id.Email]) {
		s.mu.Unlock()
		return "", ErrLocked
	}
	s.purge(now)
	for k, p := range s.pending { // un seul code valide par compte
		if p.identity.Email == id.Email {
			delete(s.pending, k)
		}
	}
	s.pending[pendingID] = &pendingCode{identity: id, hash: s.mac(code), expires: now.Add(codeTTL)}
	s.mu.Unlock()

	body := fmt.Sprintf("Votre code de connexion : %s\n\nIl est valable 10 minutes. "+
		"Si vous n'êtes pas à l'origine de cette connexion, ignorez ce message.\n", code)
	if err := s.mailer.Send(id.Email, "Votre code de connexion", body); err != nil {
		s.mu.Lock()
		delete(s.pending, pendingID)
		s.mu.Unlock()
		return "", fmt.Errorf("envoi du code : %w", err)
	}
	return pendingID, nil
}

// VerifyCode contrôle le code et ouvre la session. Le 3e échec bloque le compte 15 min.
func (s *Service) VerifyCode(pendingID, code string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	p, ok := s.pending[pendingID]
	if !ok || now.After(p.expires) || !s.stillValid(p.identity) {
		delete(s.pending, pendingID)
		return Session{}, ErrBadCode
	}
	if now.Before(s.lockedTo[p.identity.Email]) {
		return Session{}, ErrLocked
	}
	if !hmac.Equal(p.hash, s.mac(code)) {
		p.attempts++
		if p.attempts >= maxAttempts {
			delete(s.pending, pendingID)
			s.lockedTo[p.identity.Email] = now.Add(lockout)
			return Session{}, ErrLocked
		}
		return Session{}, ErrBadCode
	}
	delete(s.pending, pendingID) // usage unique
	return s.openSession(p.identity, now)
}

func (s *Service) openSession(id Identity, now time.Time) (Session, error) {
	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	sess := Session{Identity: id, Token: token, CSRF: csrf, expires: now.Add(sessionTTL)}
	s.sessions[string(s.mac(token))] = sess
	return sess, nil
}

// Session renvoie la session liée à ce jeton de cookie, si elle est encore valide.
func (s *Service) Session(token string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(s.mac(token))
	sess, ok := s.sessions[key]
	if !ok {
		return Session{}, false
	}
	if s.now().After(sess.expires) || !s.stillValid(sess.Identity) {
		delete(s.sessions, key)
		return Session{}, false
	}
	return sess, true
}

// Logout invalide la session.
func (s *Service) Logout(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, string(s.mac(token)))
}

// purge retire codes, blocages et sessions périmés. Le verrou doit être pris.
func (s *Service) purge(now time.Time) {
	for k, p := range s.pending {
		if now.After(p.expires) {
			delete(s.pending, k)
		}
	}
	for k, t := range s.lockedTo {
		if now.After(t) {
			delete(s.lockedTo, k)
		}
	}
	for k, sess := range s.sessions {
		if now.After(sess.expires) {
			delete(s.sessions, k)
		}
	}
}
