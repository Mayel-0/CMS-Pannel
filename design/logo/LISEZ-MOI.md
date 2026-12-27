# Logo Établi

**L'idée** : l'accent du « é » est le bout d'un mètre ruban, avec son crochet. Un seul geste, qui reprend le jaune du bouton « Enregistrer ». Les deux pistes écartées et les raisons sont sur `planche.png`.

| Fichier | Usage |
|---|---|
| `etabli-fonce.svg` | fond clair |
| `etabli-clair.svg` | fond vert ou sombre |
| `etabli-noir.svg`, `etabli-blanc.svg` | une seule couleur : tampon, gravure |
| `symbole.svg`, `symbole-512.png` | avatar, réseaux |
| `favicon.svg` | onglet du navigateur (sans graduations, pour rester net à 16 px) |
| `icone-pleine.svg` | source des icônes de téléphone (le système arrondit les coins) |

- **Couleurs** : vert établi `#1B3832`, jaune mètre `#F5B82E`, blanc.
- **Taille minimale** : 20 px de haut pour le mot, 16 px pour le symbole.
- **Marge** : au moins la largeur du « i » tout autour.
- **Police** : Bricolage Grotesque (Google Fonts, licence OFL, usage commercial et logo autorisés), transformée en contours.
- **À ne pas faire** : redresser l'accent, changer sa couleur seule, poser le logo vert sur le fond vert.

Refaire les SVG : `python3 design/logo/generer.py` (demande `fonttools` et `brotli`). `web/src/Logo.tsx` et `web/public/` en sont des copies.

« Établi » est un nom courant : vérifier qu'il est libre (INPI) avant d'en faire une marque commerciale.
