package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Mayel-0/CMS-Pannel/internal/store"
)

const (
	maxUploadBytes = 5 << 20  // 5 Mio par image
	maxPixels      = 16 << 20 // évite les « bombes » de décompression
	multipartSlack = 64 << 10 // en-têtes multipart autour du fichier
	jpegQuality    = 85
	uploadsDir     = "uploads/"
)

// uploadName : noms servis par GET /api/uploads/{name}. Ceux que génère le serveur (32 hex) et ceux
// des images d'origine du site (ex. caliente.jpg). Ni « / », ni « .. », ni fichier caché : rien ne sort
// de uploads/, et seuls JPEG et PNG sont servis.
var uploadName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,99}\.(jpg|jpeg|png)$`)

// decodages limite la mémoire : douze images de 16 Mpx envoyées ensemble (47 Ko chacune) prenaient 800 Mo.
var decodages = make(chan struct{}, 1)

const decodageMax = 10 * time.Second // attente avant d'abandonner

var errTooBig = errors.New("fichier trop volumineux")

// postUpload reçoit une image (champ « file »), vérifie son vrai type par le
// contenu, la recompresse (ce qui supprime EXIF et métadonnées) et l'écrit
// sous un nom généré par le serveur. Seuls JPEG et PNG sont acceptés : le
// SVG peut contenir du script et est refusé.
func (h *handler) postUpload(w http.ResponseWriter, r *http.Request, st store.ContentStore) {
	if h.canUpload != nil {
		if err := h.canUpload(r); err != nil {
			writeError(w, http.StatusInsufficientStorage, err.Error())
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+multipartSlack)
	raw, err := readFilePart(r)
	if err != nil {
		if errors.Is(err, errTooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "L'image est trop lourde (5 Mo maximum).")
			return
		}
		writeError(w, http.StatusBadRequest, "Aucune image n'a été reçue.")
		return
	}
	// Une image décodée prend bien plus de mémoire que son fichier : une à la fois.
	select {
	case decodages <- struct{}{}:
	case <-time.After(decodageMax):
		writeError(w, http.StatusServiceUnavailable, "Beaucoup d'images arrivent en même temps. Réessayez dans un instant.")
		return
	case <-r.Context().Done():
		return
	}
	data, ext, status, msg := func() ([]byte, string, int, string) {
		defer func() { <-decodages }() // même si le décodage plante
		return cleanImage(raw)
	}()
	if status != 0 {
		writeError(w, status, msg)
		return
	}
	name, err := randomName(ext)
	if err != nil {
		serverError(w, "nom d'image", err)
		return
	}
	if err := st.Write(uploadsDir+name, data); err != nil {
		serverError(w, "écriture de l'image", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": uploadsDir + name})
}

func readFilePart(r *http.Request) ([]byte, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			return nil, err // io.EOF : pas de champ « file »
		}
		if part.FormName() != "file" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, maxUploadBytes+1))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return nil, errTooBig
			}
			return nil, err
		}
		if len(data) > maxUploadBytes {
			return nil, errTooBig
		}
		return data, nil
	}
}

// cleanImage renvoie l'image recompressée, son extension, ou un statut HTTP d'erreur non nul.
func cleanImage(raw []byte) (data []byte, ext string, status int, msg string) {
	const unsupported = "Format d'image non accepté : utilisez une photo JPEG ou PNG."
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, "", http.StatusUnsupportedMediaType, unsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return nil, "", http.StatusRequestEntityTooLarge, "L'image est trop grande (dimensions)."
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", http.StatusUnsupportedMediaType, unsupported
	}
	var out bytes.Buffer
	if format == "jpeg" {
		ext, err = ".jpg", jpeg.Encode(&out, img, &jpeg.Options{Quality: jpegQuality})
	} else {
		ext, err = ".png", png.Encode(&out, img)
	}
	if err != nil {
		return nil, "", http.StatusInternalServerError, "Une erreur est survenue. Réessayez dans un instant."
	}
	return out.Bytes(), ext, 0, ""
}

func randomName(ext string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b) + ext, nil
}

// getUpload renvoie une image du site du compte connecté (aperçu dans le formulaire).
func (h *handler) getUpload(w http.ResponseWriter, r *http.Request, st store.ContentStore) {
	name := r.PathValue("name")
	if !uploadName.MatchString(name) {
		writeError(w, http.StatusNotFound, "Image introuvable.")
		return
	}
	data, err := st.Read(uploadsDir + name)
	if err != nil {
		writeError(w, http.StatusNotFound, "Image introuvable.")
		return
	}
	ctype := "image/png"
	if !strings.HasSuffix(name, ".png") {
		ctype = "image/jpeg"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(data)
}
