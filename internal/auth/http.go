package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

const (
	// En ligne, « __Host- » interdit à un autre sous-domaine (site client, démo) de poser ce cookie à la place du panel.
	cookieName      = "__Host-cms_session"
	cookieNameLocal = "cms_session" // http://localhost : le préfixe exige HTTPS
	csrfHeader      = "X-CSRF-Token"
	maxBody         = 8 << 10
)

// KeyAuthenticator est la première étape : preuve de possession de la clé.
// accounts.Store la satisfait via un adaptateur (voir cmd/panel).
type KeyAuthenticator interface {
	Challenge(email string) (string, error)
	Authenticate(ctx context.Context, email, nonce string, signature []byte) (Identity, error)
}

// Handler expose les routes de connexion et protège le reste de l'API.
type Handler struct {
	svc  *Service
	keys KeyAuthenticator
	// insecure : cookie sans « Secure », seulement pour une copie locale en http://localhost (Safari le refuse sinon).
	insecure bool
	// verrou renvoie ce qui manque encore à une session valide (« appareil »), ou rien.
	verrou func(r *http.Request, s Session) string
}

// SetGate ajoute une exigence à TOUTES les routes protégées. Elle est posée ici, au passage unique : une route ajoutée
// plus tard est fermée par défaut.
func (h *Handler) SetGate(f func(r *http.Request, s Session) string) { h.verrou = f }

// ProveDevice et DeviceProven : preuve de l'appareil pour la session de la requête.
func (h *Handler) ProveDevice(w http.ResponseWriter, r *http.Request) (csrf string, err error) {
	sess, _ := SessionFrom(r)
	neuve, err := h.svc.ProveDevice(sess.Token)
	if err != nil {
		return "", err
	}
	h.setCookie(w, neuve.Token, time.Until(neuve.expires))
	return neuve.CSRF, nil
}

func (h *Handler) setCookie(w http.ResponseWriter, token string, duree time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: h.cookie(), Value: token, Path: "/",
		MaxAge:   int(duree / time.Second),
		HttpOnly: true, Secure: !h.insecure, SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) DeviceProven(r *http.Request, d time.Duration) bool {
	sess, ok := SessionFrom(r)
	return ok && h.svc.DeviceProven(sess.Token, d)
}

// AllowLocalHTTP autorise le cookie de session sans HTTPS. Réservé au mode local, qui n'écoute que sur la machine.
func (h *Handler) AllowLocalHTTP() { h.insecure = true }

func (h *Handler) cookie() string {
	if h.insecure {
		return cookieNameLocal
	}
	return cookieName
}

// NewHandler assemble le service de codes et la vérification de clé.
func NewHandler(svc *Service, keys KeyAuthenticator) *Handler {
	return &Handler{svc: svc, keys: keys}
}

// Routes monte les routes /api/login*, /api/logout et /api/session.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/login/challenge", h.challenge)
	mux.HandleFunc("POST /api/login", h.login)
	mux.HandleFunc("POST /api/login/verify", h.verify)
	mux.Handle("POST /api/login/confirmer", h.Protect(http.HandlerFunc(h.askConfirm)))
	mux.Handle("POST /api/login/confirmer/code", h.Protect(http.HandlerFunc(h.confirm)))
	mux.Handle("POST /api/logout", h.Protect(http.HandlerFunc(h.logout)))
	mux.Handle("GET /api/session", h.Protect(http.HandlerFunc(h.session)))
}

type ctxKey struct{}

// Confirmed dit si la personne a saisi un code il y a peu, dans cette session. Exigé avant de toucher aux comptes et aux clés :
// un poste laissé ouvert ou un cookie volé ne suffit pas.
func (h *Handler) Confirmed(r *http.Request) bool {
	sess, ok := SessionFrom(r)
	return ok && h.svc.Confirmed(sess.Token)
}

