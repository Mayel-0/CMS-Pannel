// Package photo contrôle les images venues d'ailleurs. Une photo peut cacher autre chose : position GPS, texte, script ou
// programme collé à la fin. Seul ce qui sert à l'afficher est gardé, et elle doit se décoder en entier.
package photo

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	_ "image/jpeg" // formats acceptés
	_ "image/png"
	"time"
)

// MaxPixels évite les « bombes » : un petit fichier qui prend des centaines de Mo une fois ouvert.
const MaxPixels = 16 << 20

var (
	// ErrFormat : ni JPEG ni PNG, ou fichier abîmé.
	ErrFormat = errors.New("photo illisible")
	// ErrTaille : dimensions trop grandes.
	ErrTaille = errors.New("photo trop grande")
	// ErrOccupe : trop de photos arrivent en même temps.
	ErrOccupe = errors.New("décodage occupé")
)

// place : une photo ouverte à la fois. Douze images de 16 Mpx ensemble (47 Ko chacune) prenaient 800 Mo.
var place = make(chan struct{}, 1)

// Reserver attend son tour, au plus `attente`. La fonction renvoyée rend la place.
func Reserver(ctx context.Context, attente time.Duration) (func(), error) {
	t := time.NewTimer(attente)
	defer t.Stop()
	select {
	case place <- struct{}{}:
		return func() { <-place }, nil
	case <-t.C:
		return nil, ErrOccupe
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Dimensions lit le format et le nombre de pixels sans ouvrir la photo.
func Dimensions(raw []byte) (format string, pixels int, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", 0, ErrFormat
	}
	if cfg.Width > MaxPixels/cfg.Height {
		return "", 0, ErrTaille
	}
	return format, cfg.Width * cfg.Height, nil
}

// Nettoyer renvoie la même photo, sans perte, réduite à ce qui l'affiche. À appeler avec une place réservée.
func Nettoyer(raw []byte) ([]byte, error) {
	format, _, err := Dimensions(raw)
	if err != nil {
		return nil, err
	}
	out, err := nettoyerPNG(raw)
	if format == "jpeg" {
		out, err = nettoyerJPEG(raw)
	}
	if err != nil {
		return nil, err
	}
	if _, _, err := image.Decode(bytes.NewReader(out)); err != nil {
		return nil, ErrFormat
	}
	return out, nil
}

const signaturePNG = "\x89PNG\r\n\x1a\n"

// morceauxPNG : pixels, couleurs, transparence. Ni texte, ni profil, ni EXIF, ni morceau inconnu.
var morceauxPNG = map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true}

func nettoyerPNG(raw []byte) ([]byte, error) {
	if !bytes.HasPrefix(raw, []byte(signaturePNG)) {
		return nil, ErrFormat
	}
	out := bytes.NewBufferString(signaturePNG)
	for p := raw[len(signaturePNG):]; len(p) >= 12; {
		n := int(binary.BigEndian.Uint32(p))
		if n < 0 || n > len(p)-12 {
			return nil, ErrFormat
		}
		nom, fin := string(p[4:8]), 12+n
		if binary.BigEndian.Uint32(p[8+n:]) != crc32.ChecksumIEEE(p[4:8+n]) {
			return nil, ErrFormat
		}
		if morceauxPNG[nom] {
			out.Write(p[:fin])
		}
		if nom == "IEND" { // ce qui suit n'est plus la photo
			if n != 0 {
				return nil, ErrFormat
			}
			return out.Bytes(), nil
		}
		p = p[fin:]
	}
	return nil, ErrFormat
}

const (
	soi, eoi, sos  = 0xD8, 0xD9, 0xDA
	app0, app14    = 0xE0, 0xEE
	app1           = 0xE1
	commentaire    = 0xFE
	tailleJFIF     = 14
	tailleAdobe    = 12
	balisePosition = 0x0112
)

