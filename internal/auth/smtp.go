package auth

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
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
	return m.deliver(host, auth, rcpt.Address, []byte(msg))
}

const smtpTimeout = 15 * time.Second

// deliver : comme smtp.SendMail, mais borné dans le temps (un serveur muet ne garde pas de requête ouverte), et
// toujours chiffré dès qu'il y a un mot de passe à envoyer.
func (m SMTPMailer) deliver(host string, auth smtp.Auth, to string, msg []byte) error {
	conn, err := net.DialTimeout("tcp", m.Addr, smtpTimeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(smtpTimeout)); err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if auth != nil {
		return errors.New("le serveur d'email ne propose pas de connexion chiffrée")
	}
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(m.From); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
