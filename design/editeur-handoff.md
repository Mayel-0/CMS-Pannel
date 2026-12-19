# Éditeur du CMS v1 : passation (MAEL-441)

Maquette : `design/editeur.html` (ouvrir dans un navigateur ; la barre sombre en haut sert seulement à montrer les états). Captures : `design/captures/`. Tokens : `design/tokens.scss`.

## Principe
Une page = un écran. À gauche, les champs ; à droite, la vraie page du site. Ce qu'on modifie est entouré en bleu des deux côtés. Enregistrer est toujours en haut à droite.

## Zones et composants (BEM proposé)

### `.entete` (56 px, fixe)
| Élément | Contenu | Notes |
|---|---|---|
| `.entete__site` | nom du site (`site.name`) | masqué sous 900 px |
| `.entete__page` | `<label>Page</label>` + `<select>` des pages du manifeste | remplace la liste de boutons actuelle ; changer de page passe par `guard()` |
| `.entete__etat` | état d'enregistrement, `role="status"` | voir « États » |
| `.taille` | 2 boutons `aria-pressed` Ordinateur / Téléphone | règle la largeur du cadre (390 px en téléphone) ; masqué sous 900 px |
| `.bouton--annuler` | Annuler | `aria-disabled="true"` tant qu'il n'y a rien à annuler (pas `disabled`, pour rester focusable et lisible) |
| `.bouton--principal` | Enregistrer | même règle ; raccourci Ctrl/Cmd + S |
| `.menu` | bouton « Menu » + liste | **bouton de divulgation** (`aria-expanded`), pas de `role="menu"` ; Échap ferme et rend le focus au bouton. Contenu : compte connecté, Informations générales du site, Historique, Voir le site en ligne (nouvel onglet), Se déconnecter. Sous 900 px, « Annuler les modifications » s'y ajoute |

« Informations générales » ouvre la page `global` du manifeste dans le même éditeur (aperçu : l'accueil, en-tête et pied entourés). « Historique » garde la vue actuelle, plein écran sous l'en-tête.

### `.alerte` (sous l'en-tête, seulement en cas d'échec)
`role="alert"`, texte actuel conservé (« …transmise à Maël par email… ») + bouton Réessayer. Disparaît à la frappe suivante ou au succès.

### `.panneau` (360 px, défile seul)
- `.panneau__tete` : `h1` = libellé de la page, lien « Voir en ligne » (`page.url`).
- `.panneau__aide` : une ligne d'aide, toujours la même.
- `.section` = `<details>` par propriété de 1er niveau du schéma (titres du schéma : « Haut de page », « La carte »…). `summary` ≥ 48 px de haut, nombre de champs à droite. Seule la section qui contient le champ actif est ouverte au chargement (la 1ʳᵉ par défaut).
- `.champ` : libellé + compteur (`n / max`, seulement si `maxLength`) + saisie + aide. Compteur en `$attente` gras à partir de 90 %. Textarea dès que le texte dépasse ~60 caractères max (les titres longs se lisent mieux sur 2 lignes) — aujourd'hui le seuil est 200.
- `.champ.is-actif` : fond `$repere-voile` + barre bleue 3 px à gauche + libellé bleu. `.champ:hover` : fond voile seul.
- Objets imbriqués (`etiquette`) : `fieldset.groupe` avec `legend`, pas de `details` dans un `details`.
- Images : vignette 72 px + nom du fichier + « Remplacer la photo » (reprend `ImageField`).
- Listes : composant actuel `ListField`, inchangé dans cette v1.

### `.apercu` (tout le reste)
Fond `$table`, cadre blanc 1 px, rayon 8 px, largeur max 1280 px (390 px en mode téléphone). Dans l'intégration : `<iframe title="Aperçu : Page d'accueil">` sur `page.url` (MAEL-442).

### Repère sur le site (dessiné par le pont, MAEL-443)
- Actif : `outline: 2px solid $repere; outline-offset: 3px` + anneau blanc 7 px (`box-shadow`) → lisible sur le kraft comme sur le blanc. Étiquette bleue avec le libellé du champ, posée à cheval sur le bord haut.
- Survol (champ ou élément du site) : `outline 1px dashed $repere` + fond voile, sans étiquette.
- Clic sur un élément `data-cms` : ouvre la section, met le focus dans le champ, le fait défiler.
- Focus dans un champ : l'élément du site est entouré et défile au centre (`smooth`, `auto` si mouvement réduit).
- Le pont injecte ces styles lui-même ; les classes `cms-actif` / `cms-survol` ne doivent pas exister dans le CSS du site.

## États
| État | En-tête | Panneau | Aperçu |
|---|---|---|---|
| Chargement | « Chargement… » | squelette gris (pas d'animation) | « Chargement de la page… » sur voile |
| Rien à faire | « Tout est enregistré » (gris) | — | — |
| Modifié | pastille ambre « 3 modifications non enregistrées » ; Annuler et Enregistrer actifs | — | mis à jour à la frappe |
| Enregistrement | « Enregistrement… » | — | — |
| Succès | « Enregistré à 14 h 32 » (vert) + toast 4 s « Page d'accueil enregistrée. Elle est en ligne. » | — | — |
| Erreur | « Non enregistré » (rouge) | bandeau `.alerte` | — |
| Quitter sans enregistrer | — | dialogue `role="alertdialog"`, focus sur « Rester sur la page », Échap = rester, bouton rouge « Quitter sans enregistrer » | — |

Le nombre de modifications = nombre de champs modifiés depuis le dernier enregistrement (pas de frappes).

## Responsive
- ≥ 1280 px : comme la maquette.
- 900–1279 px : même disposition, l'aperçu rétrécit (le site s'affiche dans sa version tablette).
- < 900 px : une colonne. En bas, bascule `Modifier | Aperçu` (2 boutons `aria-pressed`, 52 px). En-tête : sélecteur de page, pastille d'état réduite à un point (texte gardé pour les lecteurs d'écran), Enregistrer, Menu. Un clic sur le site en mode Aperçu bascule sur Modifier avec le bon champ.

