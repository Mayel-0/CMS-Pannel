package accounts

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
)

var errBadKey = errors.New("clé invalide : une paire Ed25519 au format PEM est attendue")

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

// parsePrivateKey lit une clé privée Ed25519 (PEM, format PKCS#8).
func parsePrivateKey(pemBytes []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errBadKey
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errBadKey
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errBadKey
	}
	return priv, nil
}
