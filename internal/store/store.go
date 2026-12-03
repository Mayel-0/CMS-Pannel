// Package store donne accès au contenu d'un site, derrière une liste blanche de chemins.
package store

import "errors"

// ErrPathNotAllowed est renvoyée pour tout chemin hors de content/** et uploads/**.
var ErrPathNotAllowed = errors.New("chemin non autorisé")

// ContentStore lit et écrit les fichiers d'UN site. Les chemins sont relatifs
// à la racine du site (ex. "content/accueil.json"). Une seule implémentation
// pour l'instant (Local) ; une version GitHub pourra suivre sans toucher au reste.
type ContentStore interface {
	Read(path string) ([]byte, error)
	Write(path string, data []byte) error
}
