// Package auth gère la seconde étape de connexion (code à 6 chiffres par email),
// les sessions de 8 h, le jeton CSRF et le blocage après trois essais ratés.
//
// Codes et blocages sont gardés en mémoire (un redémarrage lève les blocages en cours).
// Les sessions sont aussi écrites dans un SessionStore (voir SetStore) : un redémarrage
// du panel ne déconnecte plus personne.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"sync"
	"time"
)

const (
	codeTTL     = 10 * time.Minute
	maxAttempts = 3
	lockout     = 15 * time.Minute
	sessionTTL  = 8 * time.Hour
	// confirmTTL : après un code, les actions sensibles (comptes, clés) restent permises ce temps-là.
	confirmTTL  = 15 * time.Minute
	confirmGap  = 20 * time.Second // entre deux codes de confirmation demandés depuis une session
	maxCodes    = 10               // codes de connexion par compte et par heure : l'envoi d'emails n'est pas illimité
	codeWindow  = time.Hour
	maxSessions = 10 // sessions ouvertes par compte : la plus ancienne se ferme
)

// ErrBadCode : code faux, expiré ou inconnu (message unique, rien n'est révélé).
var ErrBadCode = errors.New("code invalide")

// ErrLocked : trop d'essais ratés, le compte est bloqué quelques minutes.
var ErrLocked = errors.New("compte temporairement bloqué")

// ErrTooSoon : un code vient déjà d'être envoyé.
var ErrTooSoon = errors.New("code déjà envoyé")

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

// StoredSession est ce qui est écrit hors mémoire : ni le jeton, ni le jeton CSRF.
type StoredSession struct {
	Identity Identity
	Expires  time.Time
}

// SessionStore garde les sessions entre deux démarrages. La clé est l'empreinte SHA-256 du jeton :
// une copie de la base ne permet pas d'ouvrir une session.
type SessionStore interface {
	PutSession(key string, s StoredSession) error
	DeleteSession(key string) error
	ActiveSessions(now time.Time) (map[string]StoredSession, error)
}

// Usages d'un code : celui d'une connexion ne confirme pas une action, et inversement.
const (
	usageLogin   = "connexion"
	usageConfirm = "confirmation"
)

