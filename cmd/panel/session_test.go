package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
)

// L'adaptateur relit exactement ce qu'il a écrit (identité complète, génération comprise).
func TestSessionStoreRoundTrip(t *testing.T) {
	db, err := accounts.Open(filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := sessionStore{db}
	now := time.Now().UTC()
	in := auth.StoredSession{Identity: auth.Identity{Email: "a@example.com", SiteID: "krusty", Generation: 3}, Expires: now.Add(time.Hour)}
	if err := st.PutSession("k", in); err != nil {
		t.Fatal(err)
	}
	got, err := st.ActiveSessions(now)
	if err != nil || got["k"].Identity != in.Identity || !got["k"].Expires.Equal(in.Expires) {
		t.Fatalf("relu %+v, %v", got, err)
	}
}
