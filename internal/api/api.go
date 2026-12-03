// Package api expose les routes /api/site, /api/pages/{id} et /api/uploads du panel.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const (
	maxBodyBytes = 1 << 20 // 1 Mio : un fichier de contenu texte n'a pas besoin de plus
	contentDir   = "content/"
)

// SiteResolver renvoie le store du site du compte connecté. Le site vient
// toujours de la session, jamais d'un paramètre de la requête.
type SiteResolver func(r *http.Request) (store.ContentStore, bool)

type page struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	File   string `json:"file"`
	Schema string `json:"schema"`
	URL    string `json:"url,omitempty"`
}

type siteManifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	Pages         []page `json:"pages"`
}

type handler struct{ resolve SiteResolver }

// New construit le routeur de l'API.
func New(resolve SiteResolver) http.Handler {
	h := &handler{resolve: resolve}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/site", h.withSite(h.getSite))
	mux.HandleFunc("GET /api/pages/{id}", h.withSite(h.getPage))
	mux.HandleFunc("PUT /api/pages/{id}", h.withSite(h.putPage))
	mux.HandleFunc("POST /api/uploads", h.withSite(h.postUpload))
	return mux
}

type siteFunc func(w http.ResponseWriter, r *http.Request, st store.ContentStore)

func (h *handler) withSite(next siteFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, ok := h.resolve(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "Vous devez vous connecter.")
			return
		}
		next(w, r, st)
	}
}

func (h *handler) getSite(w http.ResponseWriter, _ *http.Request, st store.ContentStore) {
	m, err := loadManifest(st)
	if err != nil {
		serverError(w, "manifeste", err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *handler) getPage(w http.ResponseWriter, r *http.Request, st store.ContentStore) {
	p, ok := findPage(w, r, st)
	if !ok {
		return
	}
	content, err := st.Read(contentDir + p.File)
	if err != nil {
		serverError(w, "lecture de la page", err)
		return
	}
	schema, err := st.Read(contentDir + p.Schema)
	if err != nil {
		serverError(w, "lecture du schéma", err)
		return
	}
	if !json.Valid(schema) || !json.Valid(content) {
		serverError(w, "page ou schéma illisible", errors.New(p.ID))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": p.ID, "label": p.Label, "url": p.URL,
		"schema": json.RawMessage(schema), "content": json.RawMessage(content),
	})
}

func (h *handler) putPage(w http.ResponseWriter, r *http.Request, st store.ContentStore) {
	p, ok := findPage(w, r, st)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "Le contenu envoyé est trop volumineux.")
			return
		}
		writeError(w, http.StatusBadRequest, "Le contenu n'a pas pu être lu.")
		return
	}
	schema, err := st.Read(contentDir + p.Schema)
	if err != nil {
		serverError(w, "lecture du schéma", err)
		return
	}
	problems, err := validate(schema, body)
	if err != nil {
		serverError(w, "validation", err)
		return
	}
	if len(problems) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"message": "Le contenu n'est pas valide : rien n'a été enregistré.",
			"details": problems,
		})
		return
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "  "); err != nil {
		serverError(w, "mise en forme", err)
		return
	}
	pretty.WriteByte('\n')
	if err := st.Write(contentDir+p.File, pretty.Bytes()); err != nil {
		serverError(w, "écriture", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Page enregistrée."})
}

// findPage ne sert que les pages listées dans le manifeste : tout le reste est 404.
func findPage(w http.ResponseWriter, r *http.Request, st store.ContentStore) (page, bool) {
	m, err := loadManifest(st)
	if err != nil {
		serverError(w, "manifeste", err)
		return page{}, false
	}
	id := r.PathValue("id")
	for _, p := range m.Pages {
		if p.ID == id {
			return p, true
		}
	}
	writeError(w, http.StatusNotFound, "Cette page n'existe pas.")
	return page{}, false
}

func loadManifest(st store.ContentStore) (siteManifest, error) {
	var m siteManifest
	raw, err := st.Read(contentDir + "manifest.json")
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(raw, &m)
	return m, err
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api : écriture de la réponse : %v", err)
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"message": msg})
}

// serverError journalise le détail côté serveur et ne renvoie rien de technique au client.
func serverError(w http.ResponseWriter, what string, err error) {
	log.Printf("api : %s : %v", what, err)
	writeError(w, http.StatusInternalServerError, "Une erreur est survenue, Maël a été prévenu.")
}
