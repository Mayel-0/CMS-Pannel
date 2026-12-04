package auth

import (
	"errors"
	"regexp"
	"testing"
	"time"
)

type fakeMailer struct {
	to, body string
	sent     int
}

func (m *fakeMailer) Send(to, _, body string) error {
	m.to, m.body = to, body
	m.sent++
	return nil
}

var codePattern = regexp.MustCompile(`\b\d{6}\b`)

func (m *fakeMailer) code(t *testing.T) string {
	t.Helper()
	c := codePattern.FindString(m.body)
	if c == "" {
		t.Fatalf("pas de code dans %q", m.body)
	}
	return c
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestService(t *testing.T) (*Service, *fakeMailer, *clock) {
	t.Helper()
	m := &fakeMailer{}
	c := &clock{t: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
	s, err := NewService(m, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s, m, c
}

var alice = Identity{Email: "alice@example.com", SiteID: "krusty"}

func TestVerifyCodeOpensSession(t *testing.T) {
	s, m, _ := newTestService(t)
	pending, err := s.StartCode(alice)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.VerifyCode(pending, m.code(t))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s.Session(sess.Token)
	if !ok || got.Identity != alice || sess.CSRF == "" {
		t.Fatalf("session invalide : %+v", got)
	}
}

func TestCodeIsSingleUse(t *testing.T) {
	s, m, _ := newTestService(t)
	pending, _ := s.StartCode(alice)
	code := m.code(t)
	if _, err := s.VerifyCode(pending, code); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyCode(pending, code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("rejeu accepté : %v", err)
	}
}

func TestCodeExpiresAfterTenMinutes(t *testing.T) {
	s, m, c := newTestService(t)
	pending, _ := s.StartCode(alice)
	c.t = c.t.Add(10*time.Minute + time.Second)
	if _, err := s.VerifyCode(pending, m.code(t)); !errors.Is(err, ErrBadCode) {
		t.Fatalf("code expiré accepté : %v", err)
	}
}

func TestFourthAttemptIsBlockedThenUnblockedAfter15Min(t *testing.T) {
	s, m, c := newTestService(t)
	pending, _ := s.StartCode(alice)
	good := m.code(t)
	wrong := "000000"
	if good == wrong {
		wrong = "111111"
	}
	for i := 0; i < 2; i++ {
		if _, err := s.VerifyCode(pending, wrong); !errors.Is(err, ErrBadCode) {
			t.Fatalf("essai %d : %v", i+1, err)
		}
	}
	if _, err := s.VerifyCode(pending, wrong); !errors.Is(err, ErrLocked) {
		t.Fatalf("3e échec doit bloquer : %v", err)
	}
	// Même le bon code est refusé, et aucun nouveau code n'est envoyé.
	if _, err := s.VerifyCode(pending, good); err == nil {
		t.Fatal("bon code accepté pendant le blocage")
	}
	sent := m.sent
	if _, err := s.StartCode(alice); !errors.Is(err, ErrLocked) || m.sent != sent {
		t.Fatalf("code renvoyé pendant le blocage : %v", err)
	}
	c.t = c.t.Add(15*time.Minute + time.Second)
	pending, err := s.StartCode(alice)
	if err != nil {
		t.Fatalf("pas débloqué après 15 min : %v", err)
	}
	if _, err := s.VerifyCode(pending, m.code(t)); err != nil {
		t.Fatal(err)
	}
}

func TestSessionExpiresAfterEightHours(t *testing.T) {
	s, m, c := newTestService(t)
	pending, _ := s.StartCode(alice)
	sess, _ := s.VerifyCode(pending, m.code(t))
	c.t = c.t.Add(8*time.Hour - time.Second)
	if _, ok := s.Session(sess.Token); !ok {
		t.Fatal("session expirée trop tôt")
	}
	c.t = c.t.Add(2 * time.Second)
	if _, ok := s.Session(sess.Token); ok {
		t.Fatal("session encore valide après 8 h")
	}
}

func TestLogoutInvalidatesSession(t *testing.T) {
	s, m, _ := newTestService(t)
	pending, _ := s.StartCode(alice)
	sess, _ := s.VerifyCode(pending, m.code(t))
	s.Logout(sess.Token)
	if _, ok := s.Session(sess.Token); ok {
		t.Fatal("session valide après déconnexion")
	}
}

func TestCodeIsNotStoredInClear(t *testing.T) {
	s, m, _ := newTestService(t)
	if _, err := s.StartCode(alice); err != nil {
		t.Fatal(err)
	}
	code := m.code(t)
	for _, p := range s.pending {
		if string(p.hash) == code || len(p.hash) != 32 {
			t.Fatal("code non haché")
		}
	}
}

func TestSessionAndPendingCodeDieWhenValidatorRefuses(t *testing.T) {
	s, m, _ := newTestService(t)
	valid := true
	s.SetValidator(func(Identity) bool { return valid })

	pending, _ := s.StartCode(alice)
	sess, err := s.VerifyCode(pending, m.code(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Session(sess.Token); !ok {
		t.Fatal("session refusée alors que le compte est valide")
	}
	pending, _ = s.StartCode(alice)
	valid = false
	if _, ok := s.Session(sess.Token); ok {
		t.Fatal("session toujours valide après réémission")
	}
	if _, err := s.VerifyCode(pending, m.code(t)); !errors.Is(err, ErrBadCode) {
		t.Fatalf("code accepté après réémission : %v", err)
	}
}
