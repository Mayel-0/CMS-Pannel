package accounts

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// MAEL-450 : les sessions restent dans la base après fermeture et réouverture (redémarrage du panel).
func TestSessionsPersistAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	live := Session{Email: "a@example.com", SiteID: "krusty", Generation: 2, Expires: now.Add(time.Hour)}
	if err := s.PutSession(ctx, "k1", live); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSession(ctx, "old", Session{Email: "b@example.com", SiteID: "krusty", Expires: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.ActiveSessions(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["k1"] != live {
		t.Fatalf("sessions relues : %+v", got)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("session périmée non purgée : %d (%v)", n, err)
	}
	if err := s.DeleteSession(ctx, "k1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ActiveSessions(ctx, now); len(got) != 0 {
		t.Fatalf("session supprimée encore là : %+v", got)
	}
}
