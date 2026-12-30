// Package appareil vérifie qu'une demande vient d'un appareil enregistré (WebAuthn, « passkey ») : une clé gardée par la
// puce de l'ordinateur, débloquée par Touch ID ou le code de session, que ni le serveur ni une page ne peuvent lire.
//
// Un navigateur ne donne jamais l'adresse MAC, et elle se change en une commande : elle ne prouve rien. Ici, l'appareil
// signe un défi neuf à chaque fois. Seul ES256 est accepté, sans attestation : l'appareil est admis depuis le terminal du serveur.
package appareil

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// ErrRefus : preuve fausse, quelle qu'en soit la raison.
var ErrRefus = errors.New("appareil refusé")

const (
	presence     = 1 << 0 // un doigt, ou un clic sur la clé
	verifie      = 1 << 2 // la personne a été reconnue (empreinte, code)
	synchronisee = 1 << 3 // la clé peut être copiée par le compte Apple ou Google
	avecCle      = 1 << 6
	tailleMin    = 37
	maxID        = 512
	maxDonnees   = 4 << 10
	longueurDefi = 32
)

// Partie est le panel, tel que le navigateur le connaît.
type Partie struct {
	ID      string // nom de domaine : edit.exemple.fr
	Origine string // https://edit.exemple.fr
}

// PartieDe lit l'adresse publique du panel. ok est faux si elle ne permet pas de verrou (http, adresse IP, vide).
func PartieDe(adresse string) (Partie, bool) {
	u, err := url.Parse(adresse)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Hostname() != "localhost") || !strings.ContainsAny(u.Hostname(), "abcdefghijklmnopqrstuvwxyz") {
		return Partie{}, false
	}
	return Partie{ID: u.Hostname(), Origine: u.Scheme + "://" + u.Host}, true
}

// Defi renvoie 32 octets aléatoires, en base64url.
func Defi() (string, error) {
	raw := make([]byte, longueurDefi)
	_, err := rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw), err
}

// Preuve est la réponse du navigateur, chaque champ en base64url.
type Preuve struct {
	ID         string `json:"id"`
	ClientData string `json:"clientData"`
	AuthData   string `json:"authData"`
	Signature  string `json:"signature,omitempty"`
	Cle        string `json:"cle,omitempty"` // à l'enregistrement : clé publique (SPKI)
}

// Cle est un appareil connu. ID et SPKI ne sont pas secrets.
type Cle struct {
	ID        string `json:"id"`
	SPKI      []byte `json:"cle"`
	Compteur  uint32 `json:"compteur"`
	Synchro   bool   `json:"synchro"`
	Empreinte string `json:"empreinte"`
}

func decoder(s string, max int) ([]byte, error) {
	if len(s) > max*4/3+4 {
		return nil, ErrRefus
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return nil, ErrRefus
	}
	return b, nil
}

// clePublique n'accepte qu'une clé P-256 : c'est ce que donnent Touch ID, Windows Hello et les clés USB avec ES256.
func clePublique(spki []byte) (*ecdsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, ErrRefus
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, ErrRefus
	}
	return pub, nil
}

// Empreinte résume une clé publique en 20 caractères (100 bits) : c'est elle qu'on approuve dans le terminal.
func Empreinte(spki []byte) string {
	sum := sha256.Sum256(append([]byte("etabli-appareil\x00"), spki...))
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:])[:20]
	return s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:]
}

// donnees contrôle ce que le navigateur (clientData) et l'appareil (authData) disent avoir signé.
func donnees(p Partie, defi, genre string, pr Preuve) (client, auth []byte, err error) {
	if client, err = decoder(pr.ClientData, maxDonnees); err != nil {
		return nil, nil, err
	}
	if auth, err = decoder(pr.AuthData, maxDonnees); err != nil {
		return nil, nil, err
	}
	var c struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}
	if json.Unmarshal(client, &c) != nil || c.Type != genre || c.Origin != p.Origine || c.CrossOrigin || p.ID == "" || defi == "" ||
		subtle.ConstantTimeCompare([]byte(c.Challenge), []byte(defi)) != 1 {
		return nil, nil, ErrRefus
	}
	rp := sha256.Sum256([]byte(p.ID))
	if len(auth) < tailleMin || !bytes.Equal(auth[:32], rp[:]) || auth[32]&presence == 0 || auth[32]&verifie == 0 {
		return nil, nil, ErrRefus
	}
	return client, auth, nil
}

// Nouvelle lit l'enregistrement d'un appareil. Il ne sert à rien tant qu'il n'est pas approuvé.
func Nouvelle(p Partie, defi string, pr Preuve) (Cle, error) {
	_, auth, err := donnees(p, defi, "webauthn.create", pr)
	if err != nil {
		return Cle{}, err
	}
	id, err := decoder(pr.ID, maxID)
	if err != nil {
		return Cle{}, err
	}
	spki, err := decoder(pr.Cle, 512)
	if err != nil {
		return Cle{}, err
	}
	if _, err := clePublique(spki); err != nil {
		return Cle{}, err
	}
	// authData cite l'identifiant de la clé : il doit être celui annoncé.
	if auth[32]&avecCle == 0 || len(auth) < tailleMin+18 {
		return Cle{}, ErrRefus
	}
	n := int(binary.BigEndian.Uint16(auth[tailleMin+16:]))
	if len(auth) < tailleMin+18+n || !bytes.Equal(auth[tailleMin+18:tailleMin+18+n], id) {
		return Cle{}, ErrRefus
	}
	return Cle{ID: pr.ID, SPKI: spki, Compteur: binary.BigEndian.Uint32(auth[33:]), Synchro: auth[32]&synchronisee != 0, Empreinte: Empreinte(spki)}, nil
}

// Verifier contrôle une signature et renvoie le nouveau compteur. Le défi doit être neuf : c'est l'appelant qui l'efface.
func (c Cle) Verifier(p Partie, defi string, pr Preuve) (uint32, error) {
	if pr.ID == "" || pr.ID != c.ID {
		return 0, ErrRefus
	}
	client, auth, err := donnees(p, defi, "webauthn.get", pr)
	if err != nil {
		return 0, err
	}
	sig, err := decoder(pr.Signature, 256)
	if err != nil {
		return 0, err
	}
	pub, err := clePublique(c.SPKI)
	if err != nil {
		return 0, err
	}
	h := sha256.Sum256(client)
	sum := sha256.Sum256(append(append([]byte{}, auth...), h[:]...))
	if !ecdsa.VerifyASN1(pub, sum[:], sig) {
		return 0, ErrRefus
	}
	// Compteur : les appareils Apple laissent zéro. Sinon il ne fait qu'avancer ; un recul trahit une copie.
	n := binary.BigEndian.Uint32(auth[33:])
	if (n != 0 || c.Compteur != 0) && n <= c.Compteur {
		return 0, ErrRefus
	}
	return n, nil
}
