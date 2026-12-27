package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/accounts"
	"github.com/Mayel-0/CMS-Pannel/internal/auth"
)

// keyAuth adapte accounts.Store à auth.KeyAuthenticator.
type keyAuth struct{ *accounts.Store }

func (k keyAuth) Authenticate(ctx context.Context, email, nonce string, sig []byte) (auth.Identity, error) {
	acc, err := k.Store.Authenticate(ctx, email, nonce, sig)
	if err != nil {
		return auth.Identity{}, err
	}
	return auth.Identity{Email: acc.Email, SiteID: acc.SiteID, Generation: acc.Generation}, nil
}

// sessionStore adapte accounts.Store à auth.SessionStore (sessions gardées entre deux démarrages).
type sessionStore struct{ *accounts.Store }

func (s sessionStore) PutSession(key string, sess auth.StoredSession) error {
	id := sess.Identity
	if err := s.TouchLogin(context.Background(), id.Email); err != nil {
		log.Printf("dernière connexion : %v", err)
	}
	return s.Store.PutSession(context.Background(), key,
		accounts.Session{Email: id.Email, SiteID: id.SiteID, Generation: id.Generation, Expires: sess.Expires})
}

func (s sessionStore) DeleteSession(key string) error {
	return s.Store.DeleteSession(context.Background(), key)
}

func (s sessionStore) ActiveSessions(now time.Time) (map[string]auth.StoredSession, error) {
	rows, err := s.Store.ActiveSessions(context.Background(), now)
	if err != nil {
		return nil, err
	}
	out := make(map[string]auth.StoredSession, len(rows))
	for key, r := range rows {
		out[key] = auth.StoredSession{
			Identity: auth.Identity{Email: r.Email, SiteID: r.SiteID, Generation: r.Generation},
			Expires:  r.Expires,
		}
	}
	return out, nil
}

// smtpFromEnv lit la config SMTP (CMS_SMTP_ADDR, _USER, _PASS, _FROM). Les
// secrets restent hors dépôt ; sans config, l'envoi échoue avec un message clair.
func smtpFromEnv() auth.SMTPMailer {
	m := auth.SMTPMailer{
		Addr:     os.Getenv("CMS_SMTP_ADDR"),
		Username: os.Getenv("CMS_SMTP_USER"),
		Password: os.Getenv("CMS_SMTP_PASS"),
		From:     os.Getenv("CMS_SMTP_FROM"),
	}
	if m.Addr == "" || m.From == "" {
		log.Print("attention : CMS_SMTP_ADDR / CMS_SMTP_FROM absents, aucun code ne pourra être envoyé")
	}
	return m
}
