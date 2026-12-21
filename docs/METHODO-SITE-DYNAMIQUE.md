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
| `readOnly` (v1.3) | champ texte | non modifiable s'il était déjà rempli à l'ouverture (un nouvel élément reste à remplir). Pour les adresses de page déjà en ligne | `"slug": { …, "readOnly": true }` |

Sans marqueur, l'éditeur reste utilisable : tout est affiché, sauf les clés `alt`, `seo` et `libelles`, repliées par défaut ; une description `alt` vide alors que la `photo` voisine est remplie (ou le champ visé par `x-si`) affiche « 1 à compléter » sur le pli. Le compteur de caractères n'apparaît qu'à 80 % de `maxLength`.
Limites : `x-choix` lit la version **enregistrée** de l'autre page (une pizza ajoutée apparaît dans la liste une fois « Les pizzas » enregistrée) ; si elle ne se charge pas, les places redeviennent des champs texte.
Exemple complet : schémas de Croustill' Pizza (`content/schema/accueil.schema.json`, `global.schema.json`, `pizzas.schema.json`).

## 6. Brancher le site
- Le site fait `fetch('/content/<page>.json')` au chargement.
- Toujours prévoir une **valeur par défaut** si un champ manque.
- Promotions : afficher le prix promo seulement si la date du jour est dans `from`–`to`.
- **Aperçu en direct** (MAEL-443) : poser `data-cms="<page>.<chemin>"` sur chaque texte modifiable (ex. `data-cms="accueil.hero.titre"`, liste : `accueil.midi.pockets.0.nom`) ; le chemin suit le JSON de la page. Copier le pont `src/content/apercu.ts` du site pilote Croustill' Pizza, le démarrer dans `main.tsx` seulement si `enApercu()` (ouvert dans le panel avec `?cms-preview`), et faire passer le brouillon devant le fichier dans le hook de contenu (`brouillon(page)`, voir `useContenu.ts`). Origine du panel : `VITE_CMS_PANEL_ORIGIN` au build (défaut `https://edit.mael-llado.com`). Ouvrir une section envoie `cms:actif` avec le chemin de la section (`accueil.carte`, sans libellé) : le pont fait défiler jusqu'à son premier `data-cms`.

## 7. Déclarer le site dans le panel
Ajouter l'entrée dans `sites.yaml` (id, dossier, domaine, dépôt, `name` : nom du client affiché dans l'en-tête, 80 caractères au plus). En tête du fichier, `contact` donne l'adresse du bouton « Écrire à Maël » (état vide, échec d'enregistrement) ; sans elle, le bouton n'apparaît pas. Créer le compte à la main.
Dans `content/manifest.json`, donner à chaque page son `url` **complète** (`https://domaine/…`) : c'est la page affichée en aperçu dans l'éditeur. Une page sans page à elle pointe vers sa section (`https://domaine/#carte`). Une adresse relative n'affiche pas d'aperçu.

## 8. Nginx
`index.html` et `/content/*.json` : « toujours revérifier ». Les fichiers Vite à empreinte restent en cache long.
Aperçu dans l'éditeur : sur le site, `frame-ancestors https://edit.mael-llado.com` (pas de `X-Frame-Options: DENY`) ; sur le panel, ajouter le domaine exact du site à `frame-src`. Jamais de joker.

## 9. Évolutions
Nouveau champ : l'ajouter au schéma et à la valeur par défaut du site. Renommage : migration + `schemaVersion`.

## 10. Vérifications avant livraison
- Le client ne voit que ses pages (test d'isolation).
- Un JSON invalide est refusé.
- Un redéploiement du site ne touche pas `content/`.
