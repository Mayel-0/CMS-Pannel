package auth

import (
	"errors"
	"testing"
	"time"
)

type muet struct{ n int }

func (m *muet) Send(_, _, _ string) error { m.n++; return nil }

func TestCodesParHeureLimites(t *testing.T) {
	now := time.Now()
	m := &muet{}
	s, _ := NewService(m, func() time.Time { return now })
	id := Identity{Email: "a@b.fr"}
	for range maxCodes {
		if _, err := s.StartCode(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.StartCode(id); !errors.Is(err, ErrTooSoon) || m.n != maxCodes {
		t.Fatalf("%v, %d emails", err, m.n)
	}
	if _, err := s.StartCode(Identity{Email: "autre@b.fr"}); err != nil {
		t.Errorf("un autre compte ne doit pas être gêné : %v", err)
	}
	now = now.Add(codeWindow + time.Minute)
	if _, err := s.StartCode(id); err != nil {
		t.Errorf("une heure après : %v", err)
	}
}

func TestSessionsParCompteLimitees(t *testing.T) {
	now := time.Now()
	s, _ := NewService(&muet{}, func() time.Time { return now })
	var toks []string
	for range maxSessions + 2 {
		now = now.Add(time.Second)
		sess, err := s.openSession(Identity{Email: "a@b.fr"}, now)
		if err != nil {
			t.Fatal(err)
		}
		toks = append(toks, sess.Token)
	}
	_, vieille := s.Session(toks[1])
	_, suivante := s.Session(toks[2])
	if vieille || !suivante || len(s.sessions) != maxSessions {
		t.Errorf("vieille %v, suivante %v, %d sessions", vieille, suivante, len(s.sessions))
	}
}
