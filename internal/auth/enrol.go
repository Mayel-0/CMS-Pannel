package auth

import (
	"context"
	"net/http"
	"strings"
)

// Enroller enregistre la paire de clés d'un compte (accounts.Store la satisfait).
type Enroller interface {
	ImportPublicKey(ctx context.Context, email, token string, pubPEM []byte) error
}

// EnrolHandler expose POST /api/enrol (première connexion). Pas de blocage par adresse : le code fait 256 bits, il ne se
// devine pas, et un blocage permettrait à n'importe qui d'empêcher un client d'activer son compte. Nginx limite le débit.
type EnrolHandler struct{ enroller Enroller }

func NewEnrolHandler(e Enroller) *EnrolHandler { return &EnrolHandler{enroller: e} }

func (h *EnrolHandler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/enrol", h.enrol)
}

func (h *EnrolHandler) enrol(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Token, PublicKey string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || in.Token == "" || in.PublicKey == "" {
		reply(w, http.StatusBadRequest, "La demande est incomplète.")
		return
	}
	if err := h.enroller.ImportPublicKey(r.Context(), email, in.Token, []byte(in.PublicKey)); err != nil {
		reply(w, http.StatusUnauthorized, "Adresse ou code d’activation invalide.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Votre clé est enregistrée."})
}
