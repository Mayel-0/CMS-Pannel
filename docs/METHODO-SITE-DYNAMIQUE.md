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

## 6. Brancher le site
- Le site fait `fetch('/content/<page>.json')` au chargement.
- Toujours prévoir une **valeur par défaut** si un champ manque.
- Promotions : afficher le prix promo seulement si la date du jour est dans `from`–`to`.
- **Aperçu en direct** (MAEL-443) : poser `data-cms="<page>.<chemin>"` sur chaque texte modifiable (ex. `data-cms="accueil.hero.titre"`, liste : `accueil.midi.pockets.0.nom`) ; le chemin suit le JSON de la page. Copier le pont `src/content/apercu.ts` du site pilote Croustill' Pizza, le démarrer dans `main.tsx` seulement si `enApercu()` (ouvert dans le panel avec `?cms-preview`), et faire passer le brouillon devant le fichier dans le hook de contenu (`brouillon(page)`, voir `useContenu.ts`). Origine du panel : `VITE_CMS_PANEL_ORIGIN` au build (défaut `https://edit.mael-llado.com`). Ouvrir une section envoie `cms:actif` avec le chemin de la section (`accueil.carte`, sans libellé) : le pont fait défiler jusqu'à son premier `data-cms`.

## 7. Déclarer le site dans le panel
Ajouter l'entrée dans `sites.yaml` (id, dossier, domaine, dépôt). Créer le compte à la main.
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
