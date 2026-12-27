package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Connexion « par code » (device flow) : le panel affiche un code, la personne le tape sur github.com/login/device.
// Ni adresse de retour ni secret d'application : la même chose marche en ligne et sur un PC.

// ErrPending : la personne n'a pas encore validé sur GitHub.
var ErrPending = errors.New("en attente de validation sur GitHub")

// ErrDenied : refusé ou code périmé.
var ErrDenied = errors.New("connexion GitHub refusée ou expirée")

// Device est l'application OAuth de Maël (identifiant public). Base vide = github.com.
type Device struct {
	ClientID string
	Base     string
	HTTP     *http.Client
}

// Code est la demande en cours. Secret reste sur le serveur, jamais envoyé au navigateur.
type Code struct {
	Secret   string `json:"device_code"`
	User     string `json:"user_code"`
	URL      string `json:"verification_uri"`
	Expires  int    `json:"expires_in"`
	Interval int    `json:"interval"`
}

func (d Device) post(ctx context.Context, path string, form url.Values, out any) error {
	base := d.Base
	if base == "" {
		base = LoginBase
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return send(d.HTTP, req, out)
}

// Start demande un code.
func (d Device) Start(ctx context.Context) (Code, error) {
	var c Code
	err := d.post(ctx, "/login/device/code", url.Values{"client_id": {d.ClientID}, "scope": {"repo"}}, &c)
	if err == nil && (c.Secret == "" || c.User == "") {
		err = ErrDenied
	}
	return c, err
}

// Poll demande le jeton : ErrPending tant que la personne n'a pas validé.
func (d Device) Poll(ctx context.Context, secret string) (string, error) {
	var r struct {
		Token string `json:"access_token"`
		Error string `json:"error"`
	}
	err := d.post(ctx, "/login/oauth/access_token", url.Values{
		"client_id": {d.ClientID}, "device_code": {secret},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
	}, &r)
	switch {
	case err != nil:
		return "", err
	case r.Token != "":
		return r.Token, nil
	case r.Error == "authorization_pending" || r.Error == "slow_down":
		return "", ErrPending
	}
	return "", ErrDenied
}
