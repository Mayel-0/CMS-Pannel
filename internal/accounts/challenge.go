package accounts

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

const (
	challengeTTL  = 2 * time.Minute
	maxChallenges = 20_000 // défis en cours, tous visiteurs confondus
	// loginContext lie la signature à cet usage : une signature faite pour
	// autre chose ne peut pas servir de connexion.
	loginContext = "cms-panel-login-v1\n"
)

type challenge struct {
	email   string
	expires time.Time
}

// challenges garde en mémoire les défis en cours (usage unique, courte durée).
type challenges struct {
	mu    sync.Mutex
	now   func() time.Time
	items map[string]challenge
}

func newChallenges(now func() time.Time) *challenges {
	return &challenges{now: now, items: map[string]challenge{}}
}

// issue crée un défi pour cet email, sans vérifier que le compte existe
// (même réponse dans tous les cas, pour ne pas révéler les comptes).
func (c *challenges) issue(email string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, v := range c.items { // purge des défis expirés
		if now.After(v.expires) {
			delete(c.items, k)
		}
	}
	for k := range c.items { // plein : un défi au hasard cède sa place, la mémoire ne grossit pas
		if len(c.items) < maxChallenges {
			break
		}
		delete(c.items, k)
	}
	c.items[nonce] = challenge{email: email, expires: now.Add(challengeTTL)}
	return nonce, nil
}

// consume retire le défi (usage unique) et dit s'il était valide pour cet email.
func (c *challenges) consume(nonce, email string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.items[nonce]
	delete(c.items, nonce)
	return ok && ch.email == email && !c.now().After(ch.expires)
}
