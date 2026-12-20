# Règles d'affichage des réglages (v1.2)

But : le commerçant ne voit que ce qu'il change souvent. Le reste est replié ou masqué, jamais supprimé.

## 1. Règles générales (valables pour tous les sites)

| # | Règle | Comment la reconnaître | Rendu |
|---|---|---|---|
| G1 | **Essentiel** par défaut | aucun marqueur | affiché dans la section |
| G2 | **Plus de réglages** | `"x-niveau": "plus"` dans le schéma ; à défaut : clé `alt`, objet `seo`, `libelles` | replié en bas de la section dans `<details class="plus">` ; le résumé liste les libellés des 3 premiers champs |
| G3 | **Masqué si inutile** | `"x-si": "<clé sœur>"` : le champ n'apparaît que si la clé sœur est remplie (texte non vide, case cochée) | si la clé sœur est vide : seul un bouton `.ajouter` s'affiche (texte pris dans `"x-ajouter"`) ; un clic montre les champs et met le focus dans le premier |
| G4 | **Compteur près de la limite** | `maxLength` | rien sous 80 % de la limite ; à partir de 80 % : pastille « Encore 12 caractères » ; à la limite : « Limite atteinte » (fond vert sombre). `aria-live="polite"`, reliée au champ par `aria-describedby` |
| G5 | **À compléter** | champ de « Plus de réglages » vide alors que le champ qu'il complète est rempli (ex. photo changée, description vide) | pastille « 1 à compléter » sur le résumé replié ; le pli s'ouvre si on clique dessus |
| G6 | **Groupe vide** | tous ses champs masqués par G3 | le `fieldset` entier disparaît, son bouton Ajouter reste |
| G7 | **Liste vide** | tableau `[]` | bloc `.vide-liste` : icône de la section + « Aucun dessert pour l'instant. » + bouton « Ajouter un dessert » (nom pris dans `items.title`) |
| G8 | **Zone multiligne** | `maxLength > 60` ou `x-widget: textarea` | inchangé (décision du 2026-12-19) |
| G9 | **Aide sous un champ** | `description` du champ | toujours visible, 15 px, `--encre-doux` ; reliée par `aria-describedby` |
| G10 | **Section** | propriété de 1er niveau | icône `"x-icone"`, nom `title`, phrase d'aide `description` (≤ 50 caractères, une seule phrase) |

Ordre dans une section : champs essentiels dans l'ordre du schéma, puis les boutons « Ajouter » de G3, puis « Plus de réglages ».

Les marqueurs `x-niveau`, `x-si`, `x-ajouter`, `x-icone` sont à ajouter aux schémas des sites (`docs/METHODO-SITE-DYNAMIQUE.md`). Sans marqueur, l'éditeur applique les valeurs par défaut de G2, donc il marche déjà sur un site non annoté.

## 2. Icônes de section (`x-icone`)

| Clé | Dessin | Pour |
|---|---|---|
| `vitrine` | devanture avec store, porte jaune | haut de page, accueil, bandeau |
| `carte` | carte de menu, pastille jaune | carte, tarifs, catalogue |
| `midi` | soleil à l'horizon | midi, service du jour, formule |
| `rouleau` | rouleau à pâtisserie | savoir-faire, atelier, fabrication |
| `tasse` | tasse fumante | desserts, boissons, pause |
| `horaires` | repère de carte et aiguilles | horaires, accès, contact |
| `panneau` | poteau indicateur | menu de navigation, liens |
| `etiquette` | étiquette percée | par défaut, quand rien ne convient |

Dessins dans le sprite de `editeur.html` (`<symbol id="i-…">`), à copier dans `web/src/icones.tsx`. Pour une mairie, il faudra ajouter : `mairie`, `agenda`, `document`, `actualite` (à dessiner par Léa au premier site mairie).

## 3. Champ par champ : Croustill' Pizza

Légende : **E** essentiel · **P** Plus de réglages · **S** affiché seulement si… · nom proposé = libellé plus simple pour le schéma (`title`).

