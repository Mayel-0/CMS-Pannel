// Package api expose les routes /api/site, /api/pages/{id} et /api/uploads du panel.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"

	"github.com/Mayel-0/CMS-Pannel/internal/history"
	"github.com/Mayel-0/CMS-Pannel/internal/publish"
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
	// Catalogue : page affichée comme une liste de produits (Produits), à part des autres pages.
	Catalogue bool `json:"catalogue,omitempty"`
	// Blocs, Masque : pages des sites créés depuis le panel (package blocs).
	Blocs  bool `json:"blocs,omitempty"`
	Masque bool `json:"masque,omitempty"`
}

type siteManifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	Constructeur  bool   `json:"constructeur,omitempty"`
	Pages         []page `json:"pages"`
}

// PublishFunc publie les pages sur le dépôt du site du compte connecté (branche, garde-fous, fusion).
type PublishFunc func(r *http.Request, pages []publish.Page) (publish.Result, error)

// AlertFunc prévient Maël d'un refus ou d'une erreur. Elle ne doit jamais bloquer ni échouer la requête.
type AlertFunc func(r *http.Request, pageID, cause string)

// HistoryFunc renvoie le journal du site du compte connecté (lecture seule).
type HistoryFunc func(r *http.Request) ([]history.Entry, error)

// SiteInfo : ce que le panel affiche autour du site (nom du client, adresse pour écrire à Maël).
// Vient de la configuration du panel, jamais du dépôt du client.
type SiteInfo struct {
	Name    string
	Contact string
	ID      string
	Mode    string // « fichiers » ou « github » (sites créés depuis le panel), vide sinon
	Repo    string // dépôt relié, affiché à qui gère le site
	Manage  bool   // peut créer des pages et restaurer une version
	Public  string // adresse publique, vide si le site n'est pas en ligne
}

// InfoFunc renvoie les informations du site du compte connecté.
type InfoFunc func(r *http.Request) SiteInfo

// AfterSaveFunc est appelée après chaque page enregistrée (ex. refaire les pages HTML du site).
// Elle ne doit jamais faire échouer l'enregistrement : la page est déjà en ligne.
type AfterSaveFunc func(r *http.Request, pageID string)

// DirectSave enregistre une page d'un site créé depuis le panel (fichiers et versions, et commit GitHub si relié).
// Son erreur peut porter un message pour la personne (UserError).
type DirectSave func(r *http.Request, pageID, path string, content []byte) error

// UserError est une erreur dont le message est écrit pour la personne connectée.
type UserError struct {
	Code    int
	Message string
}

func (e *UserError) Error() string { return e.Message }

// ErrUnchanged : rien n'a changé, rien n'a été enregistré.
var ErrUnchanged = errors.New("aucune modification")

type handler struct {
	direct    func(r *http.Request) DirectSave
	canUpload func(r *http.Request) error
	resolve   SiteResolver
	afterSave AfterSaveFunc
	publish   PublishFunc
	alert     AlertFunc
	history   HistoryFunc
	info      InfoFunc
}

// WithSiteInfo ajoute le nom du client et l'adresse de contact à GET /api/site.
func WithSiteInfo(f InfoFunc) Option {
	return func(h *handler) { h.info = f }
}

// WithAfterSave ajoute une action après chaque enregistrement réussi.
func WithAfterSave(f AfterSaveFunc) Option {
	return func(h *handler) { h.afterSave = f }
}

// WithHistory active GET /api/history. Il n'existe aucune route de retour arrière : la restauration est réservée à Maël.
func WithHistory(f HistoryFunc) Option {
	return func(h *handler) { h.history = f }
}

// WithDirectSave branche les sites créés depuis le panel. f renvoie nil pour les sites de sites.yaml,
// qui gardent leur publication habituelle.
func WithDirectSave(f func(r *http.Request) DirectSave) Option {
	return func(h *handler) { h.direct = f }
}

// WithUploadCheck refuse un envoi d'image (place occupée par le site).
func WithUploadCheck(f func(r *http.Request) error) Option {
	return func(h *handler) { h.canUpload = f }
}

// Option complète le handler (publication Git, alerte email).
type Option func(*handler)

// WithPublishing active la publication Git et l'alerte email. Sans elle, la page est
// seulement écrite dans le dossier du site (développement local).
func WithPublishing(p PublishFunc, a AlertFunc) Option {
	return func(h *handler) { h.publish, h.alert = p, a }
}