// segments parcourt un JPEG. garder reçoit le type et le segment entier (marqueur compris) ; données : un morceau d'image.
func segments(raw []byte, garder func(type_ byte, seg []byte, donnees bool)) error {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != soi {
		return ErrFormat
	}
	for i := 2; i+1 < len(raw); {
		if raw[i] != 0xFF {
			return ErrFormat
		}
		m := raw[i+1]
		switch {
		case m == 0xFF: // remplissage
			i++
			continue
		case m == eoi:
			return nil
		case m == 0x01 || (m >= 0xD0 && m <= 0xD7) || i+4 > len(raw):
			return ErrFormat
		}
		fin := i + 2 + int(binary.BigEndian.Uint16(raw[i+2:]))
		if fin < i+4 || fin > len(raw) {
			return ErrFormat
		}
		garder(m, raw[i:fin], false)
		i = fin
		if m != sos {
			continue
		}
		debut := i // pixels compressés, jusqu'au prochain vrai marqueur
		for i+1 < len(raw) && (raw[i] != 0xFF || raw[i+1] == 0 || (raw[i+1] >= 0xD0 && raw[i+1] <= 0xD7)) {
			i++
		}
		if i+1 >= len(raw) {
			return ErrFormat
		}
		garder(m, raw[debut:i], true)
	}
	return ErrFormat
}

func nettoyerJPEG(raw []byte) ([]byte, error) {
	var out bytes.Buffer
	sens := Orientation(raw)
	out.Write([]byte{0xFF, soi})
	if sens > 1 {
		out.Write(segmentOrientation(sens))
	}
	err := segments(raw, func(m byte, seg []byte, donnees bool) {
		switch {
		case donnees:
			out.Write(seg)
		case m == app0 && len(seg) >= 4+tailleJFIF && string(seg[4:9]) == "JFIF\x00": // sans la vignette
			court := append([]byte{0xFF, app0, 0, 2 + tailleJFIF}, seg[4:4+tailleJFIF]...)
			court[len(court)-2], court[len(court)-1] = 0, 0
			out.Write(court)
		case m == app14 && len(seg) == 4+tailleAdobe && string(seg[4:9]) == "Adobe": // dit comment lire les couleurs
			out.Write(seg)
		case (m >= app0 && m <= 0xEF) || m == commentaire || (m >= 0xF0 && m <= 0xFD) || m < 0xC0:
			// EXIF, GPS, texte, données d'application : retirés
		default:
			out.Write(seg)
		}
	})
	if err != nil {
		return nil, err
	}
	out.Write([]byte{0xFF, eoi})
	return out.Bytes(), nil
}

// Orientation lit dans l'EXIF le sens de prise de vue (1 à 8) ; 1 si absent. Sans lui, une photo de téléphone s'affiche couchée.
func Orientation(raw []byte) int {
	sens := 1
	_ = segments(raw, func(m byte, seg []byte, donnees bool) {
		if m != app1 || donnees || len(seg) < 18 || string(seg[4:10]) != "Exif\x00\x00" {
			return
		}
		t := seg[10:]
		var o binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			o = binary.LittleEndian
		}
		debut := int(o.Uint32(t[4:]))
		if debut < 8 || debut > len(t)-2 {
			return
		}
		n := int(o.Uint16(t[debut:]))
		for i := range n {
			e := debut + 2 + 12*i
			if e+12 > len(t) {
				return
			}
			if o.Uint16(t[e:]) == balisePosition {
				if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
					sens = v
				}
				return
			}
		}
	})
	return sens
}

func segmentOrientation(sens int) []byte {
	exif := []byte("Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	exif[6+8+2+8+1] = byte(sens)
	return append([]byte{0xFF, app1, 0, byte(len(exif) + 2)}, exif...)
}

// AvecOrientation remet le sens de prise de vue dans un JPEG qui vient d'être recompressé.
func AvecOrientation(jpeg []byte, sens int) []byte {
	if sens <= 1 || len(jpeg) < 2 {
		return jpeg
	}
	out := append([]byte{0xFF, soi}, segmentOrientation(sens)...)
	return append(out, jpeg[2:]...)
}
