// Package coffre chiffre les jetons GitHub avant de les écrire dans la base (AES-256-GCM).
// La clé est dans un fichier à part (droits 600) : une copie de accounts.db seule ne donne aucun jeton.
package coffre

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const keySize = 32

// ErrIllisible : valeur altérée, ou chiffrée avec une autre clé ou pour un autre compte.
var ErrIllisible = errors.New("secret illisible")

// Coffre chiffre et déchiffre avec une clé fixe.
type Coffre struct{ aead cipher.AEAD }

// Open lit la clé dans path, ou la crée au premier démarrage.
func Open(path string) (*Coffre, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = create(path)
	}
	if err != nil {
		return nil, fmt.Errorf("clé de chiffrement : %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != keySize {
		return nil, fmt.Errorf("clé de chiffrement invalide dans %s", path)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Coffre{aead: aead}, nil
}

func create(path string) ([]byte, error) {
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	raw := []byte(hex.EncodeToString(key) + "\n")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return nil, err
	}
	return raw, f.Close()
}

// Seal chiffre une valeur liée à owner (l'email du compte) : recopiée sur un autre compte, elle est illisible.
func (c *Coffre) Seal(owner, value string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, []byte(value), []byte(owner)), nil
}

// Unseal déchiffre une valeur chiffrée par Seal pour le même owner.
func (c *Coffre) Unseal(owner string, sealed []byte) (string, error) {
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return "", ErrIllisible
	}
	out, err := c.aead.Open(nil, sealed[:n], sealed[n:], []byte(owner))
	if err != nil {
		return "", ErrIllisible
	}
	return string(out), nil
}
