# Design d'un site (v1.8)

Comme un thème Shopify : un fichier règle tout le site, chaque bloc peut s'en écarter, et rien n'est du CSS.

## Où c'est rangé

| Quoi | Fichier | Écran |
|---|---|---|
| Tout le site | `content/design/theme.json` | bouton « Design » |
| Un seul bloc | clé `apparence` du bloc, dans `content/<page>.json` | onglet « Style » du bloc |
| Quelques mots | `{ "riche": … }` à la place du texte | barre G / I / S au-dessus du champ |

Les bornes, les libellés et les designs prêts sont dans `internal/blocs/assets/theme.schema.json` (`x-modeles`) et `page.schema.json` (`$defs/style`, `$defs/riche`). L'éditeur se construit dessus : une réglette suit `minimum`, `maximum`, `x-unite` et `x-defaut`.

## theme.json

```json
{
  "couleurs": { "fond": "#F7F8F3", "surface": "#E8ECE0", "texte": "#18211C", "doux": "#4A574F", "accent": "#1F5A41", "trait": "#CDD5C8" },
  "textes":   { "titres": "bricolage", "corps": "atkinson", "taille": 17, "titre": 100, "graisse": "grasse", "majuscules": false, "interligne": "normal" },
  "formes":   { "arrondi": 6, "bordure": 0, "ombre": "aucune" },
  "boutons":  { "forme": "plein", "arrondi": 6, "bordure": 2, "taille": "normale" },
  "page":     { "largeur": 1120, "espace": 36, "haut": "site", "placement": "gauche", "bas": "doux" }
}
```

De ces six couleurs viennent trois variantes que chaque bloc peut prendre : `doux`, `accent`, `inverse`. La couleur du texte des boutons et des liens est calculée pour rester lisible.

## Un bloc

Tout est facultatif. Ce qui manque suit le site, et suit donc aussi ses changements.

```json
"apparence": {
  "fond": "perso", "couleurs": { "fond": "#102030", "accent": "#F5B82E" },
  "cadre": "boite", "alignement": "centre", "largeur": "etroite",
  "interieur": { "haut": 80, "bas": 80, "cotes": 24 }, "exterieur": { "haut": 40 },
  "bordure": { "cote": "tour", "epaisseur": 2, "trait": "tirets", "couleur": "#F5B82E" },
  "arrondi": 12, "ombre": "legere", "tailles": { "titre": 130, "texte": 110 }
}
```

Au-delà de 32 px, un espace se resserre tout seul sur téléphone.

## Un texte

Sans mise en forme, un texte reste une chaîne. Sinon, une liste de paragraphes faits de morceaux :

```json
{ "riche": [ [ { "texte": "Ouvert " }, { "texte": "le dimanche", "gras": true, "couleur": "accent", "taille": "grand" } ] ] }
```

Attributs : `gras`, `italique`, `souligne`, `barre`, `taille` (`petit`, `grand`, `tres-grand`), `couleur` (`accent`, `doux` ou `#rrggbb`), `lien`.

## Pourquoi c'est sûr

Aucun CSS ni HTML n'est enregistré. `internal/blocs/design.go` ne recopie que des mots d'une liste fermée, des nombres bornés et des couleurs `#rrggbb` vérifiées. Les règles d'une page partent dans `styles/<page>.css`, jamais en ligne : la politique de sécurité du site reste sans exception.

## Anciens sites

Un site d'avant la v1.8 n'a pas de `theme.json`. Ses réglages d'« Infos du site » (ambiance, couleur, écriture, coins) sont lus à la place, et le rendu est le même au pixel près. Le fichier est écrit au premier enregistrement.

## Dans un site React (Croustill' Pizza et les suivants)

Le panel ne change pas le design d'un site suivi : son CSS est dans son code. Pour l'ouvrir au client, voir la section 12 de [`METHODO-SITE-DYNAMIQUE.md`](METHODO-SITE-DYNAMIQUE.md).
