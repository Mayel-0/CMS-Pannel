package auth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxEnrolFailures = 5
	enrolLockout     = 15 * time.Minute
)

// Enroller enregistre la paire de clés d'un compte (accounts.Store la satisfait).
type Enroller interface {
	ImportKeys(ctx context.Context, email, token string, pubPEM, privPEM []byte) error
}

// EnrolHandler expose POST /api/enrol (première connexion) avec un plafond d'échecs par adresse.
type EnrolHandler struct {
	enroller Enroller
	now      func() time.Time
	mu       sync.Mutex
	failures map[string]enrolFailures
}

type enrolFailures struct {
	count int
	until time.Time
}

func NewEnrolHandler(e Enroller) *EnrolHandler {
	return &EnrolHandler{enroller: e, now: time.Now, failures: map[string]enrolFailures{}}
}

func (h *EnrolHandler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/enrol", h.enrol)
}

func (h *EnrolHandler) blocked(email string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.failures[email]
	if f.count >= maxEnrolFailures && h.now().Before(f.until) {
		return true
	}
	if f.count >= maxEnrolFailures {
		delete(h.failures, email)
	}
	return false
}

func (h *EnrolHandler) recordFailure(email string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.failures[email]
	f.count++
	f.until = h.now().Add(enrolLockout)
	h.failures[email] = f
}

func (h *EnrolHandler) enrol(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Token, PublicKey, PrivateKey string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || in.Token == "" || in.PublicKey == "" || in.PrivateKey == "" {
		reply(w, http.StatusBadRequest, "La demande est incomplète.")
		return
	}
	if h.blocked(email) {
		reply(w, http.StatusTooManyRequests, lockedMessage)
		return
	}
	if err := h.enroller.ImportKeys(r.Context(), email, in.Token, []byte(in.PublicKey), []byte(in.PrivateKey)); err != nil {
		h.recordFailure(email)
		reply(w, http.StatusUnauthorized, "Adresse ou code d’activation invalide.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Votre clé est enregistrée."})
}