### Page d'accueil

| Section (icône, nom, aide) | Champ | Règle | Nom proposé |
|---|---|---|---|
| `panneau` · **Liens du haut** · « Le menu en haut de chaque page. » | nav[].libelle | E | Texte du lien |
| | nav[].ancre | P (dans chaque élément) | Partie de la page visée |
| `vitrine` · **Haut de page** · « Le grand titre, la photo, l'accroche. » | lieu | E | Où vous trouver |
| | titre | E | Titre |
| | texte | E | Texte sous le titre |
| | photo | E | Photo |
| | etiquette.titre, etiquette.texte | E (groupe « Étiquette sur la photo ») | |
| | alt | P · G5 si photo changée | Description de la photo |
| | ouvert, ferme | P | Phrase quand c'est ouvert / fermé |
| `carte` · **La carte** · « Les pizzas en vitrine, les encarts, le PDF. » | titre, intro | E | Titre, Texte d'introduction |
| | vedettes | E (3 listes déroulantes nommées par la pizza, jamais le slug) | Pizzas en vitrine |
| | annexes | E | Encarts sous la carte |
| | supplements | E | Suppléments |
| | pdf.lien | E sous forme « Ajouter la carte en PDF » si vide (G3) | Fichier PDF |
| | pdf.libelle, pdf.suite | S si `pdf.lien` rempli | Texte du lien, Suite de la phrase |
| | filtres, groupes, vide, libelles | P | |
| `midi` · **Le midi** · « Les pockets et la formule. » | titre, texte, pockets, formule | E | |
| | photo | E | |
| | note, alt | P | |
| `rouleau` · **La pâte** · « Votre savoir-faire en quelques points. » | titre, points | E | |
| | photo | E | |
| | alt | P | |
| `tasse` · **Desserts et boissons** · « Les douceurs et la carte des boissons. » | titre, texte, produits (nom, texte, prix, photo) | E | |
| | produits[].alt | P (dans chaque élément) | |
| | boissons.colonnes | E | Boissons |
| | boissons.titre, boissons.mention | P | |
| `horaires` · **Horaires et accès** · « Les titres de ce bloc. » | titre | E | |
| | titreHoraires, ferme, titreAdresse, lienItineraire, titreTelephone, titrePaiement | P | |
| | — | note fixe sous les champs : « Les horaires, l'adresse et le téléphone se changent dans Infos du site. » avec lien | |

### Infos du site (`global`, ex-« Informations générales »)

| Section | Champ | Règle |
|---|---|---|
| `vitrine` · **Votre commerce** · « Nom, logo, téléphone. » | nom, logo, telephone | E |
| `horaires` · **Horaires** · « Un jour par ligne. Sans créneau = fermé. » | horaires, noteHoraires | E |
| `horaires` · **Adresse** · « Où vous trouver. » | rue, codePostal, ville, repere | E |
| | itineraire | P |
| `carte` · **Paiement** · « Ce que vous acceptez. » | paiement | E |
| `panneau` · **Boutons et réseaux** · « Appel, Messenger, réseaux sociaux. » | messenger | E |
| | boutons.appeler, boutons.messenger | S si `messenger` rempli pour les deux champs Messenger ; `appeler` S si `telephone` rempli |
| | boutons.*Court | P |
| | reseaux | E |
| `etiquette` · **Référencement Google** · « Ce que Google affiche. » | seo.titre, seo.description | P (section entière repliée sous « Plus de réglages » de la page) |
| `etiquette` · **Bas de page** · « Mentions et pages légales. » | mentionPied, liensLegaux | P |

### Les pizzas (une fiche par pizza)

| Champ | Règle |
|---|---|
| nom, prix, photo, base, description, couches, vegetarienne, piquant, visible | E |
| badge, mix, tresFromagere | E (cases à cocher groupées « Repères sur la carte ») |
| alt | P · G5 |
| allergenes, provenance | P |
| slug | P, en lecture seule une fois en ligne, avec l'aide « Ne pas changer une fois en ligne » |