func (h *Handler) askConfirm(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	pending, err := h.svc.StartConfirm(sess.Identity)
	switch {
	case errors.Is(err, ErrLocked):
		reply(w, http.StatusTooManyRequests, lockedMessage)
	case errors.Is(err, ErrTooSoon):
		reply(w, http.StatusTooManyRequests, "Un code vient de partir. Attendez quelques secondes avant d'en demander un autre.")
	case err != nil:
		fail(w, "envoi du code de confirmation", err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"pending": pending})
	}
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	var in struct{ Pending, Code string }
	if !decode(w, r, &in) {
		return
	}
	sess, _ := SessionFrom(r)
	switch err := h.svc.Confirm(sess.Token, in.Pending, in.Code); {
	case errors.Is(err, ErrLocked):
		reply(w, http.StatusTooManyRequests, lockedMessage)
	case err != nil:
		reply(w, http.StatusUnauthorized, "Code incorrect ou expiré.")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"message": "C'est confirmé."})
	}
}

// SessionFrom renvoie la session posée par Protect (le site du compte vient d'ici).
func SessionFrom(r *http.Request) (Session, bool) {
	s, ok := r.Context().Value(ctxKey{}).(Session)
	return s, ok
}

// Protect exige une session valide et, sur les écritures, le jeton CSRF.
func (h *Handler) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(h.cookie())
		if err != nil {
			reply(w, http.StatusUnauthorized, "Vous devez vous connecter.")
			return
		}
		sess, ok := h.svc.Session(c.Value)
		if !ok {
			reply(w, http.StatusUnauthorized, "Votre session a expiré, reconnectez-vous.")
			return
		}
		if !safeMethod(r.Method) &&
			subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(sess.CSRF)) != 1 {
			reply(w, http.StatusForbidden, "Requête refusée, rechargez la page.")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		if h.verrou != nil {
			if besoin := h.verrou(r, sess); besoin != "" {
				writeJSON(w, http.StatusForbidden, map[string]string{"message": "Confirmez avec votre appareil.", "besoin": besoin})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

func (h *Handler) challenge(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !decode(w, r, &in) {
		return
	}
	nonce, err := h.keys.Challenge(in.Email)
	if err != nil {
		fail(w, "défi", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nonce": nonce})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Nonce, Signature string }
	if !decode(w, r, &in) {
		return
	}
	sig, err := base64.StdEncoding.DecodeString(in.Signature)
	if err != nil {
		reply(w, http.StatusUnauthorized, "Identifiants invalides.")
		return
	}
	id, err := h.keys.Authenticate(r.Context(), in.Email, in.Nonce, sig)
	if err != nil {
		reply(w, http.StatusUnauthorized, "Identifiants invalides.")
		return
	}
	pending, err := h.svc.StartCode(id)
	switch {
	case errors.Is(err, ErrLocked):
		reply(w, http.StatusTooManyRequests, lockedMessage)
	case errors.Is(err, ErrTooSoon):
		reply(w, http.StatusTooManyRequests, "Beaucoup de codes demandés pour ce compte. Réessayez dans une heure.")
	case err != nil:
		fail(w, "envoi du code", err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"pending": pending})
	}
}

const lockedMessage = "Trop d'essais. Réessayez dans 15 minutes."

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	var in struct{ Pending, Code string }
	if !decode(w, r, &in) {
		return
	}
	sess, err := h.svc.VerifyCode(in.Pending, in.Code)
	switch {
	case errors.Is(err, ErrLocked):
		reply(w, http.StatusTooManyRequests, lockedMessage)
	case errors.Is(err, ErrBadCode):
		reply(w, http.StatusUnauthorized, "Code incorrect ou expiré.")
	case err != nil:
		fail(w, "ouverture de session", err)
	default:
		h.setCookie(w, sess.Token, sessionTTL)
		writeJSON(w, http.StatusOK, map[string]string{"csrf": sess.CSRF, "email": sess.Identity.Email})
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(h.cookie()); err == nil {
		h.svc.Logout(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: h.cookie(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: !h.insecure, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "Vous êtes déconnecté."})
}

// session redonne le jeton CSRF après un rechargement de la page.
func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	writeJSON(w, http.StatusOK, map[string]string{"csrf": sess.CSRF, "email": sess.Identity.Email})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		reply(w, http.StatusBadRequest, "La demande est incomplète.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("auth : écriture de la réponse : %v", err)
	}
}

func reply(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"message": msg})
}

func fail(w http.ResponseWriter, what string, err error) {
	log.Printf("auth : %s : %v", what, err)
	reply(w, http.StatusInternalServerError, "Une erreur est survenue. Réessayez dans un instant.")
}
