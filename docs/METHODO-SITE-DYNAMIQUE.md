# Méthodo : rendre un site dynamique avec le CMS

À suivre pour chaque nouveau site client. Le principe : le site lit du JSON, le panel modifie ce JSON.

## 1. Lister ce que le client doit pouvoir changer
Textes, images, horaires, promotions, liens. Tout le reste reste dans le code.

## 2. Nommer par section
`hero.title`, `contact.phone`, `gallery.items[]`. Une info = un seul endroit (téléphone, adresse, horaires dans `global.json`).

## 3. Règle d'or
Aucun texte ni image en dur dans les composants. Tout vient de `content/*.json`.

## 4. Créer l'arborescence dans le dépôt du client
```
content/
  manifest.json
  global.json
  accueil.json ...
  schema/accueil.schema.json ...
uploads/
```

## 5. Écrire les schémas (JSON Schema)
Libellés en français, `maxLength`, textes d'aide, 6 à 8 champs visibles par bloc. Widgets via `x-widget` (ex. `image`).
Chaque propriété de 1er niveau devient une section de l'éditeur : lui donner un `title` parlant (« Haut de page »). Pour un `enum`, `x-enumLabels` donne le texte affiché au client (`{ "infos": "Horaires et accès" }`) ; la valeur enregistrée ne change pas. Dans une liste d'objets, le 1er texte rempli nomme l'élément (« Supprimer « La carte » ») : mettre ce champ en premier.

**Marqueurs d'affichage (v1.2 « Établi », MAEL-452).** Ils ne changent ni le JSON enregistré ni la validation (le panel ignore tous les mots-clés `x-…` en validant). Règles complètes : `design/v1.2/regles-affichage.md`.

| Marqueur | Où | Effet | Exemple |
|---|---|---|---|
| `title`, `description` | propriété de 1er niveau | nom de la partie et phrase d'aide (≤ 50 caractères, une phrase) sur son étiquette | `"title": "Haut de page", "description": "Le grand titre, la photo, l'accroche."` |
| `x-icone` | propriété de 1er niveau | icône de la partie : `vitrine`, `carte`, `midi`, `rouleau`, `tasse`, `horaires`, `panneau`, `etiquette`. Autre valeur ou absent : `etiquette` | `"x-icone": "tasse"` |
| `x-niveau` | n'importe quel champ | `"plus"` : replié sous « Plus de réglages » en bas de la section (au 1er niveau : partie repliée sous la liste) ; `"essentiel"` : toujours affiché | `"alt": { …, "x-niveau": "plus" }` |
| `x-si` | champ d'un objet | n'apparaît que si la **clé sœur** est remplie (texte non vide, case cochée, nombre, liste non vide). Valeur masquée, jamais effacée | `"libelle": { …, "x-si": "lien" }` |
| `x-ajouter` | champ ou liste | champ vide : remplacé par un bouton « Ajouter … » qui l'affiche et y met le focus ; liste : texte du bouton d'ajout et de la liste vide | `"x-ajouter": "Ajouter la carte en PDF"` |
| `x-groupes` + `x-groupe` (v1.3) | objet (déclaration) + ses propriétés | rassemble plusieurs clés dans une même partie (à la racine) ou un même cadre légendé (dans un objet). Le groupe prend la place de son 1er champ ; chaque clé reste à sa place dans le JSON. Groupe : `title`, `description`, `x-icone`, `x-niveau` | `"x-groupes": { "commerce": { "title": "Votre commerce", "x-icone": "vitrine" } }`, puis `"nom": { …, "x-groupe": "commerce" }` |
| `x-si` absolu (v1.3) | n'importe quel champ | valeur commençant par `/` : chemin pointé depuis la racine de la page, donc un champ d'une autre partie | `"messenger": { …, "x-si": "/messenger" }` dans `boutons` |
| `x-choix` (v1.3) | `items` d'une liste de textes | une liste déroulante par place (`maxItems` places), options lues dans la liste `liste` de la page `page` : valeur `valeur`, libellé `nom`. Valeur absente de l'autre page ou en double : signalée sous la place. `feminin` : « 1re pizza » au lieu de « 1er ». Ajouter `uniqueItems` pour que le serveur refuse aussi les doublons | `"items": { "type": "string", "title": "Pizza", "x-choix": { "page": "pizzas", "liste": "pizzas", "valeur": "slug", "nom": "nom", "feminin": true } }` |
| `x-choix` sur un texte (v1.4) | champ texte | une seule liste déroulante (« Pizza mise en avant »), mêmes options et mêmes alertes que la liste. `emplacement` : seulement les produits des catégories posées à cet emplacement (page catalogue) | `"vedette": { "type": "string", "x-choix": { "page": "produits", "liste": "produits", "valeur": "slug", "nom": "nom", "emplacement": "carte" } }` |
| `x-catalogue` (v1.4) | racine d'une page | page « Produits » : `{ categories: [{ id, nom, titre, emplacement }], produits: [{ nom, slug, categorie, prix, prixTexte?, visible, … }] }`. Le panel l'ouvre par son bouton « Produits », à part des pages : onglets par catégorie, fiche, « apparaît à N endroits », avertissement avant de supprimer un produit choisi ailleurs, gestion des catégories. Le manifeste marque la page `"catalogue": true` | voir `content/schema/produits.schema.json` de Croustill' |
| `x-auto` (v1.4) | clé d'un élément de liste | jamais affichée ; créée à l'enregistrement depuis la clé sœur nommée (`"nom"`), en minuscules et tirets, sans doublon, puis fixe | `"slug": { …, "x-auto": "nom", "readOnly": true }` |
| `x-emplacements` (v1.4) | champ d'un produit | champ affiché seulement si la catégorie du produit est posée à l'un de ces emplacements (composition : pizzas seulement) | `"couches": { …, "x-emplacements": ["carte"] }` |
| `x-enumCourts` (v1.4) | champ à `enum` | libellé court dans une phrase (« apparaît à 2 endroits : la carte ; … ») | `"x-enumCourts": { "carte": "la carte" }` |
| `readOnly` (v1.3) | champ texte | non modifiable s'il était déjà rempli à l'ouverture (un nouvel élément reste à remplir). Pour les adresses de page déjà en ligne | `"slug": { …, "readOnly": true }` |

