package main

import (
	"context"
	"log"
	"os"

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