type pendingCode struct {
	usage    string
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
	store SessionStore        // nil = sessions en mémoire seulement

	mu       sync.Mutex
	pending  map[string]*pendingCode
	lockedTo map[string]time.Time     // email -> fin du blocage
	sessions map[string]StoredSession // empreinte du jeton (sessionKey) -> session
	confirms map[string]time.Time     // empreinte du jeton -> dernier code saisi (mémoire seulement)
	devices  map[string]time.Time     // empreinte du jeton -> dernière preuve de l'appareil (mémoire seulement)
	asked    map[string]time.Time     // email -> dernière demande de confirmation
	sent     map[string][]time.Time   // email -> codes envoyés depuis codeWindow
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
		sessions: map[string]StoredSession{},
		confirms: map[string]time.Time{},
		devices:  map[string]time.Time{},
		asked:    map[string]time.Time{},
		sent:     map[string][]time.Time{},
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

// sessionKey : empreinte du jeton de session. Le jeton fait 256 bits aléatoires, un SHA-256 simple
// suffit et reste le même d'un démarrage à l'autre (contrairement à mac, dont la clé change).
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// csrfOf dérive le jeton CSRF du jeton de session : rien de plus à stocker, et le connaître
// ne permet pas de retrouver le jeton de session.
func csrfOf(token string) string {
	h := hmac.New(sha256.New, []byte(token))
	h.Write([]byte("csrf"))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// SetStore branche le stockage des sessions et recharge celles encore valides.
// À appeler au démarrage, avant de servir des requêtes.
func (s *Service) SetStore(st SessionStore) error {
	active, err := st.ActiveSessions(s.now())
	if err != nil {
		return fmt.Errorf("lecture des sessions : %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store = st
	for k, sess := range active {
		s.sessions[k] = sess
	}
	return nil
}

// forget retire une session de la mémoire et du stockage. Le verrou doit être pris.
func (s *Service) forget(key string) {
	delete(s.sessions, key)
	delete(s.confirms, key)
	delete(s.devices, key)
	if s.store == nil {
		return
	}
	if err := s.store.DeleteSession(key); err != nil {
		log.Printf("auth : suppression de session : %v", err)
	}
}

// SetValidator branche un contrôle appliqué à chaque requête et à chaque code :
// une session ou un code dont le compte a été révoqué ou réémis est refusé.
func (s *Service) SetValidator(f func(Identity) bool) { s.valid = f }

func (s *Service) stillValid(id Identity) bool { return s.valid == nil || s.valid(id) }

// StartCode envoie un code à 6 chiffres et renvoie l'identifiant de l'attente.
// À appeler seulement après la vérification de la clé.
func (s *Service) StartCode(id Identity) (string, error) { return s.startCode(id, usageLogin) }

func (s *Service) startCode(id Identity, usage string) (string, error) {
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
	if len(s.sent[id.Email]) >= maxCodes {
		s.mu.Unlock()
		return "", ErrTooSoon
	}
	s.sent[id.Email] = append(s.sent[id.Email], now)
	for k, p := range s.pending { // un seul code valide par compte
		if p.identity.Email == id.Email {
			delete(s.pending, k)
		}
	}
	s.pending[pendingID] = &pendingCode{usage: usage, identity: id, hash: s.mac(code), expires: now.Add(codeTTL)}
	s.mu.Unlock()

	if usage == usageConfirm {
		return pendingID, s.sendCode(id.Email, pendingID, "Votre code de confirmation", fmt.Sprintf("Votre code de confirmation : %s\n\nIl autorise les actions sensibles (comptes, clés) pendant 15 minutes. "+
			"Si vous n'avez rien demandé, quelqu'un utilise votre session : changez votre clé.\n", code))
	}
	body := fmt.Sprintf("Votre code de connexion : %s\n\nIl est valable 10 minutes. "+
		"Si vous n'êtes pas à l'origine de cette connexion, ignorez ce message.\n", code)
	return pendingID, s.sendCode(id.Email, pendingID, "Votre code de connexion", body)
}

func (s *Service) sendCode(to, pendingID, subject, body string) error {
	if err := s.mailer.Send(to, subject, body); err != nil {
		s.mu.Lock()
		delete(s.pending, pendingID)
		s.mu.Unlock()
		return fmt.Errorf("envoi du code : %w", err)
	}
	return nil
}

// VerifyCode contrôle le code et ouvre la session. Le 3e échec bloque le compte 15 min.
func (s *Service) VerifyCode(pendingID, code string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	id, err := s.consume(pendingID, code, usageLogin, now)
	if err != nil {
		return Session{}, err
	}
	return s.openSession(id, now)
}

// StartConfirm envoie un code de confirmation à la personne connectée.
func (s *Service) StartConfirm(id Identity) (string, error) {
	s.mu.Lock()
	now := s.now()
	if now.Before(s.asked[id.Email].Add(confirmGap)) {
		s.mu.Unlock()
		return "", ErrTooSoon
	}
	s.asked[id.Email] = now
	s.mu.Unlock()
	return s.startCode(id, usageConfirm)
}

// Confirm vérifie le code et note la confirmation sur CETTE session seulement.
func (s *Service) Confirm(token, pendingID, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	key := sessionKey(token)
	sess, ok := s.sessions[key]
	if p := s.pending[pendingID]; !ok || p == nil || p.identity.Email != sess.Identity.Email {
		return ErrBadCode
	}
	if _, err := s.consume(pendingID, code, usageConfirm, now); err != nil {
		return err
	}
	s.confirms[key] = now
	return nil
}

// Confirmed dit si un code a été saisi récemment dans cette session (connexion comprise).
func (s *Service) Confirmed(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.confirms[sessionKey(token)]
	return ok && s.now().Before(at.Add(confirmTTL))
}

// ProveDevice note que cette session vient de prouver son appareil (package appareil), et change son jeton : une copie
// volée de l'ancien cookie s'éteint à chaque preuve, au lieu d'en profiter. La durée de la session ne change pas.
func (s *Service) ProveDevice(token string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ancien := sessionKey(token)
	sess, ok := s.sessions[ancien]
	if !ok {
		return Session{}, ErrBadCode
	}
	neuf, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	key := sessionKey(neuf)
	if s.store != nil {
		if err := s.store.PutSession(key, sess); err != nil {
			return Session{}, fmt.Errorf("enregistrement de la session : %w", err)
		}
	}
	s.sessions[key], s.devices[key] = sess, s.now()
	if at, ok := s.confirms[ancien]; ok {
		s.confirms[key] = at
	}
	s.forget(ancien)
	return Session{Identity: sess.Identity, Token: neuf, CSRF: csrfOf(neuf), expires: sess.Expires}, nil
}

// DeviceProven dit si l'appareil a été prouvé il y a moins de d dans cette session.
func (s *Service) DeviceProven(token string, d time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.devices[sessionKey(token)]
	return ok && s.now().Before(at.Add(d))
}

// consume contrôle un code à usage unique. Le verrou doit être pris.
func (s *Service) consume(pendingID, code, usage string, now time.Time) (Identity, error) {
	p, ok := s.pending[pendingID]
	if ok && p.usage != usage {
		return Identity{}, ErrBadCode
	}
	if !ok || now.After(p.expires) || !s.stillValid(p.identity) {
		delete(s.pending, pendingID)
		return Identity{}, ErrBadCode
	}
	if now.Before(s.lockedTo[p.identity.Email]) {
		return Identity{}, ErrLocked
	}
	if !hmac.Equal(p.hash, s.mac(code)) {
		p.attempts++
		if p.attempts >= maxAttempts {
			delete(s.pending, pendingID)
			s.lockedTo[p.identity.Email] = now.Add(lockout)
			return Identity{}, ErrLocked
		}
		return Identity{}, ErrBadCode
	}
	delete(s.pending, pendingID) // usage unique
	return p.identity, nil
}

func (s *Service) openSession(id Identity, now time.Time) (Session, error) {
	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	stored := StoredSession{Identity: id, Expires: now.Add(sessionTTL)}
	key := sessionKey(token)
	if s.store != nil {
		if err := s.store.PutSession(key, stored); err != nil {
			return Session{}, fmt.Errorf("enregistrement de la session : %w", err)
		}
	}
	s.closeOldest(id.Email)
	s.sessions[key] = stored
	s.confirms[key] = now
	return Session{Identity: id, Token: token, CSRF: csrfOf(token), expires: stored.Expires}, nil
}

// closeOldest garde au plus maxSessions sessions par compte. Le verrou doit être pris.
func (s *Service) closeOldest(email string) {
	n, oldest := 0, ""
	for k, sess := range s.sessions {
		if sess.Identity.Email != email {
			continue
		}
		if n++; oldest == "" || sess.Expires.Before(s.sessions[oldest].Expires) {
			oldest = k
		}
	}
	if n >= maxSessions {
		s.forget(oldest)
	}
}

// Session renvoie la session liée à ce jeton de cookie, si elle est encore valide.
func (s *Service) Session(token string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := sessionKey(token)
	sess, ok := s.sessions[key]
	if !ok {
		return Session{}, false
	}
	if s.now().After(sess.Expires) || !s.stillValid(sess.Identity) {
		s.forget(key)
		return Session{}, false
	}
	return Session{Identity: sess.Identity, Token: token, CSRF: csrfOf(token), expires: sess.Expires}, true
}

// Logout invalide la session.
func (s *Service) Logout(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget(sessionKey(token))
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
	for k, t := range s.asked {
		if now.After(t.Add(confirmGap)) {
			delete(s.asked, k)
		}
	}
	for k, l := range s.sent {
		for len(l) > 0 && now.After(l[0].Add(codeWindow)) {
			l = l[1:]
		}
		if s.sent[k] = l; len(l) == 0 {
			delete(s.sent, k)
		}
	}
	for k, sess := range s.sessions {
		if now.After(sess.Expires) {
			s.forget(k)
		}
	}
}