Sans marqueur, l'éditeur reste utilisable : tout est affiché, sauf les clés `alt`, `seo` et `libelles`, repliées par défaut ; une description `alt` vide alors que la `photo` voisine est remplie (ou le champ visé par `x-si`) affiche « 1 à compléter » sur le pli. Le compteur de caractères n'apparaît qu'à 80 % de `maxLength`.
Limites : `x-choix` lit la version **enregistrée** de l'autre page (une pizza ajoutée apparaît dans la liste une fois « Les pizzas » enregistrée) ; si elle ne se charge pas, les places redeviennent des champs texte.
Exemple complet : schémas de Croustill' Pizza (`content/schema/accueil.schema.json`, `global.schema.json`, `produits.schema.json`).

## 6. Brancher le site
- Le site fait `fetch('/content/<page>.json')` au chargement.
- Toujours prévoir une **valeur par défaut** si un champ manque.
- Promotions : afficher le prix promo seulement si la date du jour est dans `from`–`to`.
- **Aperçu en direct** (MAEL-443) : poser `data-cms="<page>.<chemin>"` sur chaque texte modifiable (ex. `data-cms="accueil.hero.titre"`, liste : `accueil.midi.pockets.0.nom`) ; le chemin suit le JSON de la page. Copier le pont `src/content/apercu.ts` du site pilote Croustill' Pizza, le démarrer dans `main.tsx` seulement si `enApercu()` (ouvert dans le panel avec `?cms-preview`), et faire passer le brouillon devant le fichier dans le hook de contenu (`brouillon(page)`, voir `useContenu.ts`). Origine du panel : `VITE_CMS_PANEL_ORIGIN` au build (défaut `https://edit.mael-llado.com`). Ouvrir une section envoie `cms:actif` avec le chemin de la section (`accueil.carte`, sans libellé) : le pont fait défiler jusqu'à son premier `data-cms`.

