package auth

import (
	"errors"
	"fmt"
	"net/mail"
	"net/smtp"
	"strings"
)

// SMTPMailer envoie les emails par SMTP (STARTTLS, exigé par smtp.PlainAuth hors localhost).
type SMTPMailer struct {
	Addr     string // hôte:port
	Username string
	Password string
	From     string // ex. « panel@mael-llado.com »
}

// Send envoie un email texte. Le destinataire est validé et nettoyé (pas d'injection d'en-tête).
func (m SMTPMailer) Send(to, subject, body string) error {
	if m.Addr == "" || m.From == "" {
		return errors.New("SMTP non configuré")
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(subject, "\r\n") {
		return errors.New("destinataire ou objet invalide")
	}
	host := m.Addr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	var auth smtp.Auth
	if m.Username != "" {
		auth = smtp.PlainAuth("", m.Username, m.Password, host)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\n"+
		"Content-Type: text/plain; charset=utf-8\r\n\r\n%s",
		m.From, rcpt.Address, subject, strings.ReplaceAll(body, "\n", "\r\n"))
	return smtp.SendMail(m.Addr, auth, m.From, []string{rcpt.Address}, []byte(msg))
}