## Accessibilité (RGAA)
- Focus visible partout : 3 px `$repere`, offset 2 px (déjà le cas).
- Navigation clavier complète par le panneau : le clic sur le site est un raccourci, jamais le seul chemin.
- Cibles ≥ 24 px (boutons 36 px, sommaires 48 px, bascule 52 px).
- Contrastes vérifiés : `$encre-doux` 7,4:1, `$bord-champ` 4,1:1, `$attente` 6,6:1, `$repere` 6,4:1 sur blanc.
- `aria-live` : état d'enregistrement et compteurs (`polite`) ; erreur en `role="alert"`.
- Mouvement réduit : pas de défilement animé ni de transition.

## Assets
- Police : `@fontsource/atkinson-hyperlegible` (400, 700), auto-hébergée. La maquette passe par Google Fonts pour l'affichage uniquement.
- Icônes Ordinateur / Téléphone : SVG en ligne dans la maquette, à copier.
- Photo de démo : `crousty-pizza-website/uploads/caliente.jpg`.

## Choix anti-générique
- Police : Atkinson Hyperlegible, dessinée pour les personnes malvoyantes ; les clients sont des mairies et des commerçants, pas des développeurs. Pas d'Inter ni de police système pour les titres.
- Palette : gris froids et un seul bleu, réservé à « ce que je modifie ». Le bleu sert déjà au focus du panel actuel : le client apprend une seule règle. Aucune couleur de marque du panel, parce que le site affiché a la sienne.
- Structure : calée sur l'usage (choisir la page, modifier, enregistrer), pas de tableau de bord ni de cartes.

## Décisions (validées par Maël le 2026-12-19)
1. « Les pizzas » (liste sans page) : l'aperçu montre l'accueil, section La carte.
2. Enregistrer porte sur la page ouverte seulement.
3. Zone de texte multiligne dès que `maxLength` > 60 (au lieu de 200).