// New construit le routeur de l'API.
func New(resolve SiteResolver, opts ...Option) http.Handler {
	h := &handler{resolve: resolve}
	for _, o := range opts {
		o(h)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/site", h.withSite(h.getSite))
	mux.HandleFunc("GET /api/pages/{id}", h.withSite(h.getPage))
	mux.HandleFunc("PUT /api/pages/{id}", h.withSite(h.putPage))
	mux.HandleFunc("POST /api/uploads", h.withSite(h.postUpload))
	mux.HandleFunc("GET /api/uploads/{name}", h.withSite(h.getUpload))
	mux.HandleFunc("GET /api/history", h.withSite(h.getHistory))
	return mux
}

func (h *handler) getHistory(w http.ResponseWriter, r *http.Request, _ store.ContentStore) {
	if h.history == nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []history.Entry{}})
		return
	}
	entries, err := h.history(r)
	if err != nil {
		serverError(w, "journal", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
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

type siteResponse struct {
	siteManifest
	Name    string `json:"name,omitempty"`
	Contact string `json:"contact,omitempty"`
	ID      string `json:"id,omitempty"`
	Mode    string `json:"mode,omitempty"`
	Repo    string `json:"depot,omitempty"`
	Manage  bool   `json:"gerer,omitempty"`
	Public  string `json:"adresse,omitempty"`
}

func (h *handler) getSite(w http.ResponseWriter, r *http.Request, st store.ContentStore) {
	m, err := loadManifest(st)
	if err != nil {
		serverError(w, "manifeste", err)
		return
	}
	resp := siteResponse{siteManifest: m}
	if h.info != nil {
		info := h.info(r)
		resp.Name, resp.Contact, resp.ID = info.Name, info.Contact, info.ID
		resp.Mode, resp.Repo, resp.Manage, resp.Public = info.Mode, info.Repo, info.Manage, info.Public
	}
	writeJSON(w, http.StatusOK, resp)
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
	if errors.Is(err, ErrTropComplexe) {
		log.Printf("api : %s : %v", p.ID, err)
		writeError(w, http.StatusUnprocessableEntity, "Cette page est trop volumineuse ou trop complexe pour être vérifiée. Raccourcissez-la.")
		return
	}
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
	if h.direct != nil {
		if save := h.direct(r); save != nil {
			h.saveDirect(w, r, save, p, pretty.Bytes())
			return
		}
	}
	if h.publish == nil {
		if err := st.Write(contentDir+p.File, pretty.Bytes()); err != nil {
			serverError(w, "écriture", err)
			return
		}
		h.saved(r, p.ID)
		writeJSON(w, http.StatusOK, map[string]string{"message": "Page enregistrée."})
		return
	}
	h.publishPage(w, r, st, p, pretty.Bytes())
}

func (h *handler) saveDirect(w http.ResponseWriter, r *http.Request, save DirectSave, p page, content []byte) {
	err := save(r, p.ID, contentDir+p.File, content)
	var ue *UserError
	switch {
	case errors.Is(err, ErrUnchanged):
		writeJSON(w, http.StatusOK, map[string]string{"message": "Aucune modification à enregistrer."})
	case errors.As(err, &ue):
		writeError(w, ue.Code, ue.Message)
	case err != nil:
		serverError(w, "enregistrement direct", err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"message": "Page enregistrée."})
	}
}

const forwardedMsg = "L'enregistrement a échoué : l'erreur a été transmise à Maël par email, il s'en occupe au plus vite."

// uploadRef repère les images du site citées dans le contenu d'une page.
var uploadRef = regexp.MustCompile(`uploads/[0-9a-f]{32}\.(?:jpg|png)`)

// publishPage envoie la page (et ses images) sur une branche, puis recopie la page
// dans le dossier servi seulement si la fusion a eu lieu.
func (h *handler) publishPage(w http.ResponseWriter, r *http.Request, st store.ContentStore, p page, content []byte) {
	files := []publish.File{{Path: contentDir + p.File, Data: content}}
	for _, ref := range uniqueRefs(content) {
		if data, err := st.Read(ref); err == nil {
			files = append(files, publish.File{Path: ref, Data: data})
		}
	}
	_, err := h.publish(r, []publish.Page{{ID: p.ID, Files: files}})
	switch {
	case err == nil:
	case errors.Is(err, publish.ErrNothingToPublish):
		writeJSON(w, http.StatusOK, map[string]string{"message": "Aucune modification à enregistrer."})
		return
	default:
		h.refuse(w, r, p.ID, err)
		return
	}
	if err := st.Write(contentDir+p.File, content); err != nil {
		h.refuse(w, r, p.ID, fmt.Errorf("copie du site : %w", err))
		return
	}
	h.saved(r, p.ID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Page enregistrée."})
}

func (h *handler) saved(r *http.Request, pageID string) {
	if h.afterSave != nil {
		h.afterSave(r, pageID)
	}
}

func uniqueRefs(content []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range uploadRef.FindAll(content, -1) {
		if ref := string(m); !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out
}

// refuse journalise, prévient Maël (détail technique réservé à l'email et aux logs) et répond au client sans détail.
func (h *handler) refuse(w http.ResponseWriter, r *http.Request, pageID string, err error) {
	log.Printf("api : publication de %s : %v", pageID, err)
	if h.alert != nil {
		h.alert(r, pageID, err.Error())
	}
	code := http.StatusInternalServerError
	var ge *publish.GuardrailError
	if errors.As(err, &ge) {
		code = http.StatusUnprocessableEntity
	}
	writeError(w, code, forwardedMsg)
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
	writeError(w, http.StatusInternalServerError, "Une erreur est survenue. Réessayez dans un instant.")
}
