package accounts

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
)

var errBadKey = errors.New("clé invalide : une clé publique Ed25519 au format PEM est attendue")

// parsePublicKey lit une clé publique Ed25519 (PEM, format PKIX).
func parsePublicKey(pemBytes []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errBadKey
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, errBadKey
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errBadKey
	}
	return pub, nil
}
