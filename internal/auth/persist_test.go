package auth

import (
	"testing"
	"time"
)

// memStore simule la base : ce qui survit à un redémarrage du panel.
type memStore struct{ rows map[string]StoredSession }

func (m *memStore) PutSession(key string, s StoredSession) error { m.rows[key] = s; return nil }
func (m *memStore) DeleteSession(key string) error               { delete(m.rows, key); return nil }
func (m *memStore) ActiveSessions(now time.Time) (map[string]StoredSession, error) {
	out := map[string]StoredSession{}
	for k, s := range m.rows {
		if now.Before(s.Expires) {
			out[k] = s
		}
	}
	return out, nil
}

func loginWith(t *testing.T, st SessionStore) (*Service, *clock, Session) {
	t.Helper()
	s, m, c := newTestService(t)
	if err := s.SetStore(st); err != nil {
		t.Fatal(err)
	}
	pending, err := s.StartCode(alice)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.VerifyCode(pending, m.code(t))
	if err != nil {
		t.Fatal(err)
	}
	return s, c, sess
}

func restart(t *testing.T, st SessionStore, c *clock) *Service {
	t.Helper()
	s, err := NewService(&fakeMailer{}, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetStore(st); err != nil {
		t.Fatal(err)
	}
	return s
}

// MAEL-450 : une mise en ligne (redémarrage) ne déconnecte plus le client.
func TestSessionSurvivesRestart(t *testing.T) {
	st := &memStore{rows: map[string]StoredSession{}}
	_, c, sess := loginWith(t, st)
	for key := range st.rows {
		if key == sess.Token {
			t.Fatal("le jeton est stocké en clair")
		}
	}

	s2 := restart(t, st, c)
	got, ok := s2.Session(sess.Token)
	if !ok || got.Identity != alice || got.CSRF != sess.CSRF {
		t.Fatalf("session perdue au redémarrage : %+v %v", got, ok)
	}

	s2.Logout(sess.Token)
	if _, ok := restart(t, st, c).Session(sess.Token); ok || len(st.rows) != 0 {
		t.Fatal("session déconnectée encore valide après redémarrage")
	}
}

func TestRestoredSessionStillExpiresAndChecksAccount(t *testing.T) {
	st := &memStore{rows: map[string]StoredSession{}}
	_, c, sess := loginWith(t, st)

	s2 := restart(t, st, c)
	s2.SetValidator(func(Identity) bool { return false }) // compte révoqué entre-temps
	if _, ok := s2.Session(sess.Token); ok || len(st.rows) != 0 {
		t.Fatal("session d'un compte révoqué acceptée")
	}

	_, c, sess = loginWith(t, st)
	c.t = c.t.Add(sessionTTL + time.Minute)
	if _, ok := restart(t, st, c).Session(sess.Token); ok {
		t.Fatal("session expirée restaurée")
	}
}
