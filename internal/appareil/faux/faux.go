// Package faux : un appareil logiciel, pour les tests. Il signe comme Touch ID, et sait mentir.
package faux

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"

	"github.com/Mayel-0/CMS-Pannel/internal/appareil"
)

var b64 = base64.RawURLEncoding.EncodeToString

// Appareil est une clé P-256 et son compteur. Les champs changent ce qu'il prétend.
type Appareil struct {
	Cle      *ecdsa.PrivateKey
	ID       []byte
	Domaine  string
	Origine  string
	Drapeaux byte // 0 = présence et empreinte vérifiées
	Compteur uint32
	Croise   bool
}

// Nouveau crée un appareil pour un panel.
func Nouveau(p appareil.Partie) *Appareil {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &Appareil{Cle: k, ID: id, Domaine: p.ID, Origine: p.Origine}
}

func (a *Appareil) donnees(genre, defi string, extra byte) (client, auth []byte) {
	client, _ = json.Marshal(map[string]any{"type": genre, "challenge": defi, "origin": a.Origine, "crossOrigin": a.Croise})
	rp := sha256.Sum256([]byte(a.Domaine))
	f := a.Drapeaux
	if f == 0 {
		f = 0x05
	}
	auth = append(rp[:], f|extra)
	return client, binary.BigEndian.AppendUint32(auth, a.Compteur)
}

// Enregistrer répond comme navigator.credentials.create.
func (a *Appareil) Enregistrer(defi string) appareil.Preuve {
	client, auth := a.donnees("webauthn.create", defi, 0x40)
	auth = append(auth, make([]byte, 16)...)
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(a.ID)))
	auth = append(auth, a.ID...)
	spki, _ := x509.MarshalPKIXPublicKey(&a.Cle.PublicKey)
	return appareil.Preuve{ID: b64(a.ID), ClientData: b64(client), AuthData: b64(auth), Cle: b64(spki)}
}

// Signer répond comme navigator.credentials.get.
func (a *Appareil) Signer(defi string) appareil.Preuve {
	client, auth := a.donnees("webauthn.get", defi, 0)
	h := sha256.Sum256(client)
	sum := sha256.Sum256(append(append([]byte{}, auth...), h[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.Cle, sum[:])
	if err != nil {
		panic(err)
	}
	return appareil.Preuve{ID: b64(a.ID), ClientData: b64(client), AuthData: b64(auth), Signature: b64(sig)}
}