- **Pré-rendu** (v1.4) : pour que le HTML servi contienne déjà le contenu enregistré (Google, aperçus de partage, aucun texte qui change au chargement), le site fournit un script Node autonome (Croustill' : `dist/prerendu.mjs`, construit par `npm run build`). Il lit `content/*.json` et `index.html`, écrit `rendu-<date>/` puis bascule le lien `rendu` ; le contenu est recopié dans `<script type="application/json" id="contenu-initial">`, lu au 1er rendu par `useContenu`. Le panel le relance après chaque enregistrement (`render` dans `sites.yaml`).

## 7. Déclarer le site dans le panel
Ajouter l'entrée dans `sites.yaml` (id, dossier, domaine, dépôt, `name` : nom du client affiché dans l'en-tête, 80 caractères au plus). En tête du fichier, `contact` donne l'adresse du bouton « Écrire à Maël » (état vide, échec d'enregistrement) ; sans elle, le bouton n'apparaît pas. Créer le compte à la main.
`render` (optionnel, v1.4) : commande lancée après chaque enregistrement, sans shell et sans les variables du panel, 20 s au plus, une à la fois ; un échec est écrit dans le journal du panel sans bloquer le client. Ex. `render: [/usr/bin/node, /var/www/crousty-pizza/prerendu.mjs, /var/www/crousty-pizza, https://crousty-test.mael-llado.com]`. Le dossier servi doit alors être inscriptible par le panel (`ReadWritePaths`), pour `rendu` et `rendu-<date>`.
Dans `content/manifest.json`, donner à chaque page son `url` **complète** (`https://domaine/…`) : c'est la page affichée en aperçu dans l'éditeur. Une page sans page à elle pointe vers sa section (`https://domaine/#carte`). Une adresse relative n'affiche pas d'aperçu.

## 8. Nginx
`index.html` et `/content/*.json` : « toujours revérifier ». Avec le pré-rendu : `try_files /rendu$uri/index.html /rendu$uri.html $uri /index.html;` et 404 sur `/prerendu.mjs` et `/rendu…` (voir `nginx-site.conf.example` de Croustill'). Les fichiers Vite à empreinte restent en cache long.
Aperçu dans l'éditeur : sur le site, `frame-ancestors https://edit.mael-llado.com` (pas de `X-Frame-Options: DENY`) ; sur le panel, ajouter le domaine exact du site à `frame-src`. Jamais de joker.

## 9. Évolutions
Nouveau champ : l'ajouter au schéma et à la valeur par défaut du site. Renommage : migration + `schemaVersion`.

## 10. Vérifications avant livraison
- Le client ne voit que ses pages (test d'isolation).
- Un JSON invalide est refusé.
- Un redéploiement du site ne touche pas `content/`.

## 12. Ouvrir le design d'un site React (v1.8)
Le CSS d'un site suivi est dans son code : le panel ne peut pas le changer seul. Pour donner au client quelques réglages :
1. Ajouter une page au manifeste : `{ "id": "design", "label": "Design", "file": "design.json", "schema": "schema/design.schema.json" }`, avec seulement ce qu'il a le droit de changer (`"x-widget": "color"`, `enum`, nombres avec `minimum` et `maximum`).
2. Dans le site, lire `content/design.json` et poser des variables : `document.documentElement.style.setProperty('--accent', design.accent)`, après avoir vérifié `/^#[0-9a-f]{6}$/i`.
3. Utiliser ces variables dans le CSS, avec la valeur d'origine en secours : `color: var(--accent, #C8102E)`.
Le bouton « Design » avec ses modèles et ses réglettes reste réservé aux sites créés dans le panel ([`DESIGN.md`](DESIGN.md)).

## 11. Ajouter un bloc (v1.5)
Pour les sites créés dans le panel (`docs/STUDIO.md`), un bloc = trois ajouts, sans toucher à l'éditeur :
1. `internal/blocs/assets/page.schema.json` : une définition dans `$defs` (`title`, `description`, `x-icone`, `x-famille`, champs avec `maxLength`), son nom dans `items.properties.type.enum`, et sa ligne `if/then` dans `allOf`.
2. `internal/blocs/assets/site.gohtml` : son affichage, dans le modèle `bloc`. Toujours passer par `texte`, `image` et `lien`, qui filtrent le contenu.
3. `internal/blocs/assets/site.css` : son style, avec les variables du site.

Les tests échouent si un bloc du schéma ne s'affiche pas. Marqueurs propres aux blocs :

| Marqueur | Effet |
|---|---|
| `x-blocs` (racine) | page faite de blocs |
| `x-familles` + `x-famille` | rangement dans la liste « Ajouter un bloc » |
| `x-widget: "lien"` | choix d'une page du site, ou adresse, email, téléphone |
| `x-widget: "couleur"` | couleur facultative |
| `x-widget: "ligne"` | texte sur une seule ligne, même au-delà de 60 caractères |
